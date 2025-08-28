package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
	"github.com/opentracing/opentracing-go"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"

	proto2 "agrivision-srvs/goods-srv/proto"
	"agrivision-srvs/order-srv/global"
	"agrivision-srvs/order-srv/model"
	"agrivision-srvs/order-srv/proto"
)

type OrderServer struct {
	proto.UnimplementedOrderServer
}

// 生成订单号
func GenerateOrderSn(userId int32) string {
	//订单号的生成规则：年月日时分秒+用户id+2位随机数
	now := time.Now()
	rand.Seed(time.Now().UnixNano())
	orderSn := fmt.Sprintf("%d%d%d%d%d%d%d%d",
		now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Nanosecond(),
		userId,
		rand.Intn(90)+10,
	)
	return orderSn
}

/*购物车相关接口*/
// 获取用户的购物车列表
func (*OrderServer) CartItemList(ctx context.Context, req *proto.UserInfo) (*proto.CartItemListResponse, error) {
	// 一个model.ShoppingCart结构体只保存一个用户的购物车中的一种商品，所以使用切片保存该用户购物车中的所有商品
	var shopCarts []model.ShoppingCart
	// 定义响应体
	var rsp proto.CartItemListResponse

	// 查询出该用户所有的购物车记录
	if result := global.DB.Where(&model.ShoppingCart{User: req.Id}).Find(&shopCarts); result.Error != nil {
		return nil, result.Error
	} else {
		rsp.Total = int32(result.RowsAffected)
	}

	// 封装响应数据
	for _, shopCart := range shopCarts {
		rsp.Data = append(rsp.Data, &proto.ShopCartInfoResponse{
			Id:      shopCart.ID,
			UserId:  shopCart.User,
			GoodsId: shopCart.Goods,
			Nums:    shopCart.Nums,
			Checked: shopCart.Checked,
		})
	}
	return &rsp, nil
}

// 将商品添加到购物车
// 1. 购物车中原本没有这件商品则新建一个记录 2. 这个商品之前添加到了购物车则合并
func (*OrderServer) CreateCartItem(ctx context.Context, req *proto.CartItemRequest) (*proto.ShopCartInfoResponse, error) {
	var shopCart model.ShoppingCart

	// 先查询购物车中是否有这件商品
	if result := global.DB.Where(&model.ShoppingCart{Goods: req.GoodsId, User: req.UserId}).First(&shopCart); result.RowsAffected == 1 {
		// 如果有，则合并
		shopCart.Nums += req.Nums
	} else {
		// 如果没有，则新建
		shopCart.User = req.UserId
		shopCart.Goods = req.GoodsId
		shopCart.Nums = req.Nums
		shopCart.Checked = false
	}

	global.DB.Save(&shopCart)
	return &proto.ShopCartInfoResponse{Id: shopCart.ID}, nil
}

// 更新购物车记录
func (*OrderServer) UpdateCartItem(ctx context.Context, req *proto.CartItemRequest) (*emptypb.Empty, error) {
	// 更新购物车记录，更新数量和选中状态
	var shopCart model.ShoppingCart

	if result := global.DB.Where("goods=? and user=?", req.GoodsId, req.UserId).First(&shopCart); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.NotFound, "购物车记录不存在")
	}

	shopCart.Checked = req.Checked
	if req.Nums > 0 {
		shopCart.Nums = req.Nums
	}
	global.DB.Save(&shopCart)

	return &emptypb.Empty{}, nil
}

// 删除购物车记录（一种商品）
func (*OrderServer) DeleteCartItem(ctx context.Context, req *proto.CartItemRequest) (*emptypb.Empty, error) {
	// 根据userId和goodsId删除（userID是为了校验）
	if result := global.DB.Where("goods=? and user=?", req.GoodsId, req.UserId).Delete(&model.ShoppingCart{}); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.NotFound, "购物车记录不存在")
	}
	return &emptypb.Empty{}, nil
}

