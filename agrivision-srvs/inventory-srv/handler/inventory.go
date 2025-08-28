package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	goredislib "github.com/go-redis/redis/v8"
	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis"
	"github.com/go-redsync/redsync/v4/redis/goredis/v8"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"

	"agrivision-srvs/inventory-srv/global"
	"agrivision-srvs/inventory-srv/model"
	"agrivision-srvs/inventory-srv/proto"
)

var rs *redsync.Redsync

func init() {
	// 5个Redis实例，体现RedLock
	clients := []*goredislib.Client{
		goredislib.NewClient(&goredislib.Options{Addr: "127.0.0.1:6379"}),
		goredislib.NewClient(&goredislib.Options{Addr: "127.0.0.1:6380"}),
		goredislib.NewClient(&goredislib.Options{Addr: "127.0.0.1:6381"}),
		goredislib.NewClient(&goredislib.Options{Addr: "127.0.0.1:6382"}),
		goredislib.NewClient(&goredislib.Options{Addr: "127.0.0.1:6383"}),
	}
	var pools []redis.Pool
	for _, c := range clients {
		pools = append(pools, goredis.NewPool(c))
	}

	rs = redsync.New(pools...)
}

// 库存相关功能的实现
type InventoryServer struct {
	proto.UnimplementedInventoryServer
}

// 设置库存（1.商品已存在重新设置库存 2.商品不存在新建商品库存）
func (*InventoryServer) SetInv(ctx context.Context, req *proto.GoodsInvInfo) (*emptypb.Empty, error) {
	// 先根据商品id查询库存
	var inv model.Inventory
	// 如果查询到id则封装到inv的Goods中，如果没查询到则为0
	global.DB.Where(&model.Inventory{Goods: req.GoodsId}).First(&inv)

	// 如果有就修改，没有就创建
	inv.Goods = req.GoodsId
	inv.Stocks = req.Num

	global.DB.Save(&inv)
	return &emptypb.Empty{}, nil
}

// 查询单个商品库存详情（根据商品id）
func (*InventoryServer) InvDetail(ctx context.Context, req *proto.GoodsInvInfo) (*proto.GoodsInvInfo, error) {
	var inv model.Inventory
	if result := global.DB.Where(&model.Inventory{Goods: req.GoodsId}).First(&inv); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.NotFound, "没有库存信息")
	}
	return &proto.GoodsInvInfo{
		GoodsId: inv.Goods,
		Num:     inv.Stocks,
	}, nil
}

// 查询库存扣减历史（grpc接口）
/*func (s *InventoryServer) SellHistoryQuery(ctx context.Context, req *proto.SellHistoryQueryReq) (*proto.SellHistoryQueryResp, error) {
	var sellDetail model.StockSellDetail
	result := global.DB.Where("order_sn = ?", req.OrderSn).First(&sellDetail)
	err := result.Error
	if err != nil {
		if result.RowsAffected == 0 {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, err
	}

	detailProto := make([]*proto.GoodsInvInfo, 0, len(sellDetail.Detail))
	for _, g := range sellDetail.Detail {
		detailProto = append(detailProto, &proto.GoodsInvInfo{
			GoodsId: g.Goods,
			Num:     g.Num,
		})
	}

	return &proto.SellHistoryQueryResp{
		Status: sellDetail.Status,
		Detail: detailProto,
	}, nil
}*/

