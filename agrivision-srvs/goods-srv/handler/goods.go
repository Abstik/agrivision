package handler

import (
	"context"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"agrivision-srvs/goods-srv/global"
	"agrivision-srvs/goods-srv/model"
	"agrivision-srvs/goods-srv/proto"
)

type GoodsServer struct {
	proto.UnimplementedGoodsServer
}

// 将 model.Goods(Entity) 转换为 proto.GoodsInfoResponse(VO)
func ModelToResponse(goods model.Goods) proto.GoodsInfoResponse {
	return proto.GoodsInfoResponse{
		Id:              goods.ID,
		CategoryId:      goods.CategoryID,
		Name:            goods.Name,
		GoodsSn:         goods.GoodsSn,
		ClickNum:        goods.ClickNum,
		SoldNum:         goods.SoldNum,
		FavNum:          goods.FavNum,
		MarketPrice:     goods.MarketPrice,
		ShopPrice:       goods.ShopPrice,
		GoodsBrief:      goods.GoodsBrief,
		ShipFree:        goods.ShipFree,
		GoodsFrontImage: goods.GoodsFrontImage,
		IsNew:           goods.IsNew,
		IsHot:           goods.IsHot,
		OnSale:          goods.OnSale,
		DescImages:      goods.DescImages,
		Images:          goods.Images,
		Category: &proto.CategoryBriefInfoResponse{
			Id:   goods.Category.ID,
			Name: goods.Category.Name,
		},
		Brand: &proto.BrandInfoResponse{
			Id:   goods.Brands.ID,
			Name: goods.Brands.Name,
			Logo: goods.Brands.Logo,
		},
	}
}

// 指定条件查询商品列表
func (s *GoodsServer) GoodsList(ctx context.Context, req *proto.GoodsFilterRequest) (*proto.GoodsListResponse, error) {
	// 响应结构体
	goodsListResponse := &proto.GoodsListResponse{}
	// 查询的sql语句
	var subQuery string
	// 创建id切片，用来存储查询到的三级分类id集合
	categoryIds := make([]interface{}, 0)

	// 1.根据最高级分类id TopCategory 查询此分类下的所有三级分类的id
	if req.TopCategory > 0 {
		var category model.Category
		// 根据TopCategory查询指定的最高级分类（包含level）
		if result := global.DB.First(&category, req.TopCategory); result.RowsAffected == 0 {
			return nil, status.Errorf(codes.NotFound, "商品分类不存在")
		}

		// 根据查询到的最高级分类的级别level，拼凑相应的sql，目的是查询此分类对应的所有三级分类
		if category.Level == 1 { // 如果此分类是一级分类
			subQuery = fmt.Sprintf("select id from category where parent_category_id in (select id from category WHERE parent_category_id=%d)", req.TopCategory)
		} else if category.Level == 2 { // 如果此分类是二级分类
			subQuery = fmt.Sprintf("select id from category WHERE parent_category_id=%d", req.TopCategory)
		} else if category.Level == 3 { // 如果此分类是三级分类
			subQuery = fmt.Sprintf("select id from category WHERE id=%d", req.TopCategory)
		}

		type Result struct {
			ID int32
		}
		var results []Result // 封装结果的id集合

		// 用拼凑好的sql查询三级分类，将分类id封装到results集合
		global.DB.Model(model.Category{}).Raw(subQuery).Scan(&results)

		// 将id集合填充到categoryIds中
		for _, re := range results {
			categoryIds = append(categoryIds, re.ID)
		}
	}

	// 2.分页查询，根据三级分类id集合查询这些分类下的所有商品
	if req.Pages == 0 {
		req.Pages = 1
	}
	switch {
	case req.PagePerNums > 100:
		req.PagePerNums = 100
	case req.PagePerNums <= 0:
		req.PagePerNums = 10
	}

	// 构建查询sql语句
	db := global.DB.Model(&model.Goods{})
	if len(categoryIds) > 0 {
		db = db.Where("category_id IN ?", categoryIds)
	}

	// 查询总数
	var total int64
	db.Count(&total)
	goodsListResponse.Total = int32(total)

	// 查询商品表，同时预加载类别和品牌信息
	var goods []model.Goods
	re := db.Preload("Category").Preload("Brands").
		Offset(int((req.Pages - 1) * req.PagePerNums)).
		Limit(int(req.PagePerNums)).
		Find(&goods)
	if re.Error != nil {
		return nil, re.Error
	}

	for _, good := range goods {
		goodsInfoResponse := ModelToResponse(good)
		goodsListResponse.Data = append(goodsListResponse.Data, &goodsInfoResponse)
	}

	return goodsListResponse, nil
}

