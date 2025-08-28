package handler

import (
	"context"
	"encoding/json"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"agrivision-srvs/goods-srv/global"
	"agrivision-srvs/goods-srv/model"
	"agrivision-srvs/goods-srv/proto"
)

/*分类相关接口*/
func (s *GoodsServer) CreateCategory(ctx context.Context, req *proto.CategoryInfoRequest) (*proto.CategoryInfoResponse, error) {
	category := model.Category{}
	category.Name = req.Name
	category.Level = req.Level
	category.IsTab = req.IsTab
	if req.Level != 1 {
		// 如果不是一级分类，则封装其父类别
		category.ParentCategoryID = &req.ParentCategory
	}

	// 创建分类
	tx := global.DB.Model(&model.Category{}).Create(&category)
	if tx.RowsAffected == 0 {
		return nil, status.Errorf(codes.Internal, "创建商品分类失败")
	}
	return &proto.CategoryInfoResponse{Id: category.ID}, nil
}

func (s *GoodsServer) DeleteCategory(ctx context.Context, req *proto.DeleteCategoryRequest) (*emptypb.Empty, error) {
	if result := global.DB.Delete(&model.Category{}, req.Id); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.NotFound, "商品分类不存在")
	}
	return &emptypb.Empty{}, nil
}

func (s *GoodsServer) UpdateCategory(ctx context.Context, req *proto.CategoryInfoRequest) (*emptypb.Empty, error) {
	var category model.Category

	if result := global.DB.First(&category, req.Id); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.NotFound, "商品分类不存在")
	}

	if req.Name != "" {
		category.Name = req.Name
	}
	if req.ParentCategory != 0 {
		category.ParentCategoryID = &req.ParentCategory
	}
	if req.Level != 0 {
		category.Level = req.Level
	}

	category.IsTab = req.IsTab

	global.DB.Save(&category)

	return &emptypb.Empty{}, nil
}

// 商品分类（查询所有分类，并按照分类等级依次展示）
func (s *GoodsServer) GetAllCategorysList(context.Context, *emptypb.Empty) (*proto.CategoryListResponse, error) {
	/*
		显示json如下
		[
			{
				"id":xxx,
				"name":"",
				"level":1,
				"is_tab":false,
				"parent":13xxx,
				"sub_category":[{
					"id":xxx,
					"name":"",
					"level":1,
					"is_tab":false,
					"sub_category":[]
				],}
			},
		]
	*/
	var categorys []model.Category
	// 通过Preload预加载 子类别（二级分类） 和 子类别的子类别（三级分类）
	global.DB.Where(&model.Category{Level: 1}).Preload("SubCategory.SubCategory").Find(&categorys)
	b, _ := json.Marshal(&categorys)
	return &proto.CategoryListResponse{JsonData: string(b)}, nil
}

// 查询当前分类及其子分类
func (s *GoodsServer) GetSubCategory(ctx context.Context, req *proto.CategoryListRequest) (*proto.SubCategoryListResponse, error) {
	categoryListResponse := proto.SubCategoryListResponse{}

	// 查询当前分类
	var category model.Category
	if result := global.DB.First(&category, req.Id); result.RowsAffected == 0 {
		return nil, status.Errorf(codes.NotFound, "商品分类不存在")
	}

	// 封装当前分类的信息
	categoryListResponse.Info = &proto.CategoryInfoResponse{
		Id:    category.ID,
		Name:  category.Name,
		Level: category.Level,
		IsTab: category.IsTab,
	}
	if category.ParentCategoryID != nil {
		categoryListResponse.Info.ParentCategory = *category.ParentCategoryID
	}

	var subCategory []model.Category
	var subCategoryResponse []*proto.CategoryInfoResponse

	// 根据当前分类的id查询子分类
	global.DB.Where(&model.Category{ParentCategoryID: &req.Id}).Find(&subCategory)
	for _, subCategory := range subCategory {
		subCategoryResponse = append(subCategoryResponse, &proto.CategoryInfoResponse{
			Id:             subCategory.ID,
			Name:           subCategory.Name,
			Level:          subCategory.Level,
			IsTab:          subCategory.IsTab,
			ParentCategory: *subCategory.ParentCategoryID,
		})
	}

	categoryListResponse.SubCategorys = subCategoryResponse
	return &categoryListResponse, nil
}