/*// 多个商品库存扣减（下单时）
func (*InventoryServer) Sell(ctx context.Context, req *proto.SellInfo) (*emptypb.Empty, error) {
	// 开启数据库事务
	tx := global.DB.Begin()

	// 查询StockSellDetail表
	var detail model.StockSellDetail
	if err := tx.Where("order_sn = ? AND status = ?", req.OrderSn, 1).First(&detail).Error; err == nil {
		// 已扣减，直接返回成功
		tx.Commit()
		return nil, status.Errorf(codes.Internal, "此订单库存已被扣减")
	}

	// 创建库存扣减历史数据
	sellDetail := model.StockSellDetail{
		OrderSn: req.OrderSn,
		Status:  1, // 1表示已扣减
	}

	// 创建集合，保存商品和数量信息
	var details []model.GoodsDetail

	// 遍历参数中的商品数量信息集合，逐个商品进行库存扣减
	for _, goodInfo := range req.GoodsInfo {
		details = append(details, model.GoodsDetail{
			Goods: goodInfo.GoodsId,
			Num:   goodInfo.Num,
		})

		var inventory model.Inventory

		// 获取redis分布式锁
		mutex := rs.NewMutex(fmt.Sprintf("goods_%d", goodInfo.GoodsId))
		if err := mutex.Lock(); err != nil {
			return nil, status.Errorf(codes.Internal, "获取redis分布式锁异常")
		}

		// 根据商品id查询到商品的库存信息，如果没查询到则回滚事务
		if result := tx.Where(&model.Inventory{Goods: goodInfo.GoodsId}).First(&inventory); result.RowsAffected == 0 {
			tx.Rollback() // 回滚
			return nil, status.Errorf(codes.InvalidArgument, "没有库存信息")
		}

		// 判断库存是否充足，如果不足则回滚事务
		if inventory.Stocks < goodInfo.Num {
			tx.Rollback() // 回滚
			return nil, status.Errorf(codes.ResourceExhausted, "库存不足")
		}

		// 如果库存充足，则扣减库存
		inventory.Stocks -= goodInfo.Num
		tx.Save(&inventory)

		// 释放redis分布式锁
		if ok, err := mutex.Unlock(); !ok || err != nil {
			return nil, status.Errorf(codes.Internal, "释放redis分布式锁异常")
		}
	}

	sellDetail.Detail = details

	// 保存库存扣减历史
	if result := tx.Create(&sellDetail); result.RowsAffected == 0 {
		tx.Rollback()
		return nil, status.Errorf(codes.Internal, "保存库存扣减历史失败")
	}

	// 提交事务
	tx.Commit()

	return &emptypb.Empty{}, nil
}*/