// 批量查询商品的信息（不查询对应的品牌和分类信息）
func (s *GoodsServer) BatchGetGoods(ctx context.Context, req *proto.BatchGoodsIdInfo) (*proto.GoodsListResponse, error) {
	goodsListResponse := &proto.GoodsListResponse{}
	var goods []model.Goods

	// 根据id集合批量查询商品， 将信息封装到goods中
	result := global.DB.Where(req.Id).Find(&goods)
	for _, good := range goods {
		// 将good转换为proto.GoodsInfoResponse
		goodsInfoResponse := ModelToResponse(good)
		goodsListResponse.Data = append(goodsListResponse.Data, &goodsInfoResponse)
	}
	goodsListResponse.Total = int32(result.RowsAffected)
	return goodsListResponse, nil
}

// 查询商品信息（单个）（查询对应的品牌和分类信息）
func (s *GoodsServer) GetGoodsDetail(ctx context.Context, req *proto.GoodInfoRequest) (*proto.GoodsInfoResponse, error) {
	var goods model.Goods

	if result := global.DB.Preload("Category").Preload("Brands").First(&goods, req.Id); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.NotFound, "商品不存在")
	}
	goodsInfoResponse := ModelToResponse(goods)
	return &goodsInfoResponse, nil
}

// 新增商品
func (s *GoodsServer) CreateGoods(ctx context.Context, req *proto.CreateGoodsInfo) (*proto.GoodsInfoResponse, error) {
	var category model.Category
	if result := global.DB.First(&category, req.CategoryId); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "商品分类不存在")
	}

	var brand model.Brands
	if result := global.DB.First(&brand, req.BrandId); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "品牌不存在")
	}

	// 封装商品信息，没有stocks库存字段
	goods := model.Goods{
		Brands:     brand,
		BrandsID:   brand.ID,
		Category:   category,
		CategoryID: category.ID,

		Name:            req.Name,
		GoodsSn:         req.GoodsSn,
		MarketPrice:     req.MarketPrice,
		ShopPrice:       req.ShopPrice,
		GoodsBrief:      req.GoodsBrief,
		ShipFree:        req.ShipFree,
		Images:          req.Images,
		DescImages:      req.DescImages,
		GoodsFrontImage: req.GoodsFrontImage,
		IsNew:           req.IsNew,
		IsHot:           req.IsHot,
		OnSale:          req.OnSale,
	}

	tx := global.DB.Begin()
	result := tx.Save(&goods)
	if result.Error != nil {
		tx.Rollback()
		return nil, result.Error
	}
	tx.Commit()

	return &proto.GoodsInfoResponse{
		Id: goods.ID,
	}, nil
}

// 删除商品
func (s *GoodsServer) DeleteGoods(ctx context.Context, req *proto.DeleteGoodsInfo) (*emptypb.Empty, error) {
	if result := global.DB.Delete(&model.Goods{BaseModel: model.BaseModel{ID: req.Id}}, req.Id); result.Error != nil {
		return nil, status.Errorf(codes.NotFound, "商品不存在")
	}
	return &emptypb.Empty{}, nil
}

// 更新商品详情信息
func (s *GoodsServer) UpdateGoods(ctx context.Context, req *proto.CreateGoodsInfo) (*emptypb.Empty, error) {
	var goods model.Goods

	if result := global.DB.First(&goods, req.Id); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.NotFound, "商品不存在")
	}

	// 如果分类id是零值，表示只更新商品状态
	if req.CategoryId == 0 {
		goods.IsNew = req.IsNew
		goods.IsHot = req.IsHot
		goods.OnSale = req.OnSale

		tx := global.DB.Begin()
		result := tx.Select("is_new", "is_hot", "on_sale").Save(&goods)
		if result.Error != nil {
			tx.Rollback()
			return nil, result.Error
		}
		tx.Commit()
		return &emptypb.Empty{}, nil
	}

	// 如果不是零值，表示更新商品信息
	var category model.Category
	if result := global.DB.First(&category, req.CategoryId); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "商品分类不存在")
	}
	goods.CategoryID = req.CategoryId

	var brand model.Brands
	if result := global.DB.First(&brand, req.BrandId); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "品牌不存在")
	}
	goods.BrandsID = req.BrandId

	goods.Name = req.Name
	goods.GoodsSn = req.GoodsSn
	goods.MarketPrice = req.MarketPrice
	goods.ShopPrice = req.ShopPrice
	goods.GoodsBrief = req.GoodsBrief
	goods.ShipFree = req.ShipFree
	goods.Images = req.Images
	goods.DescImages = req.DescImages
	goods.GoodsFrontImage = req.GoodsFrontImage

	tx := global.DB.Begin()
	result := tx.Select("category_id", "brands_id", "name", "goods_sn", "market_price", "shop_price", "goods_brief", "ship_free", "images", "desc_images", "goods_front_image").Save(&goods)
	if result.Error != nil {
		tx.Rollback()
		return nil, result.Error
	}
	tx.Commit()
	return &emptypb.Empty{}, nil
}
