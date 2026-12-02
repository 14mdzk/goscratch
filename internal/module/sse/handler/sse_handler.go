package handler

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/14mdzk/goscratch/internal/platform/http/middleware"
	"github.com/14mdzk/goscratch/internal/port"
	"github.com/14mdzk/goscratch/pkg/apperr"
	"github.com/14mdzk/goscratch/pkg/response"
)

const (
	defaultHeartbeatInterval = 30 * time.Second
	defaultWriteDeadline     = 10 * time.Second
)

var sseFieldSanitizer = strings.NewReplacer("\r", "", "\n", "")

// Handler handles SSE HTTP requests
type Handler struct {
	broker            port.SSEBroker
	heartbeatInterval time.Duration
}

// NewHandler creates a new SSE handler
func NewHandler(broker port.SSEBroker) *Handler {
	return &Handler{
		broker:            broker,
		heartbeatInterval: defaultHeartbeatInterval,
	}
}

// WithHeartbeat configures the SSE keep-alive ping interval when d > 0.
func (h *Handler) WithHeartbeat(d time.Duration) *Handler {
	if d > 0 {
		h.heartbeatInterval = d
	}
	return h
}

// BroadcastRequest represents a broadcast request body
type BroadcastRequest struct {
	Event  string `json:"event"`
	Data   string `json:"data"`
	Topic  string `json:"topic,omitempty"`
	UserID string `json:"user_id,omitempty"`
}

// Subscribe handles the SSE stream endpoint
func (h *Handler) Subscribe(c *fiber.Ctx) error {
	userID := middleware.GetUserID(c)
	if userID == "" {
		return response.Unauthorized(c, "Authentication required")
	}

	// Parse optional topics
	var topics []string
	if topicsParam := c.Query("topics"); topicsParam != "" {
		for _, t := range strings.Split(topicsParam, ",") {
			t = strings.TrimSpace(t)
			if t != "" {
				topics = append(topics, t)
			}
		}
	}

	// Generate per-connection UUID — keying by userID would let a second tab
	// from the same user silently overwrite the first subscription, leaking the
	// first stream's goroutine (block-ship #11/#12).
	connID := uuid.NewString()

	// Bind connection to authenticated userID alongside optional topics so
	// SendToUser delivers privately across tabs without topic wildcard leaks.
	ch := h.broker.SubscribeUser(connID, userID, topics...)

	// Set SSE headers
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")

	broker := h.broker
	conn := c.Context().Conn()
	heartbeat := h.heartbeatInterval
	if heartbeat <= 0 {
		heartbeat = defaultHeartbeatInterval
	}

	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		defer broker.Unsubscribe(connID)

		// FastHTTP installs server.WriteTimeout once at response start, which
		// would kill idle long-lived SSE streams after e.g. 10s before the
		// first heartbeat. Clear the initial deadline while idle and enforce a
		// bounded per-write deadline on each flush instead.
		if conn != nil {
			_ = conn.SetWriteDeadline(time.Time{})
		}

		ticker := time.NewTicker(heartbeat)
		defer ticker.Stop()

		for {
			select {
			case event, ok := <-ch:
				if !ok {
					return
				}
				if err := writeWithDeadline(conn, func() error {
					return writeSSEEvent(w, event)
				}); err != nil {
					return
				}
			case <-ticker.C:
				if err := writeWithDeadline(conn, func() error {
					if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
						return err
					}
					return w.Flush()
				}); err != nil {
					return
				}
			}
		}
	})

	return nil
}

func writeWithDeadline(conn net.Conn, fn func() error) error {
	if conn != nil {
		_ = conn.SetWriteDeadline(time.Now().Add(defaultWriteDeadline))
		defer func() {
			_ = conn.SetWriteDeadline(time.Time{})
		}()
	}
	return fn()
}

func writeSSEEvent(w *bufio.Writer, event port.Event) error {
	if id := sseFieldSanitizer.Replace(event.ID); id != "" {
		if _, err := fmt.Fprintf(w, "id: %s\n", id); err != nil {
			return err
		}
	}
	if evName := sseFieldSanitizer.Replace(event.Event); evName != "" {
		if _, err := fmt.Fprintf(w, "event: %s\n", evName); err != nil {
			return err
		}
	}
	if len(event.Data) > 0 {
		normalized := strings.ReplaceAll(string(event.Data), "\r\n", "\n")
		normalized = strings.ReplaceAll(normalized, "\r", "\n")
		for _, line := range strings.Split(normalized, "\n") {
			if _, err := fmt.Fprintf(w, "data: %s\n", line); err != nil {
				return err
			}
		}
	}
	if event.Retry > 0 {
		if _, err := fmt.Fprintf(w, "retry: %d\n", event.Retry); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprint(w, "\n"); err != nil {
		return err
	}
	return w.Flush()
}

// Broadcast handles broadcasting an event to all clients, a specific topic, or a specific user
func (h *Handler) Broadcast(c *fiber.Ctx) error {
	var req BroadcastRequest
	if err := c.BodyParser(&req); err != nil {
		return response.Fail(c, apperr.BadRequestf("Invalid request body"))
	}

	if strings.ContainsAny(req.Event, "\r\n") {
		return response.Fail(c, apperr.BadRequestf("Event type must not contain newline characters"))
	}

	req.Event = strings.TrimSpace(req.Event)
	req.Topic = strings.TrimSpace(req.Topic)
	req.UserID = strings.TrimSpace(req.UserID)

	if req.Event == "" {
		return response.Fail(c, apperr.BadRequestf("Event type is required"))
	}
	if req.UserID != "" && req.Topic != "" {
		return response.Fail(c, apperr.BadRequestf("cannot specify both user_id and topic"))
	}

	event := port.NewEvent(req.Event, []byte(req.Data))

	switch {
	case req.UserID != "":
		h.broker.SendToUser(req.UserID, event)
	case req.Topic != "":
		h.broker.BroadcastToTopic(req.Topic, event)
	default:
		h.broker.Broadcast(event)
	}

	return response.Message(c, "Event broadcast successfully")
}

// ClientCount returns the number of connected SSE clients
func (h *Handler) ClientCount(c *fiber.Ctx) error {
	count := h.broker.ClientCount()
	return response.Success(c, fiber.Map{
		"count": count,
	})
}