/*订单相关接口*/
// 分页查询用户的订单列表
func (*OrderServer) OrderList(ctx context.Context, req *proto.OrderFilterRequest) (*proto.OrderListResponse, error) {
	// 用户所有订单列表（切片）
	var orders []model.OrderInfo
	// 响应体
	var rsp proto.OrderListResponse

	// 查询此用户的订单总数
	var total int64
	global.DB.Where(&model.OrderInfo{User: req.UserId}).Count(&total)
	rsp.Total = int32(total)

	// 分页查询订单详情
	global.DB.Scopes(Paginate(int(req.Pages), int(req.PagePerNums))).Where(&model.OrderInfo{User: req.UserId}).Find(&orders)
	for _, order := range orders {
		rsp.Data = append(rsp.Data, &proto.OrderInfoResponse{
			Id:      order.ID,
			UserId:  order.User,
			OrderSn: order.OrderSn,
			PayType: order.PayType,
			Status:  order.Status,
			Post:    order.Post,
			Total:   order.OrderMount,
			Address: order.Address,
			Name:    order.SignerName,
			Mobile:  order.SingerMobile,
			AddTime: order.CreatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	return &rsp, nil
}

// 查询订单详情
func (*OrderServer) OrderDetail(ctx context.Context, req *proto.OrderRequest) (*proto.OrderInfoDetailResponse, error) {
	// 定义数据库的订单结构体
	var order model.OrderInfo
	// 定义订单详情结构体（冗余商品信息）（响应体）
	var rsp proto.OrderInfoDetailResponse

	// 根据订单id和用户id查询订单
	// 如果是管理员则User: req.UserId为零值，会被忽略
	if result := global.DB.Where(&model.OrderInfo{BaseModel: model.BaseModel{ID: req.Id}, User: req.UserId}).First(&order); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.NotFound, "订单不存在")
	}

	// 封装订单简略信息
	orderInfo := proto.OrderInfoResponse{}
	orderInfo.Id = order.ID
	orderInfo.UserId = order.User
	orderInfo.OrderSn = order.OrderSn
	orderInfo.PayType = order.PayType
	orderInfo.Status = order.Status
	orderInfo.Post = order.Post
	orderInfo.Total = order.OrderMount
	orderInfo.Address = order.Address
	orderInfo.Name = order.SignerName
	orderInfo.Mobile = order.SingerMobile

	// 将封装好的订单简略信息封装到响应体中
	rsp.OrderInfo = &orderInfo

	// 根据订单id查询此订单的商品信息
	// 一个结构体只存一个订单中的一个商品信息，要保存所有商品信息所以使用切片
	var orderGoods []model.OrderGoods
	if result := global.DB.Where(&model.OrderGoods{Order: order.ID}).Find(&orderGoods); result.Error != nil {
		return nil, result.Error
	}

	// 封装订单商品信息
	for _, orderGood := range orderGoods {
		rsp.Goods = append(rsp.Goods, &proto.OrderItemResponse{
			GoodsId:    orderGood.Goods,
			GoodsName:  orderGood.GoodsName,
			GoodsPrice: orderGood.GoodsPrice,
			GoodsImage: orderGood.GoodsImage,
			Nums:       orderGood.Nums,
		})
	}

	return &rsp, nil
}

// 新建订单
func (*OrderServer) CreateOrder(ctx context.Context, req *proto.OrderRequest) (*proto.OrderInfoResponse, error) {
	// 初始化订单事务监听器
	orderListener := OrderListener{Ctx: ctx}

	// 创建事务消息生产者
	p, err := rocketmq.NewTransactionProducer(
		&orderListener,
		producer.WithNameServer([]string{"192.168.26.2:9876"}),
	)
	if err != nil {
		zap.S().Errorf("生成producer失败: %s", err.Error())
		return nil, err
	}

	// 启动事务消息
	if err = p.Start(); err != nil {
		zap.S().Errorf("启动producer失败: %s", err.Error())
		return nil, err
	}

	// 构造订单信息
	order := model.OrderInfo{
		User:         req.UserId,
		OrderSn:      GenerateOrderSn(req.UserId),
		Address:      req.Address,
		SignerName:   req.Name,
		SingerMobile: req.Mobile,
		Post:         req.Post,
	}
	jsonString, _ := json.Marshal(order)

	// 发送事务消息（订单信息）（预先发送库存归还消息，如果本地事务执行成功则回滚消息，如果本地事务执行失败则提交消息）
	_, err = p.SendMessageInTransaction(
		context.Background(),
		primitive.NewMessage("order_reback", jsonString),
	)
	if err != nil {
		fmt.Printf("发送失败: %s\n", err)
		return nil, status.Error(codes.Internal, "发送消息失败")
	}

	// 判断事务监听器中的状态码是否为成功，如果不成功（本地事务执行失败）就返回错误
	if orderListener.Code != codes.OK {
		return nil, status.Error(orderListener.Code, orderListener.Detail)
	}

	return &proto.OrderInfoResponse{Id: orderListener.ID, OrderSn: order.OrderSn, Total: orderListener.OrderAmount}, nil
}

// 更新订单状态
func (*OrderServer) UpdateOrderStatus(ctx context.Context, req *proto.OrderStatus) (*emptypb.Empty, error) {
	// 先查询，再更新 实际上有两条sql执行， select 和 update语句
	if result := global.DB.Model(&model.OrderInfo{}).Where("order_sn = ?", req.OrderSn).Update("status", req.Status); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.NotFound, "订单不存在")
	}
	return &emptypb.Empty{}, nil
}

