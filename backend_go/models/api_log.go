package models

import "time"

type APILog struct {
	ID              uint      `json:"id"               gorm:"primaryKey"`
	Method          string    `json:"method"           gorm:"size:16;index;not null"`
	Path            string    `json:"path"             gorm:"size:500;index;not null"`
	Query           string    `json:"query"            gorm:"type:text;not null;default:''"`
	StatusCode      int       `json:"status_code"      gorm:"index;not null"`
	Level           string    `json:"level"            gorm:"size:20;index;not null;default:'info'"`
	LatencyMs       float64   `json:"latency_ms"       gorm:"not null;default:0"`
	IP              string    `json:"ip"               gorm:"size:64;not null;default:''"`
	UserAgent       string    `json:"user_agent"       gorm:"size:500;not null;default:''"`
	RequestHeaders  string    `json:"request_headers"  gorm:"type:text;not null;default:'{}'"`
	RequestBody     string    `json:"request_body"     gorm:"type:text;not null;default:''"`
	ResponseHeaders string    `json:"response_headers" gorm:"type:text;not null;default:'{}'"`
	ResponseBody    string    `json:"response_body"    gorm:"type:text;not null;default:''"`
	ErrorMessage    string    `json:"error_message"    gorm:"type:text;not null;default:''"`
	CreatedAt       time.Time `json:"created_at"       gorm:"index"`
}
