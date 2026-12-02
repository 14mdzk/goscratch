package handler

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/14mdzk/goscratch/internal/adapter/sse"
	"github.com/14mdzk/goscratch/internal/port"
)

func setupTestApp(broker port.SSEBroker) (*fiber.App, *Handler) {
	app := fiber.New()
	h := NewHandler(broker)
	return app, h
}

func TestBroadcast(t *testing.T) {
	broker := sse.NewBroker(10)
	defer broker.Close()

	app, h := setupTestApp(broker)
	app.Post("/sse/broadcast", h.Broadcast)

	t.Run("successful broadcast", func(t *testing.T) {
		body := `{"event":"test-event","data":"hello world"}`
		req := httptest.NewRequest("POST", "/sse/broadcast", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		respBody, _ := io.ReadAll(resp.Body)
		var result map[string]interface{}
		json.Unmarshal(respBody, &result)
		assert.True(t, result["success"].(bool))
	})

	t.Run("broadcast to topic", func(t *testing.T) {
		body := `{"event":"test-event","data":"topic data","topic":"notifications"}`
		req := httptest.NewRequest("POST", "/sse/broadcast", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	})

	t.Run("broadcast to user", func(t *testing.T) {
		ch := broker.SubscribeUser("tab-1", "target-user")
		defer broker.Unsubscribe("tab-1")

		body := `{"event":"notification","data":"hello user","user_id":"target-user"}`
		req := httptest.NewRequest("POST", "/sse/broadcast", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		select {
		case ev := <-ch:
			assert.Equal(t, "notification", ev.Event)
			assert.Equal(t, []byte("hello user"), ev.Data)
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for user-targeted event")
		}
	})

	t.Run("rejects both user_id and topic", func(t *testing.T) {
		body := `{"event":"test-event","data":"x","topic":"news","user_id":"u1"}`
		req := httptest.NewRequest("POST", "/sse/broadcast", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
	})

	t.Run("rejects event with CR or LF", func(t *testing.T) {
		for _, body := range []string{
			`{"event":"bad\nevent","data":"x"}`,
			`{"event":"bad\revent","data":"x"}`,
		} {
			req := httptest.NewRequest("POST", "/sse/broadcast", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")

			resp, err := app.Test(req)
			require.NoError(t, err)
			assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
		}
	})

	t.Run("rejects whitespace-only event and trims targets", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/sse/broadcast", strings.NewReader(`{"event":"   ","data":"x"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)

		ch := broker.SubscribeUser("trim-tab", "trimmed-user")
		defer broker.Unsubscribe("trim-tab")

		reqTrim := httptest.NewRequest("POST", "/sse/broadcast", strings.NewReader(`{"event":"  notify  ","data":"hi","user_id":"  trimmed-user  "}`))
		reqTrim.Header.Set("Content-Type", "application/json")
		respTrim, err := app.Test(reqTrim)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusOK, respTrim.StatusCode)

		select {
		case ev := <-ch:
			assert.Equal(t, "notify", ev.Event)
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for trimmed user_id event")
		}
	})

	t.Run("missing event type", func(t *testing.T) {
		body := `{"data":"no event"}`
		req := httptest.NewRequest("POST", "/sse/broadcast", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
	})

	t.Run("invalid body", func(t *testing.T) {
		req := httptest.NewRequest("POST", "/sse/broadcast", strings.NewReader("not json"))
		req.Header.Set("Content-Type", "application/json")

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
	})
}

func TestClientCount(t *testing.T) {
	broker := sse.NewBroker(10)
	defer broker.Close()

	app, h := setupTestApp(broker)
	app.Get("/sse/clients", h.ClientCount)

	t.Run("zero clients initially", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/sse/clients", nil)

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		respBody, _ := io.ReadAll(resp.Body)
		var result map[string]interface{}
		json.Unmarshal(respBody, &result)
		assert.True(t, result["success"].(bool))

		data := result["data"].(map[string]interface{})
		assert.Equal(t, float64(0), data["count"])
	})

	t.Run("counts subscribed clients", func(t *testing.T) {
		broker.Subscribe("client-1")
		broker.Subscribe("client-2")

		req := httptest.NewRequest("GET", "/sse/clients", nil)

		resp, err := app.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusOK, resp.StatusCode)

		respBody, _ := io.ReadAll(resp.Body)
		var result map[string]interface{}
		json.Unmarshal(respBody, &result)

		data := result["data"].(map[string]interface{})
		assert.Equal(t, float64(2), data["count"])

		// Cleanup
		broker.Unsubscribe("client-1")
		broker.Unsubscribe("client-2")
	})
}

func TestSubscribe_Unauthorized(t *testing.T) {
	broker := sse.NewBroker(10)
	defer broker.Close()

	_, h := setupTestApp(broker)

	t.Run("returns unauthorized without user_id", func(t *testing.T) {
		noAuthApp := fiber.New()
		noAuthApp.Get("/sse/subscribe", h.Subscribe)

		req := httptest.NewRequest("GET", "/sse/subscribe", nil)

		resp, err := noAuthApp.Test(req)
		require.NoError(t, err)
		assert.Equal(t, fiber.StatusUnauthorized, resp.StatusCode)
	})
}

func TestSubscribe_StreamHeaders(t *testing.T) {
	broker := sse.NewBroker(10)

	app := fiber.New()
	h := NewHandler(broker)

	app.Get("/sse/subscribe", func(c *fiber.Ctx) error {
		c.Locals("user_id", "test-user-headers")
		return h.Subscribe(c)
	})

	// Close broker after subscription is established to end the stream. We
	// can no longer Unsubscribe by userID because the handler keys
	// subscriptions by per-connection UUID (block-ship #11/#12 fix).
	go func() {
		for i := 0; i < 50; i++ {
			if broker.ClientCount() > 0 {
				_ = broker.Close()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		_ = broker.Close()
	}()

	req := httptest.NewRequest("GET", "/sse/subscribe", nil)
	resp, err := app.Test(req, 5000)
	require.NoError(t, err)

	assert.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))
	assert.Equal(t, "no-cache", resp.Header.Get("Cache-Control"))
	assert.Equal(t, "keep-alive", resp.Header.Get("Connection"))
	assert.Equal(t, "no", resp.Header.Get("X-Accel-Buffering"))
}

func TestSubscribe_SendToUserMultiLineAndHeartbeat(t *testing.T) {
	broker := sse.NewBroker(10)

	app := fiber.New()
	h := NewHandler(broker).WithHeartbeat(15 * time.Millisecond)

	app.Get("/sse/subscribe", func(c *fiber.Ctx) error {
		c.Locals("user_id", "user-stream-1")
		return h.Subscribe(c)
	})

	go func() {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if broker.ClientCount() > 0 {
				broker.SendToUser("user-stream-1", port.NewEventWithID("e-1", "notify", []byte("line1\nline2")))
				broker.SendToUser("other-user", port.NewEvent("secret", []byte("must-not-appear")))
				time.Sleep(120 * time.Millisecond)
				_ = broker.Close()
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		_ = broker.Close()
	}()

	req := httptest.NewRequest("GET", "/sse/subscribe", nil)
	resp, err := app.Test(req, 5000)
	require.NoError(t, err)

	bodyBytes, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	body := string(bodyBytes)

	assert.Contains(t, body, "id: e-1\nevent: notify\ndata: line1\ndata: line2\n\n")
	assert.Contains(t, body, ": ping\n\n")
	assert.NotContains(t, body, "must-not-appear")
}

func TestWriteSSEEvent_SanitizesLineBreaks(t *testing.T) {
	cases := []struct {
		name  string
		event port.Event
		want  string
	}{
		{
			name: "bare CR in data becomes separate data line",
			event: port.Event{
				ID:    "1",
				Event: "notify",
				Data:  []byte("x\revent: logout\rid: 999"),
			},
			want: "id: 1\nevent: notify\ndata: x\ndata: event: logout\ndata: id: 999\n\n",
		},
		{
			name: "CRLF in data becomes single newline data line",
			event: port.Event{
				Event: "msg",
				Data:  []byte("a\r\nb\nc"),
			},
			want: "event: msg\ndata: a\ndata: b\ndata: c\n\n",
		},
		{
			name: "CR and LF stripped from id and event",
			event: port.Event{
				ID:    "id-1\r\nfake: hdr",
				Event: "ev\r\ndata: spoof",
				Data:  []byte("ok"),
			},
			want: "id: id-1fake: hdr\nevent: evdata: spoof\ndata: ok\n\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			bw := bufio.NewWriter(&buf)
			require.NoError(t, writeSSEEvent(bw, tc.event))
			assert.Equal(t, tc.want, buf.String())
		})
	}
}

func TestSubscribe_SurvivesPastWriteTimeout(t *testing.T) {
	broker := sse.NewBroker(10)
	t.Cleanup(func() { _ = broker.Close() })

	app := fiber.New(fiber.Config{
		WriteTimeout:          80 * time.Millisecond,
		DisableStartupMessage: true,
	})
	h := NewHandler(broker).WithHeartbeat(30 * time.Millisecond)

	app.Get("/sse/subscribe", func(c *fiber.Ctx) error {
		c.Locals("user_id", "long-lived-user")
		return h.Subscribe(c)
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srvErr := make(chan error, 1)
	go func() {
		srvErr <- app.Listener(ln)
	}()
	t.Cleanup(func() {
		_ = broker.Close()
		_ = app.ShutdownWithTimeout(time.Second)
	})

	resp, err := http.Get("http://" + ln.Addr().String() + "/sse/subscribe")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	type readResult struct {
		pings int
		gotEv bool
		err   error
	}
	resCh := make(chan readResult, 1)
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		var res readResult
		for scanner.Scan() {
			line := scanner.Text()
			if line == ": ping" {
				res.pings++
			}
			if line == "data: alive-after-write-timeout" {
				res.gotEv = true
			}
		}
		res.err = scanner.Err()
		resCh <- res
	}()

	// Wait comfortably past WriteTimeout (80ms) so multiple heartbeats fire on a
	// real TCP connection, then push an event and close the broker cleanly.
	time.Sleep(140 * time.Millisecond)
	broker.SendToUser("long-lived-user", port.NewEvent("ping-check", []byte("alive-after-write-timeout")))
	time.Sleep(40 * time.Millisecond)
	require.NoError(t, broker.Close())

	select {
	case res := <-resCh:
		require.NoError(t, res.err)
		assert.GreaterOrEqual(t, res.pings, 2, "expected at least 2 heartbeats past WriteTimeout")
		assert.True(t, res.gotEv, "expected live event after surviving past WriteTimeout")
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for SSE stream to close")
	}
}