func (*InventoryServer) Sell(ctx context.Context, req *proto.SellInfo) (*emptypb.Empty, error) {
	if len(req.GoodsInfo) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "商品列表不能为空")
	}

	// 按商品ID升序排序，避免死锁（打破循环等待条件）
	sort.Slice(req.GoodsInfo, func(i, j int) bool { return req.GoodsInfo[i].GoodsId < req.GoodsInfo[j].GoodsId })

	// 创建独立上下文用于锁续约
	lockCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// 保存锁列表
	var locks []*redsync.Mutex

	// 加锁所有商品
	for _, good := range req.GoodsInfo {
		// 创建锁，锁名称使用商品ID
		mutex := rs.NewMutex(fmt.Sprintf("goods_%d", good.GoodsId),
			redsync.WithExpiry(5*time.Second), // 超时时间
			redsync.WithTries(3))              // 重试机制
		if err := mutex.Lock(); err != nil {
			releaseLocks(locks)
			return nil, status.Errorf(codes.Internal, "获取商品锁失败: %v", err)
		}
		locks = append(locks, mutex)

		// 启动续约协程（每1/3过期时间续约一次）
		go func(m *redsync.Mutex, ctx context.Context) {
			ticker := time.NewTicker(2 * time.Second) // 每2秒续约（5秒过期）
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					// 续约（仅当锁仍被当前请求持有）
					if _, err := m.Extend(); err != nil {
						zap.S().Error("锁续约失败: %v", err)
						return
					}
				case <-ctx.Done(): // 上下文取消（请求结束），停止续约
					return
				}
			}
		}(mutex, lockCtx) // 传入ctx，确保请求结束后协程退出
	}

	// 事务操作
	tx := global.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			releaseLocks(locks)
		}
	}()

	// 查询库存扣减历史表，查不到或者状态为2则可以库存扣减，状态为1则无法重复扣减
	var existing model.StockSellDetail
	if err := tx.Where("order_sn = ?", req.OrderSn).First(&existing).Error; err == nil {
		// 如果查询到了此订单的库存扣减历史，则判断订单状态
		if existing.Status == 1 {
			tx.Rollback()
			releaseLocks(locks)
			return nil, status.Errorf(codes.AlreadyExists, "订单库存已扣减")
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		// 非“记录不存在”的错误（如数据库异常）
		tx.Rollback()
		releaseLocks(locks)
		return nil, status.Errorf(codes.Internal, "查询订单状态失败: %v", err)
	}

	// 逐个商品扣减库存
	details := make([]model.GoodsDetail, 0, len(req.GoodsInfo))
	for _, good := range req.GoodsInfo {
		// 先查询商品是否存在库存记录
		var inv model.Inventory
		if err := tx.Where("goods = ?", good.GoodsId).First(&inv).Error; err != nil {
			tx.Rollback()
			releaseLocks(locks)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, status.Errorf(codes.NotFound, "商品 %d 未配置库存", good.GoodsId)
			}
			return nil, status.Errorf(codes.Internal, "查询商品 %d 库存失败: %v", good.GoodsId, err)
		}

		// 扣减库存（防止超卖）
		// update inventory set stocks = stocks - Num where goods = GoodsId and stocks >= Num
		res := tx.Model(&model.Inventory{}).
			Where("goods = ? AND stocks >= ?", good.GoodsId, good.Num).
			Update("stocks", gorm.Expr("stocks - ?", good.Num))
		if res.RowsAffected == 0 {
			tx.Rollback()
			releaseLocks(locks)
			return nil, status.Errorf(codes.ResourceExhausted,
				"商品 %d 库存不足（当前: %d, 需扣减: %d）", good.GoodsId, inv.Stocks, good.Num)
		}

		details = append(details, model.GoodsDetail{
			Goods: good.GoodsId,
			Num:   good.Num,
		})
	}

	// 保存扣减历史
	sellDetail := model.StockSellDetail{
		OrderSn: req.OrderSn,
		Status:  1,
		Detail:  details,
	}
	if err := tx.Create(&sellDetail).Error; err != nil {
		tx.Rollback()
		releaseLocks(locks)
		return nil, status.Errorf(codes.Internal, "保存库存扣减历史失败")
	}

	// 提交事务
	tx.Commit()
	// 释放锁
	releaseLocks(locks)
	return &emptypb.Empty{}, nil
}

// 多个商品库存归还
func (*InventoryServer) Reback(ctx context.Context, req *proto.SellInfo) (*emptypb.Empty, error) {
	// 库存归还： 1.订单超时归还 2.订单创建失败，归还之前扣减的库存 3.手动归还
	// 开启数据库的事务
	tx := global.DB.Begin()

	// 遍历商品库存列表，根据商品id查询库存，然后进行回滚
	for _, goodInfo := range req.GoodsInfo {
		var inv model.Inventory

		if result := global.DB.Where(&model.Inventory{Goods: goodInfo.GoodsId}).First(&inv); result.RowsAffected == 0 {
			// 如果没查询到此商品的库存信息
			// 回滚事务：当多个商品中只要有一个没有查询到库存信息，就回滚所有的库存扣减
			tx.Rollback()
			return nil, status.Errorf(codes.InvalidArgument, "没有库存信息")
		}

		// 库存归还
		inv.Stocks += goodInfo.Num
		tx.Save(&inv)
	}

	tx.Commit() // 需要自己手动提交操作

	return &emptypb.Empty{}, nil
}

