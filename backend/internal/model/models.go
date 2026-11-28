package model

import (
	"gorm.io/gorm"
	"time"
)

type Category struct {
	ID          string     `gorm:"type:uuid;primaryKey"`
	Name        string     `gorm:"size:80;not null"`
	NameKey     string     `gorm:"size:80;uniqueIndex;not null"`
	Description *string    `gorm:"size:300"`
	SortOrder   int        `gorm:"not null;default:0"`
	IsActive    bool       `gorm:"not null;default:true"`
	MenuItems   []MenuItem `gorm:"foreignKey:CategoryID;constraint:OnDelete:RESTRICT"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
type MenuItem struct {
	ID          string            `gorm:"type:uuid;primaryKey"`
	CategoryID  string            `gorm:"type:uuid;not null;index:menu_items_catalog_idx,priority:1"`
	Category    Category          `gorm:"foreignKey:CategoryID;constraint:OnDelete:RESTRICT"`
	Name        string            `gorm:"size:120;not null"`
	Slug        string            `gorm:"size:160;uniqueIndex;not null"`
	Description *string           `gorm:"type:text"`
	BasePrice   string            `gorm:"type:numeric(12,2);not null"`
	ImageURL    *string           `gorm:"type:text"`
	IsAvailable bool              `gorm:"not null;default:true;index:menu_items_catalog_idx,priority:2"`
	IsFeatured  bool              `gorm:"not null;default:false"`
	Variants    []MenuItemVariant `gorm:"foreignKey:MenuItemID;constraint:OnDelete:RESTRICT"`
	DeletedAt   gorm.DeletedAt    `gorm:"index"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
type MenuItemVariant struct {
	ID              string   `gorm:"type:uuid;primaryKey"`
	MenuItemID      string   `gorm:"type:uuid;not null;uniqueIndex:menu_item_variants_active_name_idx,priority:1,where:is_active"`
	MenuItem        MenuItem `gorm:"foreignKey:MenuItemID;constraint:OnDelete:RESTRICT"`
	Name            string   `gorm:"size:60;not null"`
	NameKey         string   `gorm:"size:60;not null;uniqueIndex:menu_item_variants_active_name_idx,priority:2,where:is_active"`
	AdditionalPrice string   `gorm:"type:numeric(12,2);not null;default:0"`
	SortOrder       int      `gorm:"not null;default:0"`
	IsActive        bool     `gorm:"not null;default:true"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
type RestaurantTable struct {
	ID         string  `gorm:"type:uuid;primaryKey"`
	Label      string  `gorm:"size:50;uniqueIndex;not null"`
	PublicCode string  `gorm:"size:48;uniqueIndex;not null"`
	IsActive   bool    `gorm:"not null;default:true"`
	Orders     []Order `gorm:"foreignKey:TableID;constraint:OnDelete:RESTRICT"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}
type Order struct {
	ID                 string          `gorm:"type:uuid;primaryKey"`
	OrderNumber        string          `gorm:"size:32;uniqueIndex;not null"`
	TrackingToken      string          `gorm:"size:128;uniqueIndex;not null"`
	IdempotencyKey     string          `gorm:"type:uuid;uniqueIndex;not null"`
	RequestHash        *string         `gorm:"size:64"`
	TableID            string          `gorm:"type:uuid;not null;index"`
	Table              RestaurantTable `gorm:"foreignKey:TableID;constraint:OnDelete:RESTRICT"`
	TableLabelSnapshot string          `gorm:"size:50;not null"`
	CustomerName       string          `gorm:"size:80;not null"`
	Status             string          `gorm:"size:20;not null;index:orders_status_created_idx,priority:1"`
	PaymentMethod      string          `gorm:"size:10;not null"`
	PaymentStatus      string          `gorm:"size:10;not null"`
	SubtotalAmount     string          `gorm:"type:numeric(12,2);not null"`
	TotalAmount        string          `gorm:"type:numeric(12,2);not null"`
	PaidAt             *time.Time
	CompletedAt        *time.Time
	CancelledAt        *time.Time
	Items              []OrderItem          `gorm:"foreignKey:OrderID;constraint:OnDelete:RESTRICT"`
	StatusHistory      []OrderStatusHistory `gorm:"foreignKey:OrderID;constraint:OnDelete:RESTRICT"`
	CreatedAt          time.Time            `gorm:"index:orders_status_created_idx,priority:2;index:orders_completed_at_idx"`
	UpdatedAt          time.Time
}
type OrderItem struct {
	ID                   string           `gorm:"type:uuid;primaryKey"`
	OrderID              string           `gorm:"type:uuid;not null;index"`
	Order                Order            `gorm:"foreignKey:OrderID;constraint:OnDelete:RESTRICT"`
	MenuItemID           *string          `gorm:"type:uuid;index"`
	MenuItem             *MenuItem        `gorm:"foreignKey:MenuItemID;constraint:OnDelete:SET NULL"`
	VariantID            *string          `gorm:"type:uuid;index"`
	Variant              *MenuItemVariant `gorm:"foreignKey:VariantID;constraint:OnDelete:SET NULL"`
	MenuItemNameSnapshot string           `gorm:"size:120;not null"`
	VariantNameSnapshot  *string          `gorm:"size:60"`
	UnitPrice            string           `gorm:"type:numeric(12,2);not null"`
	Quantity             int              `gorm:"not null"`
	Note                 *string          `gorm:"size:200"`
	LineTotal            string           `gorm:"type:numeric(12,2);not null"`
}
type OrderStatusHistory struct {
	ID         string  `gorm:"type:uuid;primaryKey"`
	OrderID    string  `gorm:"type:uuid;not null;index"`
	Order      Order   `gorm:"foreignKey:OrderID;constraint:OnDelete:RESTRICT"`
	FromStatus *string `gorm:"size:20"`
	ToStatus   string  `gorm:"size:20;not null"`
	Note       *string `gorm:"size:300"`
	CreatedAt  time.Time
}
