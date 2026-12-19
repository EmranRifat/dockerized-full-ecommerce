package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go-fiber-api/models"
	"go-fiber-api/realtime"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

func publishOrderNotification(db *gorm.DB, hub *realtime.NotificationHub, notif models.Notification) {
	if notif.CreatedAt.IsZero() {
		notif.CreatedAt = time.Now()
	}
	if db != nil {
		_ = db.Create(&notif).Error
	}
	if hub != nil {
		hub.BroadcastOrderNotification(notif)
	}
}

type createOrderItemInput struct {
	ID            string  `json:"id"`
	ProductID     string  `json:"productId"`
	Slug          string  `json:"slug"`
	Name          string  `json:"name"`
	Price         float64 `json:"price"`
	Image         string  `json:"image"`
	SelectedSize  string  `json:"selectedSize"`
	SelectedColor struct {
		Name string `json:"name"`
		Hex  string `json:"hex"`
	} `json:"selectedColor"`
	Quantity int `json:"quantity"`
}

type createOrderTotalsInput struct {
	Subtotal float64 `json:"subtotal"`
	Shipping float64 `json:"shipping"`
	Tax      float64 `json:"tax"`
	Discount float64 `json:"discount"`
	Total    float64 `json:"total"`
}

type createOrderInput struct {
	FirstName       string                 `json:"firstName"`
	LastName        string                 `json:"lastName"`
	Email           string                 `json:"email"`
	Phone           string                 `json:"phone"`
	AddressLine1    string                 `json:"addressLine1"`
	AddressLine2    string                 `json:"addressLine2"`
	City            string                 `json:"city"`
	StateOrProvince string                 `json:"stateOrProvince"`
	PostalCode      string                 `json:"postalCode"`
	Country         string                 `json:"country"`
	PaymentMethod   string                 `json:"paymentMethod"`
	OrderNotes      string                 `json:"orderNotes"`
	Items           []createOrderItemInput `json:"items"`
	Totals          createOrderTotalsInput `json:"totals"`
}

func randomHexUpper(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%X", time.Now().UnixNano()%1000000)
	}
	return strings.ToUpper(hex.EncodeToString(b))
}