// 实现事务监听接口的结构体
// 由于接口中的方法，返回的是primitive.LocalTransactionState（事务状态），所以在执行完本地事务后，一些信息字段不能直接返回给客户端，需要存储到结构体中
// 所以直接在监听者结构体中定义对应的字段：ID和OrderAmount，存储返回的信息，直接从结构体中获取即可
type OrderListener struct {
	Code        codes.Code // 返回的grpc中的code
	Detail      string     // 返回的信息
	ID          int32      // 订单ID
	OrderAmount float32    // 订单总金额
	Ctx         context.Context
}

// 实现接口中的方法：执行本地事务（提交订单时，要执行的本地事务）
func (o *OrderListener) ExecuteLocalTransaction(msg *primitive.Message) primitive.LocalTransactionState {
	/*
		新建订单时的本地事务
			1. 从购物车中获取到选中的商品
			2. 商品价格查询 - 访问商品服务 (跨微服务)
			3. 库存扣减 - 访问库存服务 (跨微服务)
			4. 向 订单的基本信息表 和 订单的商品信息表 中插入数据
			5. 从购物车中删除已购买的记录
	*/

	var orderInfo model.OrderInfo
	// 将订单信息序列化到结构体中
	_ = json.Unmarshal(msg.Body, &orderInfo)

	// 获取父级span
	parentSpan := opentracing.SpanFromContext(o.Ctx)

	var shopCarts []model.ShoppingCart    // 购物车中该用户选中的商品集合(数据库查询返回封装)
	var goodsIds []int32                  // 购物车中选中的商品id集合（为了通过id集合获取商品信息）
	goodsNumsMap := make(map[int32]int32) // 购物车中该用过户选中的商品id和商品数量

	// 1.去购物车表中查找，该用户选中的商品集合
	// 配置子级span
	shopCartSpan := opentracing.GlobalTracer().StartSpan("select_shopcart", opentracing.ChildOf(parentSpan.Context()))
	if result := global.DB.Where(&model.ShoppingCart{User: orderInfo.User, Checked: true}).Find(&shopCarts); result.RowsAffected == 0 {
		// 如果没有选中结算的商品，则返回错误信息
		o.Code = codes.InvalidArgument
		o.Detail = "没有选中结算的商品"
		// 这时本地事务出错，但还没有进行库存扣减，所以不需要调库存归还的消息，所以回滚消息
		return primitive.RollbackMessageState
	}
	// 结束子级span
	shopCartSpan.Finish()

	// 2.封装商品id集合，和 商品id:商品数量的map
	for _, shopCart := range shopCarts {
		goodsIds = append(goodsIds, shopCart.Goods)
		goodsNumsMap[shopCart.Goods] = shopCart.Nums
	}

	// 3.调用商品微服务，获取商品信息集合（根据商品id集合）
	// 配置子级span
	queryGoodsSpan := opentracing.GlobalTracer().StartSpan("query_goods", opentracing.ChildOf(parentSpan.Context()))
	goods, err := global.GoodsSrvClient.BatchGetGoods(context.Background(), &proto2.BatchGoodsIdInfo{Id: goodsIds})
	if err != nil {
		o.Code = codes.Internal
		o.Detail = "批量查询商品信息失败"
		// 这时本地事务出错，但还没有进行库存扣减，所以不需要调库存归还的消息，所以回滚消息
		return primitive.RollbackMessageState
	}
	// 结束子级span
	queryGoodsSpan.Finish()

	var orderAmount float32                // 订单总金额（订单表）
	var orderGoods []*model.OrderGoods     // 订单商品详情集合（订单商品表）
	var goodsInvInfo []*proto.GoodsInvInfo // 订单商品数量集合（库存表）

	// 4.遍历商品信息集合，封装 订单总金额 和 订单商品详情集合 和 订单商品数量集合
	for _, good := range goods.Data {
		// 订单总金额（封装到订单详情中，用于向订单表中插入数据）：商品单价*商品数量
		orderAmount += good.ShopPrice * float32(goodsNumsMap[good.Id])

		// 订单中的商品详情集合（用于向订单商品表中插入数据）（这里没有填充Order订单号字段，后续填充）
		orderGoods = append(orderGoods, &model.OrderGoods{
			Goods:      good.Id,
			GoodsName:  good.Name,
			GoodsImage: good.GoodsFrontImage,
			GoodsPrice: good.ShopPrice,
			Nums:       goodsNumsMap[good.Id],
		})

		// 订单中的商品数量集合（用于扣减库存）
		goodsInvInfo = append(goodsInvInfo, &proto.GoodsInvInfo{
			GoodsId: good.Id,
			Num:     goodsNumsMap[good.Id],
		})
	}

	// 5.调用库存服务，扣减库存（根据订单号和商品数量详情集合）
	// 配置子级span
	queryInvSpan := opentracing.GlobalTracer().StartSpan("query_inv", opentracing.ChildOf(parentSpan.Context()))
	if _, err = global.InventorySrvClient.Sell(context.Background(), &proto.SellInfo{OrderSn: orderInfo.OrderSn, GoodsInfo: goodsInvInfo}); err != nil {
		// 对错误进行判断处理
		st, _ := status.FromError(err)

		switch st.Code() {
		case codes.InvalidArgument, codes.Internal, codes.ResourceExhausted:
			// 业务错误，回滚消息（不进行库存归还）
			o.Code = st.Code()
			o.Detail = "扣减库存失败"
			return primitive.RollbackMessageState
		default:
			// 网络或未知错误，不确定库存是否扣减成功，返回 Unknown 触发延时回查
			o.Code = st.Code()
			o.Detail = "扣减库存失败"
			return primitive.UnknowState
		}
	}
	// 结束子级span
	queryInvSpan.Finish()

	// 运行到这里，库存已经扣减成功。这里是分界线，分界线前执行失败则回滚事务消息，分界线后执行失败则提交事务消息

	// 开启数据库事务（接下来操作的都是订单数据库中的表，在同一个数据库中可以使用事务）
	tx := global.DB.Begin()

	// 6.向订单表中插入订单
	orderInfo.OrderMount = orderAmount

	// 配置子级span
	saveOrderSpan := opentracing.GlobalTracer().StartSpan("save_order", opentracing.ChildOf(parentSpan.Context()))
	if result := tx.Save(&orderInfo); result.RowsAffected == 0 {
		// 数据库事务回滚
		tx.Rollback()
		o.Code = codes.Internal
		o.Detail = "创建订单失败"
		// 提交消息，进行库存归还
		return primitive.CommitMessageState
	}
	// 结束子级span
	saveOrderSpan.Finish()

	o.OrderAmount = orderAmount
	o.ID = orderInfo.ID

	// 7.遍历订单中的商品详情集合（填充orderGoods中的Order订单号字段）
	for _, orderGood := range orderGoods {
		orderGood.Order = orderInfo.ID
	}

	// 8.向订单商品表中批量插入订单商品集合
	// 配置子级span
	saveOrderGoodsSpan := opentracing.GlobalTracer().StartSpan("save_order_goods", opentracing.ChildOf(parentSpan.Context()))
	if result := tx.CreateInBatches(orderGoods, 100); result.RowsAffected == 0 {
		tx.Rollback() // 回滚事务
		o.Code = codes.Internal
		o.Detail = "批量插入订单商品失败"
		// 提交消息，进行库存归还
		return primitive.CommitMessageState
	}
	// 结束子级span
	saveOrderGoodsSpan.Finish()

	// 9.删除购物车中选中的商品
	// 配置子级span
	deleteShopCartSpan := opentracing.GlobalTracer().StartSpan("delete_shopcart", opentracing.ChildOf(parentSpan.Context()))
	if result := tx.Where(&model.ShoppingCart{User: orderInfo.User, Checked: true}).Delete(&model.ShoppingCart{}); result.RowsAffected == 0 {
		tx.Rollback() // 回滚事务
		o.Code = codes.Internal
		o.Detail = "删除购物车记录失败"
		// 提交消息，进行库存归还
		return primitive.CommitMessageState
	}
	// 结束子级span
	deleteShopCartSpan.Finish()

	// 10.发送延时消息
	p, err := rocketmq.NewProducer(producer.WithNameServer([]string{"192.168.26.2:9876"}))
	if err != nil {
		panic("生成producer失败")
	}

	// 不要在一个进程中使用多个producer，不要随便调用shutdown因为会影响其他的producer
	if err = p.Start(); err != nil {
		panic("启动producer失败")
	}

	// 向order_timeout订单超时的topic中发送延时消息（订单信息）
	msg = primitive.NewMessage("order_timeout", msg.Body)
	msg.WithDelayTimeLevel(3) // 延时10秒（上线后设置为30分钟即level16）
	_, err = p.SendSync(context.Background(), msg)
	if err != nil {
		zap.S().Errorf("发送延时消息失败: %v\n", err)
		tx.Rollback() // 回滚事务
		o.Code = codes.Internal
		o.Detail = "发送延时消息失败"
		return primitive.CommitMessageState
	}

	// 11.提交事务
	// 先提交数据库事务
	tx.Commit()
	o.Code = codes.OK
	// 本地事务执行成功，回滚事务消息
	return primitive.RollbackMessageState
}

