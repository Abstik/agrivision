package handler

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/apache/rocketmq-client-go/v2/consumer"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	goredislib "github.com/go-redis/redis/v8"
	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis/goredis/v8"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gorm"

	"mxshop_srvs/inventory_srv/global"
	"mxshop_srvs/inventory_srv/model"
	"mxshop_srvs/inventory_srv/proto"
)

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

// 多个商品库存扣减（下单时）
func (*InventoryServer) Sell(ctx context.Context, req *proto.SellInfo) (*emptypb.Empty, error) {
	// 什么时候需要回滚：1.未查询到商品库存信息 2.商品库存不足，则回滚所有商品库存的修改

	// 创建redis客户端
	client := goredislib.NewClient(&goredislib.Options{
		Addr: "127.0.0.1:6379",
	})
	// 初始化一个redis连接池
	pool := goredis.NewPool(client)
	// 创建 Redis 锁实例（redsync 用于分布式锁的管理。分布式锁可以用于保证在分布式系统中，同一时刻只有一个进程或线程能访问共享资源）
	rs := redsync.New(pool)

	// 开启数据库事务
	tx := global.DB.Begin()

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
		if result := global.DB.Where(&model.Inventory{Goods: goodInfo.GoodsId}).First(&inventory); result.RowsAffected == 0 {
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

// 库存归还
// 返回consumer.ConsumeSuccess表示此消息已经处理完毕，无需重复消费
func AutoReback(ctx context.Context, msgs ...*primitive.MessageExt) (consumer.ConsumeResult, error) {
	type OrderInfo struct {
		OrderSn string // 订单号
	}

	// 遍历消息，需要库存归还的订单
	for i := range msgs {
		// 重复归还的问题，接口应该确保幂等性，不能因为消息的重复发送导致一个订单的库存归还多次，没有扣减的库存不归还
		// 解决方式：新建一张表，这张表记录了详细的订单扣减细节，以及归还细节
		var orderInfo OrderInfo
		err := json.Unmarshal(msgs[i].Body, &orderInfo)
		if err != nil {
			zap.S().Errorf("解析json失败： %v\n", msgs[i].Body)
			return consumer.ConsumeSuccess, nil
		}

		// 开启数据库事务
		tx := global.DB.Begin()

		var sellDetail model.StockSellDetail
		// 查询StockSellDetail表中，此订单号并且库存状态为1已扣减的订单
		if result := tx.Model(&model.StockSellDetail{}).Where(&model.StockSellDetail{OrderSn: orderInfo.OrderSn, Status: 1}).First(&sellDetail); result.RowsAffected == 0 {
			// 如果未查询到，说明库存已归还
			return consumer.ConsumeSuccess, nil
		}

		// 如果查询到则逐个商品归还库存
		for _, orderGood := range sellDetail.Detail {
			// sql:update stocks set stocks = stocks + orderGood.Num where goods = orderGood.Goods
			if result := tx.Model(&model.Inventory{}).Where(&model.Inventory{Goods: orderGood.Goods}).Update("stocks", gorm.Expr("stocks+?", orderGood.Num)); result.RowsAffected == 0 {
				tx.Rollback()
				return consumer.ConsumeRetryLater, nil
			}
		}

		// 更新StockSellDetail表中，此订单号的库存状态为2已归还
		if result := tx.Model(&model.StockSellDetail{}).Where(&model.StockSellDetail{OrderSn: orderInfo.OrderSn}).Update("status", 2); result.RowsAffected == 0 {
			tx.Rollback()
			return consumer.ConsumeRetryLater, nil
		}

		tx.Commit()
		return consumer.ConsumeSuccess, nil
	}
	return consumer.ConsumeSuccess, nil
}
