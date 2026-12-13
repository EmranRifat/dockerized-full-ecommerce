package handlers

import (
	"strconv"
	"strings"

	"go-fiber-api/models"
	"go-fiber-api/realtime"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// GET /api/notifications -> retrieve recent order notifications and unread count
func GetNotifications(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		limit := c.QueryInt("limit", 30)
		if limit < 1 || limit > 100 {
			limit = 30
		}

		unreadOnly := strings.EqualFold(strings.TrimSpace(c.Query("unread", "")), "true")

		var notifications []models.Notification
		tx := db.Model(&models.Notification{})
		if unreadOnly {
			tx = tx.Where("is_read = ?", false)
		}

		if err := tx.Order("id DESC").Limit(limit).Find(&notifications).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "failed to retrieve notifications",
			})
		}

		var unreadCount int64
		if err := db.Model(&models.Notification{}).Where("is_read = ?", false).Count(&unreadCount).Error; err != nil {
			unreadCount = 0
		}

		return c.JSON(fiber.Map{
			"success":      true,
			"count":        len(notifications),
			"unread_count": unreadCount,
			"data":         notifications,
		})
	}
}

// PATCH /api/notifications/:id/read -> mark a single notification as read
func MarkNotificationRead(db *gorm.DB, hub *realtime.NotificationHub) fiber.Handler {
	return func(c *fiber.Ctx) error {
		rawID := strings.TrimSpace(c.Params("id"))
		numID, err := strconv.Atoi(rawID)
		if err != nil || numID <= 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "invalid notification id",
			})
		}

		var notif models.Notification
		if err := db.First(&notif, numID).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
					"success": false,
					"error":   "notification not found",
				})
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "db error",
			})
		}

		if !notif.IsRead {
			if err := db.Model(&notif).Update("is_read", true).Error; err != nil {
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
					"success": false,
					"error":   "failed to mark notification as read",
				})
			}
			notif.IsRead = true
			hub.BroadcastNotificationsRead(notif.ID, false)
		}

		return c.JSON(fiber.Map{
			"success": true,
			"data":    notif,
		})
	}
}

// PATCH /api/notifications/read-all -> mark all unread notifications as read
func MarkAllNotificationsRead(db *gorm.DB, hub *realtime.NotificationHub) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if err := db.Model(&models.Notification{}).Where("is_read = ?", false).Update("is_read", true).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "failed to mark notifications as read",
			})
		}

		hub.BroadcastNotificationsRead(0, true)

		return c.JSON(fiber.Map{
			"success": true,
			"message": "All notifications marked as read",
		})
	}
}

// DELETE /api/notifications/:id -> delete a single notification
func DeleteNotification(db *gorm.DB, hub *realtime.NotificationHub) fiber.Handler {
	return func(c *fiber.Ctx) error {
		rawID := strings.TrimSpace(c.Params("id"))
		numID, err := strconv.Atoi(rawID)
		if err != nil || numID <= 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "invalid notification id",
			})
		}

		if err := db.Delete(&models.Notification{}, numID).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "failed to delete notification",
			})
		}

		hub.BroadcastNotificationDeleted(uint(numID))

		return c.JSON(fiber.Map{
			"success": true,
			"id":      numID,
		})
	}
}

// DELETE /api/notifications -> clear all notifications
func ClearNotifications(db *gorm.DB, hub *realtime.NotificationHub) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if err := db.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.Notification{}).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "failed to clear notifications",
			})
		}

		hub.BroadcastNotificationsCleared()

		return c.JSON(fiber.Map{
			"success": true,
			"message": "All notifications cleared",
		})
	}
}
