package sse

import (
	"sync"

	"github.com/14mdzk/goscratch/internal/port"
)

// Broker implements port.SSEBroker for Server-Sent Events
type Broker struct {
	mu         sync.RWMutex
	clients    map[string]clientInfo
	users      map[string]map[string]struct{}
	bufferSize int
}

type clientInfo struct {
	channel chan port.Event
	topics  map[string]struct{}
	userID  string
}

// NewBroker creates a new SSE broker
func NewBroker(bufferSize int) *Broker {
	if bufferSize <= 0 {
		bufferSize = 100
	}
	return &Broker{
		clients:    make(map[string]clientInfo),
		users:      make(map[string]map[string]struct{}),
		bufferSize: bufferSize,
	}
}

// Subscribe registers a new client without a bound userID.
func (b *Broker) Subscribe(clientID string, topics ...string) <-chan port.Event {
	return b.SubscribeUser(clientID, "", topics...)
}

// SubscribeUser registers a new client identified by clientID and binds it to
// userID when non-empty. clientID must be a per-connection identifier (e.g.
// UUID) — block-ship #11/#12: keying by userID caused a second tab to silently
// overwrite the first subscription, leaking the first stream's goroutine. If a
// collision is detected (defense-in-depth — UUIDs should not collide), the prior
// channel is closed and its user index entry cleaned up before overwrite so the
// reader exits its range loop.
func (b *Broker) SubscribeUser(clientID, userID string, topics ...string) <-chan port.Event {
	b.mu.Lock()
	defer b.mu.Unlock()

	if prior, exists := b.clients[clientID]; exists {
		b.removeClientFromUserLocked(clientID, prior.userID)
		close(prior.channel)
	}

	ch := make(chan port.Event, b.bufferSize)
	topicSet := make(map[string]struct{})
	for _, t := range topics {
		topicSet[t] = struct{}{}
	}

	b.clients[clientID] = clientInfo{
		channel: ch,
		topics:  topicSet,
		userID:  userID,
	}
	if userID != "" {
		if b.users[userID] == nil {
			b.users[userID] = make(map[string]struct{})
		}
		b.users[userID][clientID] = struct{}{}
	}

	return ch
}

func (b *Broker) removeClientFromUserLocked(clientID, userID string) {
	if userID == "" {
		return
	}
	conns, ok := b.users[userID]
	if !ok {
		return
	}
	delete(conns, clientID)
	if len(conns) == 0 {
		delete(b.users, userID)
	}
}

func (b *Broker) Unsubscribe(clientID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if info, ok := b.clients[clientID]; ok {
		b.removeClientFromUserLocked(clientID, info.userID)
		close(info.channel)
		delete(b.clients, clientID)
	}
}

func (b *Broker) Broadcast(event port.Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, info := range b.clients {
		select {
		case info.channel <- event:
		default:
			// Channel full, skip this client
		}
	}
}

func (b *Broker) BroadcastToTopic(topic string, event port.Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	for _, info := range b.clients {
		// Check if client is subscribed to this topic
		if _, subscribed := info.topics[topic]; !subscribed {
			// Also broadcast to clients with no specific topics (they get everything)
			if len(info.topics) > 0 {
				continue
			}
		}

		select {
		case info.channel <- event:
		default:
			// Channel full, skip
		}
	}
}

func (b *Broker) SendTo(clientID string, event port.Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if info, ok := b.clients[clientID]; ok {
		select {
		case info.channel <- event:
		default:
			// Channel full
		}
	}
}

// SendToUser sends an event privately to all active connections bound to
// userID. Empty userID is a no-op so unauthenticated/unbound connections never
// receive user-targeted events.
func (b *Broker) SendToUser(userID string, event port.Event) {
	if userID == "" {
		return
	}

	b.mu.RLock()
	defer b.mu.RUnlock()

	conns, ok := b.users[userID]
	if !ok {
		return
	}
	for clientID := range conns {
		if info, exists := b.clients[clientID]; exists {
			select {
			case info.channel <- event:
			default:
				// Channel full
			}
		}
	}
}

func (b *Broker) ClientCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.clients)
}

func (b *Broker) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	for clientID, info := range b.clients {
		close(info.channel)
		delete(b.clients, clientID)
	}
	clear(b.users)

	return nil
}