// POST /api/orders -> create a new order and persist in PostgreSQL
func CreateOrder(db *gorm.DB, hub *realtime.NotificationHub) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var in createOrderInput
		if err := c.BodyParser(&in); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "invalid request body",
			})
		}

		firstName := strings.TrimSpace(in.FirstName)
		lastName := strings.TrimSpace(in.LastName)
		fullName := strings.TrimSpace(firstName + " " + lastName)
		if fullName == "" {
			return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{
				"success": false,
				"error":   "customer name is required",
			})
		}
		if strings.TrimSpace(in.Phone) == "" {
			return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{
				"success": false,
				"error":   "phone number is required",
			})
		}
		if strings.TrimSpace(in.AddressLine1) == "" {
			return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{
				"success": false,
				"error":   "shipping address is required",
			})
		}
		if len(in.Items) == 0 {
			return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{
				"success": false,
				"error":   "order must contain at least one item",
			})
		}

		paymentMethod := strings.ToLower(strings.TrimSpace(in.PaymentMethod))
		if paymentMethod == "" {
			paymentMethod = "cod"
		}

		itemsBytes, err := json.Marshal(in.Items)
		if err != nil {
			itemsBytes = []byte("[]")
		}

		totalAmount := in.Totals.Total
		if totalAmount <= 0 {
			var computed float64
			for _, item := range in.Items {
				computed += item.Price * float64(item.Quantity)
			}
			totalAmount = computed
		}

		orderRef := fmt.Sprintf("ORD-%d-%s", time.Now().Year(), randomHexUpper(3))
		trackingNum := fmt.Sprintf("TRK-%s", randomHexUpper(5))

		// Keep orders_id_seq in sync in case seeded rows existed
		_ = db.Exec(
			`SELECT setval(pg_get_serial_sequence('orders', 'id'), COALESCE((SELECT MAX(id) FROM orders), 0) + 1, false)`,
		).Error

		order := models.Order{
			OrderID:         orderRef,
			CustomerName:    fullName,
			FirstName:       firstName,
			LastName:        lastName,
			Email:           strings.TrimSpace(in.Email),
			Phone:           strings.TrimSpace(in.Phone),
			AddressLine1:    strings.TrimSpace(in.AddressLine1),
			AddressLine2:    strings.TrimSpace(in.AddressLine2),
			City:            strings.TrimSpace(in.City),
			StateOrProvince: strings.TrimSpace(in.StateOrProvince),
			PostalCode:      strings.TrimSpace(in.PostalCode),
			Country:         strings.TrimSpace(in.Country),
			PaymentMethod:   paymentMethod,
			OrderNotes:      strings.TrimSpace(in.OrderNotes),
			ItemsJSON:       string(itemsBytes),
			Subtotal:        in.Totals.Subtotal,
			ShippingFee:     in.Totals.Shipping,
			Tax:             in.Totals.Tax,
			Discount:        in.Totals.Discount,
			TotalAmount:     totalAmount,
			Currency:        "USD",
			TrackingNumber:  trackingNum,
			Status:          "pending",
		}

		if err := db.Create(&order).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "failed to save order",
			})
		}

		publishOrderNotification(db, hub, models.Notification{
			Type:         "order_created",
			Title:        "New Order Received",
			Message:      fmt.Sprintf("%s placed order %s ($%.2f)", order.CustomerName, order.OrderID, order.TotalAmount),
			OrderID:      order.OrderID,
			OrderDBID:    order.ID,
			CustomerName: order.CustomerName,
			TotalAmount:  order.TotalAmount,
			Currency:     order.Currency,
			Status:       order.Status,
			IsRead:       false,
		})

		return c.Status(fiber.StatusCreated).JSON(fiber.Map{
			"success": true,
			"message": "Order placed successfully",
			"data":    order,
		})
	}
}

// GetAllOrders retrieves paginated orders from the database
func GetAllOrders(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var orders []models.Order

		q := strings.TrimSpace(c.Query("q", ""))
		status := strings.ToLower(strings.TrimSpace(c.Query("status", "")))
		page := c.QueryInt("page", 1)
		limit := c.QueryInt("limit", 10)

		if page < 1 {
			page = 1
		}
		if limit < 1 || limit > 100 {
			limit = 10
		}
		offset := (page - 1) * limit

		tx := db.Model(&models.Order{})
		if q != "" {
			like := "%" + strings.ToLower(q) + "%"
			tx = tx.Where(
				"LOWER(order_id) LIKE ? OR LOWER(customer_name) LIKE ? OR LOWER(email) LIKE ? OR LOWER(phone) LIKE ?",
				like, like, like, like,
			)
		}
		if status != "" && status != "all" {
			tx = tx.Where("LOWER(status) = ?", status)
		}

		var total int64
		if err := tx.Count(&total).Error; err != nil {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to count orders",
			})
		}

		if err := tx.Order("id DESC").Limit(limit).Offset(offset).Find(&orders).Error; err != nil {
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to retrieve orders",
			})
		}

		totalPages := int((total + int64(limit) - 1) / int64(limit))
		if totalPages < 1 {
			totalPages = 1
		}

		return c.JSON(fiber.Map{
			"success":     true,
			"count":       len(orders),
			"total":       total,
			"page":        page,
			"limit":       limit,
			"total_pages": totalPages,
			"data":        orders,
		})
	}
}