// 尝试扣减库存
func (*InventoryServer) TrySell(ctx context.Context, req *proto.SellInfo) (*emptypb.Empty, error) {
	client := goredislib.NewClient(&goredislib.Options{
		Addr: "127.0.0.1:6379",
	})
	pool := goredis.NewPool(client)
	rs := redsync.New(pool)

	tx := global.DB.Begin()
	for _, goodInfo := range req.GoodsInfo {
		var inv model.InventoryNew

		mutex := rs.NewMutex(fmt.Sprintf("goods_%d", goodInfo.GoodsId))
		if err := mutex.Lock(); err != nil {
			return nil, status.Errorf(codes.Internal, "获取redis分布式锁异常")
		}

		if result := global.DB.Where(&model.Inventory{Goods: goodInfo.GoodsId}).First(&inv); result.RowsAffected == 0 {
			tx.Rollback() // 回滚
			return nil, status.Errorf(codes.InvalidArgument, "没有库存信息")
		}

		// 判断库存是否充足
		if inv.Stocks < goodInfo.Num {
			// 如果库存不足
			tx.Rollback() // 回滚
			return nil, status.Errorf(codes.ResourceExhausted, "库存不足")
		}

		// 对库存进行预扣减（冻结）
		inv.Freeze += goodInfo.Num
		tx.Save(&inv)

		if ok, err := mutex.Unlock(); !ok || err != nil {
			return nil, status.Errorf(codes.Internal, "释放redis分布式锁异常")
		}
	}
	tx.Commit()
	return &emptypb.Empty{}, nil
}

// 取消扣减库存（归还库存）
func (*InventoryServer) CancelSell(ctx context.Context, req *proto.SellInfo) (*emptypb.Empty, error) {
	client := goredislib.NewClient(&goredislib.Options{
		Addr: "127.0.0.1:6379",
	})
	pool := goredis.NewPool(client)
	rs := redsync.New(pool)

	tx := global.DB.Begin()

	for _, goodInfo := range req.GoodsInfo {
		var inv model.InventoryNew

		mutex := rs.NewMutex(fmt.Sprintf("goods_%d", goodInfo.GoodsId))
		if err := mutex.Lock(); err != nil {
			return nil, status.Errorf(codes.Internal, "获取redis分布式锁异常")
		}

		if result := global.DB.Where(&model.Inventory{Goods: goodInfo.GoodsId}).First(&inv); result.RowsAffected == 0 {
			tx.Rollback() //回滚之前的操作
			return nil, status.Errorf(codes.InvalidArgument, "没有库存信息")
		}

		// 判断库存是否充足
		if inv.Stocks < goodInfo.Num {
			tx.Rollback() //回滚之前的操作
			return nil, status.Errorf(codes.ResourceExhausted, "库存不足")
		}

		// 预归还库存（使用冻结字段）
		inv.Freeze -= goodInfo.Num
		tx.Save(&inv)

		if ok, err := mutex.Unlock(); !ok || err != nil {
			return nil, status.Errorf(codes.Internal, "释放redis分布式锁异常")
		}
	}
	tx.Commit()
	return &emptypb.Empty{}, nil
}

// 确认扣减库存
func (*InventoryServer) ConfirmSell(ctx context.Context, req *proto.SellInfo) (*emptypb.Empty, error) {
	client := goredislib.NewClient(&goredislib.Options{
		Addr: "127.0.0.1:6379",
	})
	pool := goredis.NewPool(client)
	rs := redsync.New(pool)

	tx := global.DB.Begin()
	for _, goodInfo := range req.GoodsInfo {
		var inv model.InventoryNew

		mutex := rs.NewMutex(fmt.Sprintf("goods_%d", goodInfo.GoodsId))
		if err := mutex.Lock(); err != nil {
			return nil, status.Errorf(codes.Internal, "获取redis分布式锁异常")
		}

		if result := global.DB.Where(&model.Inventory{Goods: goodInfo.GoodsId}).First(&inv); result.RowsAffected == 0 {
			tx.Rollback() // 回滚之前的操作
			return nil, status.Errorf(codes.InvalidArgument, "没有库存信息")
		}
		// 判断库存是否充足
		if inv.Stocks < goodInfo.Num {
			tx.Rollback() //回滚之前的操作
			return nil, status.Errorf(codes.ResourceExhausted, "库存不足")
		}

		inv.Stocks -= goodInfo.Num // 对库存进行扣减
		inv.Freeze -= goodInfo.Num // 对冻结库存进行恢复
		tx.Save(&inv)

		if ok, err := mutex.Unlock(); !ok || err != nil {
			return nil, status.Errorf(codes.Internal, "释放redis分布式锁异常")
		}
	}
	tx.Commit() // 需要自己手动提交操作
	return &emptypb.Empty{}, nil
}

