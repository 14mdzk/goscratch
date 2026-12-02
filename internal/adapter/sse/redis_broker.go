package sse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/14mdzk/goscratch/internal/port"
	"github.com/14mdzk/goscratch/pkg/logger"
)

// defaultRedisChannel carries an explicit `:v1` suffix so future envelope bumps
// can isolate rolling deploys on a shared Redis instance.
const defaultRedisChannel = "sse:events:v1"

const (
	defaultSubscribeTimeout = 5 * time.Second
	defaultPublishTimeout   = 2 * time.Second
)

const (
	envelopeKindBroadcast = "broadcast"
	envelopeKindTopic     = "topic"
	envelopeKindClient    = "client"
	envelopeKindUser      = "user"
)

type redisEnvelope struct {
	Kind   string     `json:"kind"`
	Target string     `json:"target,omitempty"`
	Event  port.Event `json:"event"`
}

// RedisBroker distributes SSE events across multiple API/worker instances via
// Redis Pub/Sub while preserving per-pod connection management in a local
// Broker.
type RedisBroker struct {
	local     *Broker
	client    *redis.Client
	channel   string
	pubsub    *redis.PubSub
	log       *logger.Logger
	loopCtx   context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	closeOnce sync.Once
	closeErr  error
}

// NewRedisBroker subscribes to channel on client and starts forwarding received
// envelopes to local SSE connections. When channel is empty, it defaults to
// "sse:events:v1". The subscription handshake runs synchronously under ctx (or
// a 5s fallback timeout) so unreachable Redis fails fast at boot.
func NewRedisBroker(ctx context.Context, client *redis.Client, bufferSize int, channel string, log *logger.Logger) (*RedisBroker, error) {
	if client == nil {
		return nil, fmt.Errorf("sse redis broker requires a non-nil redis client")
	}
	if channel == "" {
		channel = defaultRedisChannel
	}

	subCtx := ctx
	if subCtx == nil {
		subCtx = context.Background()
	}
	if _, hasDeadline := subCtx.Deadline(); !hasDeadline {
		var cancelSub context.CancelFunc
		subCtx, cancelSub = context.WithTimeout(subCtx, defaultSubscribeTimeout)
		defer cancelSub()
	}

	pubsub := client.Subscribe(subCtx, channel)
	if _, err := pubsub.Receive(subCtx); err != nil {
		_ = pubsub.Close()
		return nil, fmt.Errorf("sse redis subscribe %q: %w", channel, err)
	}

	loopCtx, cancel := context.WithCancel(context.Background())
	rb := &RedisBroker{
		local:   NewBroker(bufferSize),
		client:  client,
		channel: channel,
		pubsub:  pubsub,
		log:     log,
		loopCtx: loopCtx,
		cancel:  cancel,
		done:    make(chan struct{}),
	}

	go rb.listen()
	return rb, nil
}

// Subscribe registers a local client without a bound userID.
func (b *RedisBroker) Subscribe(clientID string, topics ...string) <-chan port.Event {
	return b.local.Subscribe(clientID, topics...)
}

// SubscribeUser registers a local client bound to userID.
func (b *RedisBroker) SubscribeUser(clientID, userID string, topics ...string) <-chan port.Event {
	return b.local.SubscribeUser(clientID, userID, topics...)
}

// Unsubscribe removes a local client subscription.
func (b *RedisBroker) Unsubscribe(clientID string) {
	b.local.Unsubscribe(clientID)
}

// ClientCount returns the number of SSE clients connected to this instance.
func (b *RedisBroker) ClientCount() int {
	return b.local.ClientCount()
}

// Broadcast publishes an event to all subscribers across all connected instances.
func (b *RedisBroker) Broadcast(event port.Event) {
	b.publish(redisEnvelope{
		Kind:  envelopeKindBroadcast,
		Event: event,
	})
}

// BroadcastToTopic publishes an event to topic subscribers across all instances.
func (b *RedisBroker) BroadcastToTopic(topic string, event port.Event) {
	b.publish(redisEnvelope{
		Kind:   envelopeKindTopic,
		Target: topic,
		Event:  event,
	})
}

// SendTo publishes an event for a specific connection clientID across instances.
func (b *RedisBroker) SendTo(clientID string, event port.Event) {
	if clientID == "" {
		return
	}
	b.publish(redisEnvelope{
		Kind:   envelopeKindClient,
		Target: clientID,
		Event:  event,
	})
}

// SendToUser publishes a private event to all active connections for userID
// across instances.
func (b *RedisBroker) SendToUser(userID string, event port.Event) {
	if userID == "" {
		return
	}
	b.publish(redisEnvelope{
		Kind:   envelopeKindUser,
		Target: userID,
		Event:  event,
	})
}

// Close stops the Redis listener, closes the Pub/Sub handle, and closes all local
// subscriber channels. It is safe to call multiple times; the caller owns
// closing the underlying *redis.Client.
func (b *RedisBroker) Close() error {
	b.closeOnce.Do(func() {
		b.cancel()
		pubsubErr := b.pubsub.Close()
		<-b.done
		localErr := b.local.Close()
		b.closeErr = errors.Join(pubsubErr, localErr)
	})
	return b.closeErr
}

func (b *RedisBroker) publish(env redisEnvelope) {
	if b.loopCtx.Err() != nil {
		return
	}

	payload, err := json.Marshal(env)
	if err != nil {
		if b.log != nil {
			b.log.Warn("sse redis: failed to marshal event envelope", "error", err)
		}
		return
	}

	pubCtx, cancel := context.WithTimeout(b.loopCtx, defaultPublishTimeout)
	defer cancel()

	if err := b.client.Publish(pubCtx, b.channel, payload).Err(); err != nil {
		if b.loopCtx.Err() != nil {
			return
		}
		if b.log != nil {
			b.log.Warn("sse redis: publish failed, falling back to local delivery", "error", err, "kind", env.Kind)
		}
		b.dispatchLocal(env)
	}
}

func (b *RedisBroker) listen() {
	defer close(b.done)
	ch := b.pubsub.Channel()
	for {
		select {
		case <-b.loopCtx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var env redisEnvelope
			if err := json.Unmarshal([]byte(msg.Payload), &env); err != nil {
				if b.log != nil {
					b.log.Warn("sse redis: ignoring malformed event envelope", "error", err)
				}
				continue
			}
			b.dispatchLocal(env)
		}
	}
}

func (b *RedisBroker) dispatchLocal(env redisEnvelope) {
	switch env.Kind {
	case envelopeKindBroadcast:
		b.local.Broadcast(env.Event)
	case envelopeKindTopic:
		b.local.BroadcastToTopic(env.Target, env.Event)
	case envelopeKindClient:
		b.local.SendTo(env.Target, env.Event)
	case envelopeKindUser:
		b.local.SendToUser(env.Target, env.Event)
	default:
		if b.log != nil {
			b.log.Warn("sse redis: ignoring unknown envelope kind", "kind", env.Kind)
		}
	}
}
