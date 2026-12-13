package models

import "time"

type Notification struct {
	ID           uint      `json:"id"            gorm:"primaryKey"`
	Type         string    `json:"type"          gorm:"size:50;not null;default:'order_created';index"`
	Title        string    `json:"title"         gorm:"size:200;not null"`
	Message      string    `json:"message"       gorm:"type:text;not null"`
	OrderID      string    `json:"order_id"      gorm:"size:100;not null;default:'';index"`
	OrderDBID    uint      `json:"order_db_id"   gorm:"not null;default:0;index"`
	CustomerName string    `json:"customer_name" gorm:"size:150;not null;default:''"`
	TotalAmount  float64   `json:"total_amount"  gorm:"not null;default:0"`
	Currency     string    `json:"currency"      gorm:"size:10;not null;default:'USD'"`
	Status       string    `json:"status"        gorm:"size:50;not null;default:'pending'"`
	IsRead       bool      `json:"is_read"       gorm:"not null;default:false;index"`
	CreatedAt    time.Time `json:"created_at"    gorm:"index"`
}