/*// 库存归还
// 返回consumer.ConsumeSuccess表示此消息已经处理完毕，无需重复消费
func AutoReback(ctx context.Context, msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
	type OrderInfo struct {
		OrderSn string // 订单号
	}

	// 遍历消息，需要库存归还的订单
	for i := range msgs {
		// 重复归还的问题，接口应该确保幂等性，不能因为消息的重复发送导致一个订单的库存归还多次，没有扣减的库存不归还
		// 解决方式：库存扣减历史表，这张表记录了详细的订单扣减细节
		var orderInfo OrderInfo
		err := json.Unmarshal(msgs[i].Body, &orderInfo)
		if err != nil {
			zap.S().Errorf("解析json失败： %v\n", msgs[i].Body)
			return consumer.ConsumeRetryLater, nil
		}

		// 开启数据库事务
		tx := global.DB.Begin()

		var sellDetail model.StockSellDetail
		// 根据订单号查询库存扣减历史表中，库存状态为1已扣减的订单
		if result := tx.Model(&model.StockSellDetail{}).Where(&model.StockSellDetail{OrderSn: orderInfo.OrderSn, Status: 1}).First(&sellDetail); result.RowsAffected == 0 {
			// 如果未查询到
			return consumer.ConsumeSuccess, nil
		}

		// 如果查询到，说明库存已扣减，需要逐个商品库存归还
		for _, orderGood := range sellDetail.Detail {
			// sql:update stocks set stocks = stocks + orderGood.Num where goods = orderGood.Goods
			if result := tx.Model(&model.Inventory{}).Where(&model.Inventory{Goods: orderGood.Goods}).Update("stocks", gorm.Expr("stocks+?", orderGood.Num)); result.RowsAffected == 0 {
				tx.Rollback()
				return consumer.ConsumeRetryLater, nil
			}
		}

		// 更新StockSellDetail表中，此订单号的库存状态为2已归还
		if result := tx.Model(&model.StockSellDetail{}).Where("order_sn = ? AND status = ?", orderInfo.OrderSn, 1).Update("status", 2); result.RowsAffected == 0 {
			tx.Rollback()
			return consumer.ConsumeRetryLater, nil
		}

		tx.Commit()
	}
	return consumer.ConsumeSuccess, nil
}*/

