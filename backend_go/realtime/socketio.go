package realtime

import (
	"log"
	"strings"

	"go-fiber-api/models"

	"github.com/doquangtan/socketio/v4"
	"github.com/gofiber/fiber/v2"
)

const (
	EventOrderNotification   = "order:notification"
	EventNotificationsRead   = "notifications:read"
	EventNotificationsClear  = "notifications:cleared"
	EventNotificationDeleted = "notifications:deleted"
)

// NotificationHub wraps a Socket.IO v4 server mounted on Go Fiber
// and broadcasts real-time order notification events to connected clients.
type NotificationHub struct {
	io *socketio.Io
}

// NewNotificationHub initializes the Socket.IO v4 server and registers connection handlers.
func NewNotificationHub() *NotificationHub {
	io := socketio.New()

	io.OnConnection(func(socket *socketio.Socket) {
		log.Printf("[Socket.IO] Client connected: %s", socket.Id)

		socket.On("join:orders", func(payload *socketio.EventPayload) {
			if socket.Join != nil {
				socket.Join("orders")
			}
			if payload != nil && payload.Ack != nil {
				payload.Ack(map[string]any{
					"joined": true,
					"room":   "orders",
				})
			}
		})

		socket.On("join:room", func(payload *socketio.EventPayload) {
			if payload == nil || len(payload.Data) == 0 || socket.Join == nil {
				return
			}
			if room, ok := payload.Data[0].(string); ok {
				room = strings.TrimSpace(room)
				if room != "" {
					socket.Join(room)
				}
			}
		})

		socket.On("disconnect", func(payload *socketio.EventPayload) {
			log.Printf("[Socket.IO] Client disconnected: %s", socket.Id)
		})
	})

	return &NotificationHub{io: io}
}

// Mount attaches the Socket.IO middleware and `/socket.io` transport routes to Fiber.
func (h *NotificationHub) Mount(app *fiber.App) {
	if h == nil || h.io == nil || app == nil {
		return
	}
	app.Use("/", h.io.FiberMiddleware)
	app.Route("/socket.io", h.io.FiberRoute)
}

// Close shuts down the Socket.IO background loops gracefully.
func (h *NotificationHub) Close() {
	if h == nil || h.io == nil {
		return
	}
	h.io.Close()
}

// ConnectedCount returns the number of currently connected Socket.IO clients.
func (h *NotificationHub) ConnectedCount() int {
	if h == nil || h.io == nil {
		return 0
	}
	return len(h.io.Sockets())
}

// BroadcastOrderNotification emits a new order notification event to all connected clients.
func (h *NotificationHub) BroadcastOrderNotification(notif models.Notification) {
	if h == nil || h.io == nil {
		return
	}
	go func(n models.Notification) {
		if err := h.io.Emit(EventOrderNotification, n); err != nil {
			log.Printf("[Socket.IO] Failed to emit %s: %v", EventOrderNotification, err)
		}
	}(notif)
}

// BroadcastNotificationsRead notifies connected tabs that one or all notifications were marked read.
func (h *NotificationHub) BroadcastNotificationsRead(id uint, all bool) {
	if h == nil || h.io == nil {
		return
	}
	payload := map[string]any{
		"id":  id,
		"all": all,
	}
	go func() {
		if err := h.io.Emit(EventNotificationsRead, payload); err != nil {
			log.Printf("[Socket.IO] Failed to emit %s: %v", EventNotificationsRead, err)
		}
	}()
}

// BroadcastNotificationDeleted notifies connected tabs that a notification was removed.
func (h *NotificationHub) BroadcastNotificationDeleted(id uint) {
	if h == nil || h.io == nil {
		return
	}
	payload := map[string]any{"id": id}
	go func() {
		if err := h.io.Emit(EventNotificationDeleted, payload); err != nil {
			log.Printf("[Socket.IO] Failed to emit %s: %v", EventNotificationDeleted, err)
		}
	}()
}

// BroadcastNotificationsCleared notifies connected tabs that all notifications were cleared.
func (h *NotificationHub) BroadcastNotificationsCleared() {
	if h == nil || h.io == nil {
		return
	}
	go func() {
		if err := h.io.Emit(EventNotificationsClear, map[string]any{"cleared": true}); err != nil {
			log.Printf("[Socket.IO] Failed to emit %s: %v", EventNotificationsClear, err)
		}
	}()
}
