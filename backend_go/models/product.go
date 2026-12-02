package models

import "time"

type Product struct {
	ID          uint      `json:"id"          gorm:"primaryKey"`
	Name        string    `json:"name"        gorm:"size:120;not null"`
	Price       float64   `json:"price"       gorm:"not null;check:price >= 0"`
	InStock     bool      `json:"in_stock"    gorm:"not null;default:true"`
	Stock       int       `json:"stock"       gorm:"not null;default:10"`
	Category    string    `json:"category"    gorm:"size:80;not null;default:'accessories'"`
	Description string    `json:"description" gorm:"type:text;not null;default:''"`
	Thumbnail   string    `json:"thumbnail"   gorm:"type:text;not null;default:''"`
	Status      string    `json:"status"      gorm:"size:32;not null;default:'pending'"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
