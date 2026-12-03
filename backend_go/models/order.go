package models

import "time"

type Order struct {
	ID              uint      `json:"id"                gorm:"primaryKey"`
	OrderID         string    `json:"order_id"          gorm:"size:100;uniqueIndex;not null"`
	CustomerName    string    `json:"customer_name"     gorm:"size:150;not null"`
	FirstName       string    `json:"first_name"        gorm:"size:80;not null;default:''"`
	LastName        string    `json:"last_name"         gorm:"size:80;not null;default:''"`
	Email           string    `json:"email"             gorm:"size:150;not null;default:''"`
	Phone           string    `json:"phone"             gorm:"size:40;not null;default:''"`
	AddressLine1    string    `json:"address_line1"     gorm:"size:255;not null;default:''"`
	AddressLine2    string    `json:"address_line2"     gorm:"size:255;not null;default:''"`
	City            string    `json:"city"              gorm:"size:100;not null;default:''"`
	StateOrProvince string    `json:"state_or_province" gorm:"size:100;not null;default:''"`
	PostalCode      string    `json:"postal_code"       gorm:"size:30;not null;default:''"`
	Country         string    `json:"country"           gorm:"size:100;not null;default:''"`
	PaymentMethod   string    `json:"payment_method"    gorm:"size:40;not null;default:'cod'"`
	OrderNotes      string    `json:"order_notes"       gorm:"type:text;not null;default:''"`
	ItemsJSON       string    `json:"items_json"        gorm:"type:text;not null;default:'[]'"`
	Subtotal        float64   `json:"subtotal"          gorm:"not null;default:0"`
	ShippingFee     float64   `json:"shipping_fee"      gorm:"not null;default:0"`
	Tax             float64   `json:"tax"               gorm:"not null;default:0"`
	Discount        float64   `json:"discount"          gorm:"not null;default:0"`
	TotalAmount     float64   `json:"total_amount"      gorm:"not null;check:total_amount >= 0"`
	Currency        string    `json:"currency"          gorm:"size:10;not null;default:'USD'"`
	TrackingNumber  string    `json:"tracking_number"   gorm:"size:80;not null;default:''"`
	Status          string    `json:"status"            gorm:"size:50;not null;default:'pending'"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}
