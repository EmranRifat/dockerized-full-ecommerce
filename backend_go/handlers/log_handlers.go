package handlers

import (
	"math"
	"strconv"
	"strings"

	"go-fiber-api/models"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type apiLogStats struct {
	Total        int64   `json:"total"`
	Success      int64   `json:"success"`
	Info         int64   `json:"info"`
	Warning      int64   `json:"warning"`
	Error        int64   `json:"error"`
	AvgLatencyMs float64 `json:"avg_latency_ms"`
}

// GET /api/logs -> paginated & filterable API request/response logs
func GetAPILogs(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		q := strings.TrimSpace(c.Query("q", ""))
		level := strings.ToLower(strings.TrimSpace(c.Query("level", "")))
		method := strings.ToUpper(strings.TrimSpace(c.Query("method", "")))
		page := c.QueryInt("page", 1)
		limit := c.QueryInt("limit", 20)

		if page < 1 {
			page = 1
		}
		if limit < 1 || limit > 100 {
			limit = 20
		}
		offset := (page - 1) * limit

		tx := db.Model(&models.APILog{})

		if q != "" {
			like := "%" + strings.ToLower(q) + "%"
			if statusNum, err := strconv.Atoi(q); err == nil {
				tx = tx.Where(
					"LOWER(path) LIKE ? OR LOWER(method) LIKE ? OR LOWER(ip) LIKE ? OR LOWER(query) LIKE ? OR LOWER(request_body) LIKE ? OR LOWER(response_body) LIKE ? OR LOWER(error_message) LIKE ? OR status_code = ?",
					like, like, like, like, like, like, like, statusNum,
				)
			} else {
				tx = tx.Where(
					"LOWER(path) LIKE ? OR LOWER(method) LIKE ? OR LOWER(ip) LIKE ? OR LOWER(query) LIKE ? OR LOWER(request_body) LIKE ? OR LOWER(response_body) LIKE ? OR LOWER(error_message) LIKE ?",
					like, like, like, like, like, like, like,
				)
			}
		}

		if level != "" && level != "all" {
			tx = tx.Where("LOWER(level) = ?", level)
		}

		if method != "" && method != "ALL" {
			tx = tx.Where("UPPER(method) = ?", method)
		}

		var total int64
		if err := tx.Count(&total).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "Failed to count API logs",
			})
		}

		var logs []models.APILog
		if err := tx.Order("id DESC").Limit(limit).Offset(offset).Find(&logs).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "Failed to retrieve API logs",
			})
		}

		// Compute aggregate stats across all stored logs
		var stats apiLogStats
		type levelAgg struct {
			Level string
			Cnt   int64
		}
		var rows []levelAgg
		if err := db.Model(&models.APILog{}).
			Select("LOWER(level) as level, COUNT(*) as cnt").
			Group("LOWER(level)").
			Scan(&rows).Error; err == nil {
			for _, r := range rows {
				stats.Total += r.Cnt
				switch r.Level {
				case "success":
					stats.Success = r.Cnt
				case "info":
					stats.Info = r.Cnt
				case "warning":
					stats.Warning = r.Cnt
				case "error":
					stats.Error = r.Cnt
				}
			}
		}

		var avgRow struct {
			Avg float64
		}
		if err := db.Model(&models.APILog{}).
			Select("COALESCE(AVG(latency_ms), 0) as avg").
			Scan(&avgRow).Error; err == nil {
			stats.AvgLatencyMs = math.Round(avgRow.Avg*100) / 100
		}

		totalPages := int((total + int64(limit) - 1) / int64(limit))
		if totalPages < 1 {
			totalPages = 1
		}

		return c.JSON(fiber.Map{
			"success":     true,
			"count":       len(logs),
			"total":       total,
			"page":        page,
			"limit":       limit,
			"total_pages": totalPages,
			"stats":       stats,
			"data":        logs,
		})
	}
}

// GET /api/logs/:id -> fetch a single API log by ID
func GetAPILogByID(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, err := strconv.ParseUint(strings.TrimSpace(c.Params("id")), 10, 64)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "Invalid log ID",
			})
		}

		var item models.APILog
		if err := db.First(&item, id).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
					"success": false,
					"error":   "API log not found",
				})
			}
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "Failed to fetch API log",
			})
		}

		return c.JSON(fiber.Map{
			"success": true,
			"data":    item,
		})
	}
}

// DELETE /api/logs -> clear all stored API logs
func ClearAPILogs(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		res := db.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&models.APILog{})
		if res.Error != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "Failed to clear API logs",
			})
		}

		return c.JSON(fiber.Map{
			"success": true,
			"message": "All API logs cleared",
			"deleted": res.RowsAffected,
		})
	}
}

// DELETE /api/logs/:id -> delete a single API log
func DeleteAPILog(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		id, err := strconv.ParseUint(strings.TrimSpace(c.Params("id")), 10, 64)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"error":   "Invalid log ID",
			})
		}

		res := db.Delete(&models.APILog{}, id)
		if res.Error != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"error":   "Failed to delete API log",
			})
		}
		if res.RowsAffected == 0 {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"success": false,
				"error":   "API log not found",
			})
		}

		return c.JSON(fiber.Map{
			"success": true,
			"message": "API log deleted",
		})
	}
}