// 库存归还
func AutoReback(ctx context.Context, msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
	type OrderInfo struct {
		OrderSn string // 订单号
	}

	for _, msg := range msgs {
		// 解析消息体
		var orderInfo OrderInfo
		if err := json.Unmarshal(msg.Body, &orderInfo); err != nil {
			zap.S().Errorf("解析订单消息失败: %v, 消息体: %s", err, string(msg.Body))
			return consumer.ConsumeRetryLater, nil // 解析失败重试
		}

		// 查询扣减历史
		var sellDetail model.StockSellDetail
		preCheckErr := global.DB.Where("order_sn = ? AND status = ?", orderInfo.OrderSn, 1).
			First(&sellDetail).Error
		if preCheckErr != nil {
			if errors.Is(preCheckErr, gorm.ErrRecordNotFound) {
				// 未查询到已扣减记录，则不用归还库存
				return consumer.ConsumeSuccess, nil
			}
			// 数据库异常，重试
			zap.S().Errorf("预查询扣减历史失败: %v", preCheckErr)
			return consumer.ConsumeRetryLater, nil
		}

		// 提取商品列表并按ID排序（避免死锁）
		goodsList := sellDetail.Detail
		sort.Slice(goodsList, func(i, j int) bool {
			return goodsList[i].Goods < goodsList[j].Goods // 按商品ID升序
		})

		// 创建独立上下文用于锁续约
		lockCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		// 加分布式锁
		var locks []*redsync.Mutex
		for _, good := range goodsList {
			lockKey := fmt.Sprintf("goods_%d", good.Goods)
			mutex := rs.NewMutex(lockKey,
				redsync.WithExpiry(5*time.Second), // 锁超时时间
				redsync.WithTries(3))              // 重试次数
			if err := mutex.Lock(); err != nil {
				// 加锁失败，释放已获取的锁
				releaseLocks(locks)
				zap.S().Errorf("获取商品[%d]归还锁失败: %v", good.Goods, err)
				return consumer.ConsumeRetryLater, nil
			}
			locks = append(locks, mutex)

			// 启动锁续约协程
			go func(m *redsync.Mutex, ctx context.Context, goodsID int32) {
				ticker := time.NewTicker(2 * time.Second) // 每2秒续约一次
				defer ticker.Stop()
				for {
					select {
					case <-ticker.C:
						if _, err := m.Extend(); err != nil {
							zap.S().Errorf("商品[%d]锁续约失败: %v", goodsID, err)
							return
						}
					case <-ctx.Done():
						return
					}
				}
			}(mutex, lockCtx, good.Goods)
		}

		// 开启数据库事务
		tx := global.DB.Begin()
		if tx.Error != nil {
			releaseLocks(locks)
			zap.S().Errorf("开启事务失败: %v", tx.Error)
			return consumer.ConsumeRetryLater, nil
		}

		// 再次校验扣减历史状态（加锁后二次确认，防止并发修改）
		var currentDetail model.StockSellDetail
		// 使用行锁，防止其它接口的请求修改记录，比如：扣减库存接口将此订单状态改为1
		if err := tx.Where("order_sn = ? AND status = ?", orderInfo.OrderSn, 1).
			First(&currentDetail).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				tx.Rollback()
				releaseLocks(locks)
				return consumer.ConsumeSuccess, nil
			}
			// 数据库异常，回滚并重试
			tx.Rollback()
			releaseLocks(locks)
			zap.S().Errorf("二次查询扣减历史失败: %v", err)
			return consumer.ConsumeRetryLater, nil
		}

		// 执行库存归还（原子操作）
		for _, good := range goodsList {
			// 检查库存记录是否存在（防御性检查）
			var inv model.Inventory
			if err := tx.Where("goods = ?", good.Goods).First(&inv).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					zap.S().Errorf("商品[%d]库存记录不存在，无法归还", good.Goods)
					tx.Rollback()
					releaseLocks(locks)
					return consumer.ConsumeRetryLater, nil
				}
				zap.S().Errorf("查询商品[%d]库存失败: %v", good.Goods, err)
				tx.Rollback()
				releaseLocks(locks)
				return consumer.ConsumeRetryLater, nil
			}

			// 原子化归还库存
			res := tx.Model(&model.Inventory{}).
				Where("goods = ?", good.Goods).
				Update("stocks", gorm.Expr("stocks + ?", good.Num))
			if res.RowsAffected == 0 {
				zap.S().Errorf("商品[%d]库存归还失败，未找到可更新记录", good.Goods)
				tx.Rollback()
				releaseLocks(locks)
				return consumer.ConsumeRetryLater, nil
			}
		}

		// 更新扣减历史状态为"已归还"（幂等性保证）
		res := tx.Model(&model.StockSellDetail{}).
			Where("order_sn = ? AND status = ?", orderInfo.OrderSn, 1).
			Update("status", 2)
		if res.RowsAffected == 0 {
			zap.S().Warnf("订单[%s]状态已被修改，无需重复归还", orderInfo.OrderSn)
			tx.Rollback()
			releaseLocks(locks)
			return consumer.ConsumeSuccess, nil
		}

		// 提交事务并检查结果
		if err := tx.Commit().Error; err != nil {
			tx.Rollback()
			releaseLocks(locks)
			zap.S().Errorf("提交归还事务失败: %v", err)
			return consumer.ConsumeRetryLater, nil
		}

		// 所有操作完成，释放锁
		releaseLocks(locks)
	}
	return consumer.ConsumeSuccess, nil
}

// 封装锁释放函数，处理释放失败的日志记录
func releaseLocks(locks []*redsync.Mutex) {
	for _, l := range locks {
		if l == nil {
			continue
		}
		// 检查释放结果，记录错误
		if ok, err := l.Unlock(); !ok || err != nil {
			zap.S().Errorf("释放锁失败: %v (是否已过期: %v)", err, !ok)
		}
	}
}
