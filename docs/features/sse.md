# Server-Sent Events (SSE)

## Overview

Real-time event streaming via Server-Sent Events. Clients subscribe to an SSE stream and receive events pushed by the server. Supports per-user private delivery (`SendToUser`), topic-based routing (`BroadcastToTopic`), global broadcasts (`Broadcast`), keep-alive heartbeats (`: ping`), and optional multi-instance fan-out over Redis Pub/Sub.

## API Endpoints

| Method | Path | Auth | Permission | Description |
|--------|------|------|------------|-------------|
| GET | `/api/sse/subscribe` | JWT | (none) | Subscribe to SSE event stream |
| POST | `/api/sse/broadcast` | JWT | `sse:broadcast` | Broadcast an event (global, topic, or user) |
| GET | `/api/sse/clients` | JWT | `sse:read` | Get connected client count on this instance |

## Request/Response Examples

### GET /api/sse/subscribe?topics=orders,notifications

**Query parameters:**

| Param | Type | Required | Description |
|-------|------|----------|-------------|
| `topics` | string | no | Comma-separated list of topics to subscribe to |

**Response:** `text/event-stream` (`Cache-Control: no-cache`, `Connection: keep-alive`, `X-Accel-Buffering: no`)

```
: ping

event: order.created
data: {"order_id": "123", "total": 99.99}

id: evt-456
event: notification
data: You have a new message

```

The SSE stream follows the standard format:
- `: ping` - Comment heartbeat sent every `sse.heartbeat_interval_sec` seconds so proxies keep idle streams alive
- `id:` - Optional event ID
- `event:` - Event type name
- `data:` - Event payload (multi-line payloads emit one `data:` line per newline)
- `retry:` - Optional reconnection time in milliseconds
- Each frame is terminated by a blank line

### POST /api/sse/broadcast

**Request:**
```json
{
  "event": "system.announcement",
  "data": "Scheduled maintenance at 2am UTC",
  "topic": "notifications"
}
```

Or target a specific user privately across all of their active tabs/connections:
```json
{
  "event": "notification",
  "data": "{\"id\":\"notif-1\",\"title\":\"Hello\"}",
  "user_id": "usr_abc123"
}
```

- `topic` and `user_id` are mutually exclusive (providing both returns `400 Bad Request`).
- Omitting both broadcasts the event to all connected clients.
- Use `SendToUser` (or `user_id`) for private user notifications; do **not** send private data over `BroadcastToTopic`, because clients subscribing without `?topics=` receive all topic broadcasts.

**Response (200):**
```json
{
  "success": true,
  "message": "Event broadcast successfully"
}
```

### GET /api/sse/clients

**Response (200):**
```json
{
  "success": true,
  "data": {
    "count": 42
  }
}
```

> Note: `ClientCount()` reports connections held by the local API instance handling the request, even when `sse.backend="redis"`.

## Configuration

| Key | Env | Default | Description |
|-----|-----|---------|-------------|
| `sse.enabled` | `SSE_ENABLED` | `false` | Enable the SSE broker |
| `sse.backend` | `SSE_BACKEND` | `"memory"` | Broker backend: `"memory"` (single instance) or `"redis"` (multi-replica Pub/Sub) |
| `sse.redis_channel` | `SSE_REDIS_CHANNEL` | `"sse:events:v1"` | Redis Pub/Sub channel when `sse.backend="redis"` |
| `sse.heartbeat_interval_sec` | `SSE_HEARTBEAT_INTERVAL_SEC` | `30` | Keep-alive `: ping` interval in seconds (<= 0 defaults to 30s) |

- When `sse.enabled=false`, a `NoOpBroker` is used that silently discards all events.
- When `sse.enabled=true` and `sse.backend="redis"`, `redis.enabled=true` is required and startup fails fast if Redis is unreachable rather than silently falling back to single-instance memory delivery (ADR-012). During post-boot transient Redis publish failures, `RedisBroker` logs a warning and falls back to local delivery; remote instances do not receive that event during the outage (and a late-committed publish after a client timeout could deliver locally twice).
- The configured Redis instance must be trusted: any client allowed to `PUBLISH` on `sse.redis_channel` can emit `broadcast`, `topic`, or `user` envelopes.

## Architecture

- `internal/module/sse/` - HTTP handler (`SubscribeUser`, heartbeat loop with per-write deadlines, `Broadcast`) and module routing
- `internal/adapter/sse/broker.go` - In-memory `Broker` tracking per-connection channels (`clientID`), optional topics, and `userID` → connection index for private `SendToUser` across multiple tabs
- `internal/adapter/sse/redis_broker.go` - `RedisBroker` wrapping local `Broker` over Redis Pub/Sub (`sse:events:v1`) for multi-replica API event fan-out
- On subscribe, the handler creates a per-connection UUID, calls `SubscribeUser(connID, userID, topics...)`, sets anti-buffering headers (`X-Accel-Buffering: no`), clears FastHTTP's initial `WriteTimeout` deadline while idle (applying a 10s deadline per event/`: ping` flush), emits `: ping\n\n` heartbeats, and calls `Unsubscribe(connID)` on stream exit
- `BroadcastToTopic` delivers to clients subscribed to that topic as well as topic-less wildcard clients; `SendToUser` delivers only to connections authenticated as that `userID`

## Dependencies

| Port | Adapter | Purpose |
|------|---------|---------|
| `port.SSEBroker` | Memory / Redis Pub/Sub / NoOp | Event subscription, user targeting, and multi-replica broadcasting |
| `port.Authorizer` | Casbin / NoOp | Permission checks on broadcast/clients endpoints |
