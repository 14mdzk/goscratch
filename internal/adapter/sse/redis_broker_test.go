package sse

import (
	"bytes"
	"context"
	"net"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/14mdzk/goscratch/internal/port"
	"github.com/14mdzk/goscratch/pkg/logger"
)

func newSSETestLogger() *logger.Logger {
	return logger.New(logger.Config{
		Level:  "debug",
		Format: "json",
		Output: &bytes.Buffer{},
	})
}

func TestRedisBroker_ImplementsInterface(t *testing.T) {
	var _ port.SSEBroker = (*RedisBroker)(nil)
}

func TestNewRedisBroker_NilClient(t *testing.T) {
	b, err := NewRedisBroker(context.Background(), nil, 10, "", newSSETestLogger())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "non-nil redis client")
	assert.Nil(t, b)
}

func TestNewRedisBroker_DefaultChannelIsVersioned(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	b, err := NewRedisBroker(context.Background(), client, 10, "", newSSETestLogger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close() })

	assert.Equal(t, "sse:events:v1", b.channel)
}

func TestNewRedisBroker_UnreachableFailsFast(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())

	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	b, err := NewRedisBroker(ctx, client, 10, "", newSSETestLogger())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sse redis subscribe")
	assert.Nil(t, b)
}

func TestRedisBroker_CrossReplicaDeliveryAndIsolation(t *testing.T) {
	mr := miniredis.RunT(t)

	c1 := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	c2 := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() {
		_ = c1.Close()
		_ = c2.Close()
	})

	b1, err := NewRedisBroker(context.Background(), c1, 16, "sse:test:v1", newSSETestLogger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = b1.Close() })

	b2, err := NewRedisBroker(context.Background(), c2, 16, "sse:test:v1", newSSETestLogger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = b2.Close() })

	// user-A has one tab on replica 1 and another tab on replica 2.
	tab1 := b1.SubscribeUser("conn-1", "user-A", "orders")
	tab2 := b2.SubscribeUser("conn-2", "user-A")
	userB := b2.SubscribeUser("conn-b", "user-B")
	wildcard := b2.Subscribe("conn-wild") // no topics, no userID

	require.Equal(t, 1, b1.ClientCount())
	require.Equal(t, 3, b2.ClientCount())

	t.Run("SendToUser delivers across replicas without leaking or duplicating", func(t *testing.T) {
		ev := port.NewEventWithID("evt-1", "notification", []byte(`{"msg":"hi"}`))
		b1.SendToUser("user-A", ev)

		for _, ch := range []<-chan port.Event{tab1, tab2} {
			select {
			case got := <-ch:
				assert.Equal(t, ev, got)
			case <-time.After(time.Second):
				t.Fatal("timed out waiting for cross-replica SendToUser event")
			}
			// Verify no duplicate local + pubsub delivery.
			select {
			case extra := <-ch:
				t.Fatalf("unexpected duplicate event delivered: %+v", extra)
			case <-time.After(40 * time.Millisecond):
			}
		}

		for _, ch := range []<-chan port.Event{userB, wildcard} {
			select {
			case leaked := <-ch:
				t.Fatalf("private SendToUser leaked event: %+v", leaked)
			case <-time.After(40 * time.Millisecond):
			}
		}
	})

	t.Run("Broadcast reaches all subscribers across replicas", func(t *testing.T) {
		ev := port.NewEvent("announcement", []byte("maintenance"))
		b1.Broadcast(ev)

		for _, ch := range []<-chan port.Event{tab1, tab2, userB, wildcard} {
			select {
			case got := <-ch:
				assert.Equal(t, ev, got)
			case <-time.After(time.Second):
				t.Fatal("timed out waiting for cross-replica Broadcast")
			}
		}
	})

	t.Run("BroadcastToTopic filters across replicas", func(t *testing.T) {
		ev := port.NewEvent("order.paid", []byte("order-9"))
		b2.BroadcastToTopic("orders", ev)

		// tab1 subscribed to "orders"; tab2/userB/wildcard have no topics so get all.
		for _, ch := range []<-chan port.Event{tab1, tab2, userB, wildcard} {
			select {
			case got := <-ch:
				assert.Equal(t, ev, got)
			case <-time.After(time.Second):
				t.Fatal("timed out waiting for cross-replica BroadcastToTopic")
			}
		}

		// Subscribed to a different topic -> filtered out.
		other := b2.SubscribeUser("conn-other", "user-C", "billing")
		b1.BroadcastToTopic("orders", port.NewEvent("order.shipped", []byte("order-10")))
		// Drain the 4 recipients from this event.
		for _, ch := range []<-chan port.Event{tab1, tab2, userB, wildcard} {
			<-ch
		}
		select {
		case ev := <-other:
			t.Fatalf("billing subscriber should not get orders topic: %+v", ev)
		case <-time.After(40 * time.Millisecond):
		}
		b2.Unsubscribe("conn-other")
	})

	t.Run("SendTo targets specific client across replicas", func(t *testing.T) {
		ev := port.NewEvent("direct", []byte("only-tab2"))
		b1.SendTo("conn-2", ev)

		select {
		case got := <-tab2:
			assert.Equal(t, ev, got)
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for cross-replica SendTo")
		}

		select {
		case ev := <-tab1:
			t.Fatalf("tab1 should not receive SendTo(conn-2): %+v", ev)
		case <-time.After(40 * time.Millisecond):
		}
	})
}

func TestRedisBroker_PublishFailureFallsBackToLocal(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	b, err := NewRedisBroker(context.Background(), client, 8, "", newSSETestLogger())
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close() })

	ch := b.SubscribeUser("conn-1", "user-fallback")

	// Simulate transient Redis outage after startup.
	mr.Close()

	ev := port.NewEvent("local-fallback", []byte("delivered"))
	b.SendToUser("user-fallback", ev)

	select {
	case got := <-ch:
		assert.Equal(t, ev, got)
	case <-time.After(time.Second):
		t.Fatal("expected local fallback delivery when Redis publish fails")
	}
}

func TestRedisBroker_CloseIsIdempotentAndClosesChannels(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	b, err := NewRedisBroker(context.Background(), client, 8, "", newSSETestLogger())
	require.NoError(t, err)

	ch := b.SubscribeUser("conn-1", "user-1")

	require.NoError(t, b.Close())
	require.NoError(t, b.Close())

	_, ok := <-ch
	assert.False(t, ok, "subscriber channel must be closed on Close()")
	assert.Equal(t, 0, b.ClientCount())

	// Publishing after Close should be a silent no-op.
	b.Broadcast(port.NewEvent("after-close", []byte("ignored")))
}
