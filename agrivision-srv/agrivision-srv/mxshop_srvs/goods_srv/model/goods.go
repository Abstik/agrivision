package model

import (
	"context"
	"strconv"

	"gorm.io/gorm"

	"mxshop_srvs/goods_srv/global"
)

// 商品表（品牌和分类）相关

// 类别（分类）
type Category struct {
	BaseModel
	Name string `gorm:"type:varchar(20);not null" json:"name"`

	// ParentCategoryID是外键字段
	ParentCategoryID int32 `json:"parent"` // 父类别ID
	// ParentCategory定义当前类和父类的关联，便于加载父分类的详细信息，属于BelongsTo关系，gorm会默认外键gorm:"foreignKey:ParentCategoryID;references:ID"
	ParentCategory *Category `json:"-"` // 这个字段主要用于 GORM 查询时的内部管理，不返回到JSON响应中避免嵌套死循环                                                             // 父类别（gorm中自己指向自己的类型，用指针)
	// SubCategory定义当前类和子类别的关联，便于加载所有子分类的详细信息，属于HasMany关系，必须重写外键：子类别中的ParentCategoryID是外键指向当前类别的ID
	SubCategory []*Category `gorm:"foreignKey:ParentCategoryID;references:ID" json:"sub_category"` // 外键子类别（创建外键关联：子类别中的父类别id——父类别id）

	Level int32 `gorm:"type:int;not null;default:1" json:"level"` // 级别
	IsTab bool  `gorm:"default:false;not null" json:"is_tab"`     // 是否首页展示
}

/*最终的数据库结构
CREATE TABLE categories (
    id INT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(20) NOT NULL,
    parent_category_id INT,
    level INT NOT NULL DEFAULT 1,
    is_tab BOOLEAN NOT NULL DEFAULT FALSE,
    created_at DATETIME,
    updated_at DATETIME,
    FOREIGN KEY (parent_category_id) REFERENCES categories(id) ON DELETE SET NULL
);*/

// 品牌
type Brands struct {
	BaseModel
	Name string `gorm:"type:varchar(20);not null"`
	Logo string `gorm:"type:varchar(200);default:'';not null"`
}

// 类别和品牌关联表
type GoodsCategoryBrand struct {
	BaseModel
	CategoryID int32    `gorm:"type:int;index:idx_category_brand,unique"`
	Category   Category // 定义的关联关系，表结构中无实际字段

	BrandsID int32  `gorm:"type:int;index:idx_category_brand,unique"`
	Brands   Brands // 定义的关联关系，表结构中无实际字段
}

// 轮播图
type Banner struct {
	BaseModel
	Image string `gorm:"type:varchar(200);not null"`
	Url   string `gorm:"type:varchar(200);not null"`
	Index int32  `gorm:"type:int;default:1;not null"` // 排序
}

// 商品表
type Goods struct {
	BaseModel

	// 分类和品牌两个外键
	CategoryID int32 `gorm:"type:int;not null"`
	Category   Category
	BrandsID   int32 `gorm:"type:int;not null"`
	Brands     Brands

	OnSale   bool `gorm:"default:false;not null"` // 是否上架
	ShipFree bool `gorm:"default:false;not null"` // 是否包邮
	IsNew    bool `gorm:"default:false;not null"` // 是否新品
	IsHot    bool `gorm:"default:false;not null"` // 是否热卖（广告位，给钱后设置其为热卖商品）

	Name            string   `gorm:"type:varchar(50);not null"`   // 商品名称
	GoodsSn         string   `gorm:"type:varchar(50);not null"`   // 商品编号（与商家仓库内商品对应）
	ClickNum        int32    `gorm:"type:int;default:0;not null"` // 点击量（商品被用户从列表页点进详情页）
	SoldNum         int32    `gorm:"type:int;default:0;not null"` // 销量
	FavNum          int32    `gorm:"type:int;default:0;not null"` // 收藏量
	MarketPrice     float32  `gorm:"not null"`                    // 市场价（平时价）
	ShopPrice       float32  `gorm:"not null"`                    // 销售价（活动价）
	GoodsBrief      string   `gorm:"type:varchar(100);not null"`  // 商品简介
	Images          GormList `gorm:"type:varchar(1000);not null"` // 商品图片（多张）
	DescImages      GormList `gorm:"type:varchar(1000);not null"` // 商品详情页图片（多张）
	GoodsFrontImage string   `gorm:"type:varchar(200);not null"`  // 商品封面图（一张）
}

func (g *Goods) AfterCreate(tx *gorm.DB) (err error) {
	esModel := EsGoods{
		ID:          g.ID,
		CategoryID:  g.CategoryID,
		BrandsID:    g.BrandsID,
		OnSale:      g.OnSale,
		ShipFree:    g.ShipFree,
		IsNew:       g.IsNew,
		IsHot:       g.IsHot,
		Name:        g.Name,
		ClickNum:    g.ClickNum,
		SoldNum:     g.SoldNum,
		FavNum:      g.FavNum,
		MarketPrice: g.MarketPrice,
		GoodsBrief:  g.GoodsBrief,
		ShopPrice:   g.ShopPrice,
	}

	_, err = global.EsClient.Index().Index(esModel.GetIndexName()).BodyJson(esModel).Id(strconv.Itoa(int(g.ID))).Do(context.Background())
	if err != nil {
		return err
	}
	return nil
}

func (g *Goods) AfterUpdate(tx *gorm.DB) (err error) {
	esModel := EsGoods{
		ID:          g.ID,
		CategoryID:  g.CategoryID,
		BrandsID:    g.BrandsID,
		OnSale:      g.OnSale,
		ShipFree:    g.ShipFree,
		IsNew:       g.IsNew,
		IsHot:       g.IsHot,
		Name:        g.Name,
		ClickNum:    g.ClickNum,
		SoldNum:     g.SoldNum,
		FavNum:      g.FavNum,
		MarketPrice: g.MarketPrice,
		GoodsBrief:  g.GoodsBrief,
		ShopPrice:   g.ShopPrice,
	}

	_, err = global.EsClient.Update().Index(esModel.GetIndexName()).
		Doc(esModel).Id(strconv.Itoa(int(g.ID))).Do(context.Background())
	if err != nil {
		return err
	}
	return nil
}

func (g *Goods) AfterDelete(tx *gorm.DB) (err error) {
	_, err = global.EsClient.Delete().Index(EsGoods{}.GetIndexName()).Id(strconv.Itoa(int(g.ID))).Do(context.Background())
	if err != nil {
		return err
	}
	return nil
}