// 实现接口中的方法：回查消息
// 返回primitive.UnknowState状态则会触发回查消息
func (o *OrderListener) CheckLocalTransaction(msg *primitive.MessageExt) primitive.LocalTransactionState {
	var orderInfo model.OrderInfo
	_ = json.Unmarshal(msg.Body, &orderInfo)

	// 查询库存扣减记录（保证库存扣减的幂等性，有时由于网络问题库存扣减返回失败，但实际库存已经扣减）
	// 调用库存服务查询扣减状态
	/*sellStatus, err := global.InventorySrvClient.SellHistoryQuery(context.Background(), &proto.OrderSn{OrderSn: orderInfo.OrderSn})
	if err != nil {
		zap.S().Errorf("库存服务查询异常: %v", err)
		return primitive.UnknowState // 延时回查
	}

	switch sellStatus.Status {
	case proto.SellStatus_Success:
		return primitive.RollbackMessageState // 本地事务成功，不归还库存
	case proto.SellStatus_Failed:
		return primitive.CommitMessageState // 扣减失败或未扣减，提交消息触发归还
	default:
		return primitive.Unknown // 状态未知，延时回查
	}*/
	var sellDetail model.StockSellDetail
	result := global.DB.Where(model.StockSellDetail{OrderSn: orderInfo.OrderSn}).First(&sellDetail)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			// 可能是库存未扣减，或者事务未提交（延时回查）
			return primitive.UnknowState
		}
		zap.S().Errorf("数据库查询异常: %v", result.Error)
		// 再次延迟回查
		return primitive.UnknowState
	}

	switch sellDetail.Status {
	case 1:
		return primitive.CommitMessageState // 已扣减，需要归还
	case 2:
		return primitive.RollbackMessageState // 已归还，丢弃消息
	default:
		return primitive.UnknowState
	}
}

