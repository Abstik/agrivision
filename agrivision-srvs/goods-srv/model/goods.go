package model

// 商品表（品牌和分类）相关

// 类别（分类）
type Category struct {
	BaseModel
	Name string `gorm:"type:varchar(20);not null" json:"name"`

	// ParentCategoryID是外键字段
	ParentCategoryID *int32 `json:"parent"` // 父类别ID

	// ParentCategory定义当前类和父类的关联，便于加载父分类的详细信息，属于BelongsTo关系，gorm会默认外键gorm:"foreignKey:ParentCategoryID;references:ID"
	// 这个字段主要用于 GORM 查询时的内部管理，查询时可以通过Preload("ParentCategory")加载父分类，不返回到JSON响应中避免嵌套死循环。
	ParentCategory *Category `gorm:"foreignKey:ParentCategoryID;references:ID" json:"-"` // 父类别（gorm中自己指向自己的类型，用指针)

	// SubCategory定义当前类和子类别的关联，便于加载所有子分类的详细信息，属于HasMany关系
	// 必须指定外键：子类别中的ParentCategoryID是外键指向当前类别的ID
	// 查询时可以通过Preload("SubCategory")加载所有子分类
	SubCategory []*Category `gorm:"foreignKey:ParentCategoryID;references:ID" json:"sub_category"` // 外键子类别（创建外键关联：子类别中的父类别id——父类别id）

	Level int32 `gorm:"type:int;not null;default:1" json:"level"` // 级别
	IsTab bool  `gorm:"default:false;not null" json:"is_tab"`     // 是否首页展示
}

/*最终的数据库结构
create table category
(
    id                 int auto_increment   primary key,
    add_time           datetime(3)          null,
    update_time        datetime(3)          null,
    deleted_at         datetime(3)          null,
    is_deleted         tinyint(1)           null,
    name               varchar(20)          not null,
    parent_category_id int                  null,
    level              int        default 1 not null,
    is_tab             tinyint(1) default 0 not null,
    constraint fk_category_sub_category
        foreign key (parent_category_id) references category (id)
);*/

// 品牌
type Brands struct {
	BaseModel
	Name string `gorm:"type:varchar(20);not null"`
	Logo string `gorm:"type:varchar(200);default:'';not null"`
}

// 第三级类别和品牌关联表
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

	Name    string `gorm:"type:varchar(50);not null"` // 商品名称
	GoodsSn string `gorm:"type:varchar(50);not null"` // 商品编号（与商家仓库内商品对应）（可删）

	ClickNum int32 `gorm:"type:int;default:0;not null"` // 点击量（可删）
	SoldNum  int32 `gorm:"type:int;default:0;not null"` // 销量（可删）
	FavNum   int32 `gorm:"type:int;default:0;not null"` // 收藏量（可删）

	MarketPrice float32 `gorm:"not null"` // 市场价（平时价）
	ShopPrice   float32 `gorm:"not null"` // 本店价（活动价）

	GoodsBrief      string   `gorm:"type:varchar(100);not null"`  // 商品简介
	Images          GormList `gorm:"type:varchar(1000);not null"` // 商品图片（多张）
	DescImages      GormList `gorm:"type:varchar(1000);not null"` // 商品详情页图片（多张）
	GoodsFrontImage string   `gorm:"type:varchar(200);not null"`  // 商品封面图（一张）
}