// PATCH /api/orders/:id -> update order status in PostgreSQL
func UpdateOrderStatus(db *gorm.DB, hub *realtime.NotificationHub) fiber.Handler {
	return func(c *fiber.Ctx) error {
		rawID := strings.TrimSpace(c.Params("id"))
		var body struct {
			Status string `json:"status"`
		}
		if err := c.BodyParser(&body); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "invalid request body",
			})
		}

		nextStatus := strings.ToLower(strings.TrimSpace(body.Status))
		validStatuses := map[string]bool{
			"pending":    true,
			"processing": true,
			"shipped":    true,
			"delivered":  true,
			"completed":  true,
			"cancelled":  true,
		}
		if !validStatuses[nextStatus] {
			return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{
				"success": false,
				"error":   "invalid order status",
			})
		}

		var order models.Order
		var err error
		if numID, parseErr := strconv.Atoi(rawID); parseErr == nil && numID > 0 {
			err = db.Where("id = ?", numID).First(&order).Error
		} else {
			err = db.Where("order_id = ?", rawID).First(&order).Error
		}
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
					"success": false,
					"error":   "Order not found",
				})
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "db error",
			})
		}

		prevStatus := order.Status
		if err := db.Model(&order).Update("status", nextStatus).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "failed to update order status",
			})
		}
		order.Status = nextStatus

		if prevStatus != nextStatus {
			publishOrderNotification(db, hub, models.Notification{
				Type:         "order_status_updated",
				Title:        "Order Status Updated",
				Message:      fmt.Sprintf("Order %s (%s) moved from %s to %s", order.OrderID, order.CustomerName, prevStatus, nextStatus),
				OrderID:      order.OrderID,
				OrderDBID:    order.ID,
				CustomerName: order.CustomerName,
				TotalAmount:  order.TotalAmount,
				Currency:     order.Currency,
				Status:       nextStatus,
				IsRead:       false,
			})
		}

		return c.JSON(fiber.Map{
			"success": true,
			"message": "Order status updated successfully",
			"data":    order,
		})
	}
}

// DELETE /api/orders/:id -> delete an order from PostgreSQL
func DeleteOrder(db *gorm.DB, hub *realtime.NotificationHub) fiber.Handler {
	return func(c *fiber.Ctx) error {
		rawID := strings.TrimSpace(c.Params("id"))
		var order models.Order
		var err error
		if numID, parseErr := strconv.Atoi(rawID); parseErr == nil && numID > 0 {
			err = db.Where("id = ?", numID).First(&order).Error
		} else {
			err = db.Where("order_id = ?", rawID).First(&order).Error
		}
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
					"success": false,
					"error":   "Order not found",
				})
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "db error",
			})
		}

		if err := db.Delete(&order).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "failed to delete order",
			})
		}

		publishOrderNotification(db, hub, models.Notification{
			Type:         "order_deleted",
			Title:        "Order Deleted",
			Message:      fmt.Sprintf("Order %s (%s) was removed", order.OrderID, order.CustomerName),
			OrderID:      order.OrderID,
			OrderDBID:    order.ID,
			CustomerName: order.CustomerName,
			TotalAmount:  order.TotalAmount,
			Currency:     order.Currency,
			Status:       "cancelled",
			IsRead:       false,
		})

		return c.JSON(fiber.Map{
			"success": true,
			"message": "Order deleted successfully",
			"id":      order.ID,
		})
	}
}

// GetOrderByID retrieves a single order by numeric id or order_id reference
func GetOrderByID(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		rawID := strings.TrimSpace(c.Params("id"))
		var order models.Order
		var err error

		if numID, parseErr := strconv.Atoi(rawID); parseErr == nil && numID > 0 {
			err = db.Where("id = ?", numID).First(&order).Error
		} else {
			err = db.Where("order_id = ?", rawID).First(&order).Error
		}

		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return c.Status(404).JSON(fiber.Map{
					"error": "Order not found",
				})
			}
			return c.Status(500).JSON(fiber.Map{
				"error": "Failed to retrieve order",
			})
		}

		return c.JSON(fiber.Map{
			"success": true,
			"data":    order,
		})
	}
}
