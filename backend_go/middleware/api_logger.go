package middleware

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"go-fiber-api/models"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

const (
	maxRequestBodyLogBytes  = 16 * 1024 // 16 KB
	maxResponseBodyLogBytes = 32 * 1024 // 32 KB
)

var sensitiveHeaderKeys = map[string]bool{
	"authorization":       true,
	"cookie":              true,
	"set-cookie":          true,
	"x-api-key":           true,
	"proxy-authorization": true,
}

var sensitiveBodyKeys = map[string]bool{
	"password":         true,
	"confirm_password": true,
	"confirmpassword":  true,
	"old_password":     true,
	"new_password":     true,
	"token":            true,
	"access_token":     true,
	"refresh_token":    true,
	"secret":           true,
}

func levelFromStatus(status int) string {
	switch {
	case status >= 500:
		return "error"
	case status >= 400:
		return "warning"
	case status >= 200 && status < 300:
		return "success"
	default:
		return "info"
	}
}

func truncateString(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := s[:maxBytes]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut + "\n... [truncated]"
}

func sanitizeJSONValue(v interface{}) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(val))
		for k, item := range val {
			if sensitiveBodyKeys[strings.ToLower(k)] {
				out[k] = "[REDACTED]"
			} else {
				out[k] = sanitizeJSONValue(item)
			}
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(val))
		for i, item := range val {
			out[i] = sanitizeJSONValue(item)
		}
		return out
	default:
		return v
	}
}

func formatLoggedBody(raw []byte, contentType string, maxBytes int, redactSensitive bool) string {
	if len(raw) == 0 {
		return ""
	}
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "multipart/form-data") {
		return fmt.Sprintf("[multipart/form-data payload: %d bytes]", len(raw))
	}
	if strings.HasPrefix(ct, "image/") ||
		strings.HasPrefix(ct, "video/") ||
		strings.HasPrefix(ct, "audio/") ||
		strings.Contains(ct, "application/octet-stream") ||
		strings.Contains(ct, "application/pdf") {
		return fmt.Sprintf("[binary payload (%s): %d bytes]", contentType, len(raw))
	}

	copied := string(raw)
	if !utf8.ValidString(copied) {
		return fmt.Sprintf("[non-utf8 payload: %d bytes]", len(raw))
	}

	if redactSensitive && (strings.Contains(ct, "application/json") || strings.HasPrefix(strings.TrimSpace(copied), "{") || strings.HasPrefix(strings.TrimSpace(copied), "[")) {
		var parsed interface{}
		if err := json.Unmarshal(raw, &parsed); err == nil {
			sanitized := sanitizeJSONValue(parsed)
			if encoded, err := json.Marshal(sanitized); err == nil {
				return truncateString(string(encoded), maxBytes)
			}
		}
	}

	return truncateString(copied, maxBytes)
}

func captureHeadersJSON(visit func(func(key, value []byte))) string {
	headers := make(map[string]string)
	visit(func(key, value []byte) {
		k := string(key)
		v := string(value)
		if sensitiveHeaderKeys[strings.ToLower(k)] {
			if strings.HasPrefix(strings.ToLower(v), "bearer ") {
				headers[k] = "Bearer [REDACTED]"
			} else {
				headers[k] = "[REDACTED]"
			}
		} else {
			headers[k] = v
		}
	})
	encoded, err := json.Marshal(headers)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

// APILogger captures all /api/* HTTP requests and responses and persists them asynchronously in PostgreSQL.
func APILogger(db *gorm.DB) fiber.Handler {
	return func(c *fiber.Ctx) error {
		method := strings.Clone(c.Method())
		path := strings.Clone(c.Path())

		// Only log /api/* routes, skip CORS preflight and /api/logs itself to avoid recursive log spam
		if method == fiber.MethodOptions ||
			!strings.HasPrefix(path, "/api") ||
			path == "/api/logs" ||
			strings.HasPrefix(path, "/api/logs/") {
			return c.Next()
		}

		start := time.Now()

		// Copy request metadata and body before c.Next() (Fiber reuses fasthttp buffers after handler returns)
		query := strings.Clone(string(c.Request().URI().QueryString()))
		ip := strings.Clone(c.IP())
		if fwd := strings.TrimSpace(c.Get("X-Forwarded-For")); fwd != "" {
			ip = strings.Clone(strings.Split(fwd, ",")[0])
		}
		userAgent := truncateString(strings.Clone(c.Get("User-Agent")), 500)
		reqContentType := strings.Clone(c.Get("Content-Type"))
		reqHeadersJSON := captureHeadersJSON(func(fn func(k, v []byte)) {
			c.Request().Header.VisitAll(fn)
		})
		reqBodyCopy := append([]byte(nil), c.Body()...)
		reqBodyLogged := formatLoggedBody(reqBodyCopy, reqContentType, maxRequestBodyLogBytes, true)

		// Execute downstream handler
		chainErr := c.Next()
		errMsg := ""
		if chainErr != nil {
			errMsg = chainErr.Error()
			// Finalize response status & body via Fiber's ErrorHandler so we log the actual HTTP response
			if err := c.App().ErrorHandler(c, chainErr); err != nil {
				_ = c.SendStatus(fiber.StatusInternalServerError)
			}
		}

		latencyMs := float64(time.Since(start).Microseconds()) / 1000.0
		statusCode := c.Response().StatusCode()
		resContentType := strings.Clone(string(c.Response().Header.ContentType()))
		resHeadersJSON := captureHeadersJSON(func(fn func(k, v []byte)) {
			c.Response().Header.VisitAll(fn)
		})
		resBodyCopy := append([]byte(nil), c.Response().Body()...)
		resBodyLogged := formatLoggedBody(resBodyCopy, resContentType, maxResponseBodyLogBytes, false)

		entry := models.APILog{
			Method:          method,
			Path:            truncateString(path, 500),
			Query:           query,
			StatusCode:      statusCode,
			Level:           levelFromStatus(statusCode),
			LatencyMs:       latencyMs,
			IP:              truncateString(strings.TrimSpace(ip), 64),
			UserAgent:       userAgent,
			RequestHeaders:  reqHeadersJSON,
			RequestBody:     reqBodyLogged,
			ResponseHeaders: resHeadersJSON,
			ResponseBody:    resBodyLogged,
			ErrorMessage:    errMsg,
			CreatedAt:       time.Now(),
		}

		go func(logItem models.APILog) {
			if db == nil {
				return
			}
			_ = db.Create(&logItem).Error
		}(entry)

		return nil
	}
}