// 订单超时处理
func OrderTimeout(ctx context.Context, msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
	for _, msg := range msgs {
		// 遍历所有消息中的订单
		// 将订单信息反序列化
		var orderInfo model.OrderInfo
		_ = json.Unmarshal(msg.Body, &orderInfo)

		fmt.Printf("获取到订单超时消息: %v\n", time.Now())

		// 查询订单的支付状态
		var order model.OrderInfo
		result := global.DB.Model(model.OrderInfo{}).Where("order_sn = ?", orderInfo.OrderSn).First(&order)
		if result.Error != nil {
			if errors.Is(result.Error, gorm.ErrRecordNotFound) {
				zap.S().Errorf("订单不存在, 订单号: %s", orderInfo.OrderSn)
				return consumer.ConsumeSuccess, nil
			}
			// 数据库查询错误，需要重试
			zap.S().Errorf("查询订单失败, 订单号: %s, err: %v", orderInfo.OrderSn, result.Error)
			return consumer.ConsumeRetryLater, result.Error
		}

		// 如果订单表中有此订单
		if order.Status != "TRADE_SUCCESS" {
			// 如果订单的状态不是交易成功，说明订单没有支付，但是已经超时，所以进行库存归还
			tx := global.DB.Begin()

			// 修改订单的状态为交易结束
			order.Status = "TRADE_CLOSED"

			// 更新订单表中此订单的订单状态
			tx.Save(&order)

			// 创建一个生产者
			p, err := rocketmq.NewProducer(producer.WithNameServer([]string{"192.168.26.2:9876"}))
			if err != nil {
				panic("生成producer失败")
			}
			if err = p.Start(); err != nil {
				panic("启动producer失败")
			}

			// 发送消息：将此订单消息发送出去进行库存归还，指定topic为库存归还
			// 在inventory_srv/main.go中创建消费者，从此topic中消费消息，进行库存归还
			_, err = p.SendSync(context.Background(), primitive.NewMessage("order_reback", msg.Body))
			if err != nil {
				// 回滚数据库事务
				tx.Rollback()
				fmt.Printf("发送失败: %s\n", err)
				return consumer.ConsumeRetryLater, nil
			}
			tx.Commit()
		}
	}

	// 如果订单的状态是交易成功，则不用库存归还
	return consumer.ConsumeSuccess, nil
}
