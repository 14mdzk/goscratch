package sse

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/14mdzk/goscratch/internal/port"
)

// =============================================================================
// NoOpBroker Tests
// =============================================================================

func TestNoOpBroker_ImplementsInterface(t *testing.T) {
	var _ port.SSEBroker = (*NoOpBroker)(nil)
}

func TestNoOpBroker_Subscribe_ReturnsClosedChannel(t *testing.T) {
	b := NewNoOpBroker()
	ch := b.Subscribe("client1", "topic1")

	// A closed channel should return zero value immediately
	event, ok := <-ch
	assert.False(t, ok, "channel should be closed")
	assert.Equal(t, port.Event{}, event)
}

func TestNoOpBroker_Unsubscribe_NoOp(t *testing.T) {
	b := NewNoOpBroker()
	// Should not panic
	b.Unsubscribe("nonexistent")
}

func TestNoOpBroker_Broadcast_NoOp(t *testing.T) {
	b := NewNoOpBroker()
	// Should not panic
	b.Broadcast(port.Event{Data: []byte("test")})
}

func TestNoOpBroker_BroadcastToTopic_NoOp(t *testing.T) {
	b := NewNoOpBroker()
	// Should not panic
	b.BroadcastToTopic("topic", port.Event{Data: []byte("test")})
}

func TestNoOpBroker_SendTo_NoOp(t *testing.T) {
	b := NewNoOpBroker()
	// Should not panic
	b.SendTo("client1", port.Event{Data: []byte("test")})
}

func TestNoOpBroker_SubscribeUser_ReturnsClosedChannel(t *testing.T) {
	b := NewNoOpBroker()
	ch := b.SubscribeUser("client1", "user-1", "topic1")

	event, ok := <-ch
	assert.False(t, ok, "channel should be closed")
	assert.Equal(t, port.Event{}, event)
}

func TestNoOpBroker_SendToUser_NoOp(t *testing.T) {
	b := NewNoOpBroker()
	b.SendToUser("user-1", port.Event{Data: []byte("test")})
}

func TestNoOpBroker_ClientCount_ReturnsZero(t *testing.T) {
	b := NewNoOpBroker()
	assert.Equal(t, 0, b.ClientCount())
}

func TestNoOpBroker_Close_ReturnsNil(t *testing.T) {
	b := NewNoOpBroker()
	assert.NoError(t, b.Close())
}

// =============================================================================
// Broker Tests
// =============================================================================

func TestBroker_ImplementsInterface(t *testing.T) {
	var _ port.SSEBroker = (*Broker)(nil)
}

func TestBroker_NewBroker_DefaultBufferSize(t *testing.T) {
	b := NewBroker(0)
	assert.Equal(t, 100, b.bufferSize)
}

func TestBroker_NewBroker_NegativeBufferSize(t *testing.T) {
	b := NewBroker(-5)
	assert.Equal(t, 100, b.bufferSize)
}

func TestBroker_NewBroker_CustomBufferSize(t *testing.T) {
	b := NewBroker(50)
	assert.Equal(t, 50, b.bufferSize)
}

func TestBroker_Subscribe_ReceiveEvents(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	ch := b.Subscribe("client1")

	event := port.Event{Event: "test", Data: []byte("hello")}
	b.SendTo("client1", event)

	select {
	case received := <-ch:
		assert.Equal(t, event, received)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for event")
	}
}

func TestBroker_Unsubscribe_RemovesClient(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	b.Subscribe("client1")
	assert.Equal(t, 1, b.ClientCount())

	b.Unsubscribe("client1")
	assert.Equal(t, 0, b.ClientCount())
}

func TestBroker_Unsubscribe_ClosesChannel(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	ch := b.Subscribe("client1")
	b.Unsubscribe("client1")

	// Channel should be closed
	_, ok := <-ch
	assert.False(t, ok)
}

func TestBroker_Unsubscribe_NonexistentClient(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	// Should not panic
	b.Unsubscribe("nonexistent")
}

func TestBroker_Broadcast_SendsToAllClients(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	ch1 := b.Subscribe("client1")
	ch2 := b.Subscribe("client2")
	ch3 := b.Subscribe("client3")

	event := port.Event{Event: "broadcast", Data: []byte("hello all")}
	b.Broadcast(event)

	for i, ch := range []<-chan port.Event{ch1, ch2, ch3} {
		select {
		case received := <-ch:
			assert.Equal(t, event, received, "client %d should receive the event", i+1)
		case <-time.After(time.Second):
			t.Fatalf("client %d timed out waiting for broadcast", i+1)
		}
	}
}

func TestBroker_BroadcastToTopic_OnlySubscribedClients(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	chNews := b.Subscribe("news-client", "news")
	chSports := b.Subscribe("sports-client", "sports")
	chAll := b.Subscribe("all-client") // no specific topics, gets everything

	event := port.Event{Event: "update", Data: []byte("news update")}
	b.BroadcastToTopic("news", event)

	// news-client should receive
	select {
	case received := <-chNews:
		assert.Equal(t, event, received)
	case <-time.After(time.Second):
		t.Fatal("news client should receive topic event")
	}

	// all-client (no topics) should receive
	select {
	case received := <-chAll:
		assert.Equal(t, event, received)
	case <-time.After(time.Second):
		t.Fatal("all-topic client should receive topic event")
	}

	// sports-client should NOT receive
	select {
	case <-chSports:
		t.Fatal("sports client should not receive news event")
	case <-time.After(50 * time.Millisecond):
		// Expected: no event
	}
}

func TestBroker_SendTo_SpecificClient(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	ch1 := b.Subscribe("client1")
	ch2 := b.Subscribe("client2")

	event := port.Event{Event: "dm", Data: []byte("for client1 only")}
	b.SendTo("client1", event)

	select {
	case received := <-ch1:
		assert.Equal(t, event, received)
	case <-time.After(time.Second):
		t.Fatal("client1 should receive the event")
	}

	select {
	case <-ch2:
		t.Fatal("client2 should not receive the event")
	case <-time.After(50 * time.Millisecond):
		// Expected
	}
}

func TestBroker_SendTo_NonexistentClient(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	// Should not panic
	b.SendTo("ghost", port.Event{Data: []byte("hello?")})
}

func TestBroker_ClientCount(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	assert.Equal(t, 0, b.ClientCount())

	b.Subscribe("c1")
	assert.Equal(t, 1, b.ClientCount())

	b.Subscribe("c2")
	assert.Equal(t, 2, b.ClientCount())

	b.Subscribe("c3")
	assert.Equal(t, 3, b.ClientCount())

	b.Unsubscribe("c2")
	assert.Equal(t, 2, b.ClientCount())

	b.Unsubscribe("c1")
	b.Unsubscribe("c3")
	assert.Equal(t, 0, b.ClientCount())
}

func TestBroker_Close_ShutsDownGracefully(t *testing.T) {
	b := NewBroker(10)

	ch1 := b.Subscribe("c1")
	ch2 := b.Subscribe("c2")

	err := b.Close()
	require.NoError(t, err)

	// All client channels should be closed
	_, ok1 := <-ch1
	assert.False(t, ok1, "ch1 should be closed after Close()")

	_, ok2 := <-ch2
	assert.False(t, ok2, "ch2 should be closed after Close()")

	// Client count should be zero
	assert.Equal(t, 0, b.ClientCount())
}

func TestBroker_Broadcast_FullChannel_DoesNotBlock(t *testing.T) {
	b := NewBroker(1) // Very small buffer
	defer b.Close()

	b.Subscribe("slow-client")

	// Fill the buffer
	b.Broadcast(port.Event{Data: []byte("msg1")})

	// This should not block even though buffer is full
	done := make(chan struct{})
	go func() {
		b.Broadcast(port.Event{Data: []byte("msg2")})
		close(done)
	}()

	select {
	case <-done:
		// Good - broadcast did not block
	case <-time.After(time.Second):
		t.Fatal("Broadcast blocked on full channel")
	}
}

func TestBroker_ConcurrencySafety(t *testing.T) {
	b := NewBroker(100)
	defer b.Close()

	var wg sync.WaitGroup
	numGoroutines := 20

	// Concurrent subscribes
	wg.Add(numGoroutines)
	for i := range numGoroutines {
		go func(id int) {
			defer wg.Done()
			clientID := "client-" + string(rune('A'+id))
			b.Subscribe(clientID)
		}(i)
	}
	wg.Wait()

	assert.Equal(t, numGoroutines, b.ClientCount())

	// Concurrent broadcasts
	wg.Add(numGoroutines)
	for i := range numGoroutines {
		go func() {
			defer wg.Done()
			b.Broadcast(port.Event{Data: []byte("concurrent")})
		}()
		_ = i
	}
	wg.Wait()

	// Concurrent unsubscribes
	wg.Add(numGoroutines)
	for i := range numGoroutines {
		go func(id int) {
			defer wg.Done()
			clientID := "client-" + string(rune('A'+id))
			b.Unsubscribe(clientID)
		}(i)
	}
	wg.Wait()

	assert.Equal(t, 0, b.ClientCount())
}

func TestBroker_Subscribe_ReplacesExistingClient(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	ch1 := b.Subscribe("client1")
	ch2 := b.Subscribe("client1") // Same ID

	// Should still be 1 client
	assert.Equal(t, 1, b.ClientCount())

	// The new channel should work
	b.SendTo("client1", port.Event{Data: []byte("test")})

	select {
	case received := <-ch2:
		assert.Equal(t, []byte("test"), received.Data)
	case <-time.After(time.Second):
		t.Fatal("new channel should receive event")
	}

	// Old channel may or may not be closed depending on implementation
	// Just verify no panic
	_ = ch1
}

func TestBroker_BroadcastToTopic_MultipleTopics(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	ch := b.Subscribe("multi-topic", "news", "sports")

	// Should receive news events
	b.BroadcastToTopic("news", port.Event{Data: []byte("news")})
	select {
	case received := <-ch:
		assert.Equal(t, []byte("news"), received.Data)
	case <-time.After(time.Second):
		t.Fatal("should receive news event")
	}

	// Should also receive sports events
	b.BroadcastToTopic("sports", port.Event{Data: []byte("sports")})
	select {
	case received := <-ch:
		assert.Equal(t, []byte("sports"), received.Data)
	case <-time.After(time.Second):
		t.Fatal("should receive sports event")
	}
}

func TestBroker_ConcurrentBroadcastAndSubscribe(t *testing.T) {
	b := NewBroker(100)
	defer b.Close()

	var wg sync.WaitGroup

	// Concurrent subscribe + broadcast + unsubscribe
	for i := range 10 {
		wg.Add(3)

		go func(id int) {
			defer wg.Done()
			cid := "c" + string(rune('0'+id))
			b.Subscribe(cid)
		}(i)

		go func() {
			defer wg.Done()
			b.Broadcast(port.Event{Data: []byte("concurrent")})
		}()

		go func(id int) {
			defer wg.Done()
			cid := "old" + string(rune('0'+id))
			b.Unsubscribe(cid)
		}(i)
	}

	wg.Wait()
	// Should not panic - just verifying safety
}

// =============================================================================
// Per-connection ID isolation tests (PR-04, block-ship #11/#12)
// =============================================================================

// TestBroker_Subscribe_TwoConnsSameUser_BothChannelsOpen verifies that two
// independent connections (e.g. a user with two browser tabs) each get their
// own channel and both receive broadcasts. Pre-fix: keying by userID caused the
// second Subscribe to silently overwrite the first.
func TestBroker_Subscribe_TwoConnsSameUser_BothChannelsOpen(t *testing.T) {
	b := NewBroker(8)
	t.Cleanup(func() { _ = b.Close() })

	ch1 := b.Subscribe("conn-uuid-A")
	ch2 := b.Subscribe("conn-uuid-B")

	require.Equal(t, 2, b.ClientCount(), "both connections should be registered")

	b.Broadcast(port.Event{Data: []byte("hello")})

	select {
	case ev := <-ch1:
		assert.Equal(t, []byte("hello"), ev.Data)
	case <-time.After(100 * time.Millisecond):
		t.Fatal("conn A did not receive broadcast")
	}
	select {
	case ev := <-ch2:
		assert.Equal(t, []byte("hello"), ev.Data)
	case <-time.After(100 * time.Millisecond):
		t.Fatal("conn B did not receive broadcast")
	}

	// Unsubscribing conn A must leave conn B intact.
	b.Unsubscribe("conn-uuid-A")
	assert.Equal(t, 1, b.ClientCount())

	b.Broadcast(port.Event{Data: []byte("after-unsub")})
	select {
	case ev := <-ch2:
		assert.Equal(t, []byte("after-unsub"), ev.Data)
	case <-time.After(100 * time.Millisecond):
		t.Fatal("conn B should still receive broadcasts after conn A unsubscribed")
	}
}

// TestBroker_Subscribe_DuplicateConnID_ClosesPrior is the defensive path: with
// UUIDv4 collisions are statistically impossible, but if a caller passes a
// duplicate clientID the prior channel must be closed so its reader exits the
// `for event := range ch` loop instead of leaking forever.
func TestBroker_Subscribe_DuplicateConnID_ClosesPrior(t *testing.T) {
	b := NewBroker(4)
	t.Cleanup(func() { _ = b.Close() })

	first := b.Subscribe("dup-id")
	second := b.Subscribe("dup-id")

	// First channel must now be closed.
	select {
	case _, ok := <-first:
		assert.False(t, ok, "prior channel must be closed on collision")
	case <-time.After(100 * time.Millisecond):
		t.Fatal("prior channel was not closed after duplicate Subscribe")
	}

	// Second channel must still be live.
	b.Broadcast(port.Event{Data: []byte("on-second")})
	select {
	case ev := <-second:
		assert.Equal(t, []byte("on-second"), ev.Data)
	case <-time.After(100 * time.Millisecond):
		t.Fatal("second channel did not receive broadcast")
	}

	assert.Equal(t, 1, b.ClientCount(), "duplicate id must not double-count")
}

// =============================================================================
// Per-user targeting (SubscribeUser / SendToUser) tests
// =============================================================================

func TestBroker_SendToUser_MultiTabAndIsolation(t *testing.T) {
	b := NewBroker(10)
	defer b.Close()

	// Two tabs for user-A, one tab for user-B, and a topic-less wildcard client.
	chA1 := b.SubscribeUser("conn-a1", "user-A")
	chA2 := b.SubscribeUser("conn-a2", "user-A", "orders")
	chB := b.SubscribeUser("conn-b1", "user-B")
	chAnon := b.Subscribe("conn-anon") // no topics, no userID

	event := port.NewEvent("notification", []byte(`{"id":"n1"}`))
	b.SendToUser("user-A", event)

	for _, ch := range []<-chan port.Event{chA1, chA2} {
		select {
		case got := <-ch:
			assert.Equal(t, event, got)
		case <-time.After(time.Second):
			t.Fatal("user-A tab should receive SendToUser event")
		}
	}

	for _, name := range []struct {
		label string
		ch    <-chan port.Event
	}{
		{"user-B", chB},
		{"wildcard/anon", chAnon},
	} {
		select {
		case ev := <-name.ch:
			t.Fatalf("%s should not receive user-A private event, got %+v", name.label, ev)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func TestBroker_SendToUser_EmptyAndUnknownNoOp(t *testing.T) {
	b := NewBroker(4)
	defer b.Close()

	chUnbound := b.Subscribe("anon-conn")
	b.SendToUser("", port.NewEvent("leak", []byte("nope")))
	b.SendToUser("missing-user", port.NewEvent("dm", []byte("hello")))

	select {
	case ev := <-chUnbound:
		t.Fatalf("unbound connection must not receive empty-userID event, got %+v", ev)
	case <-time.After(40 * time.Millisecond):
	}
}

func TestBroker_SubscribeUser_UnsubscribeCleansUserIndex(t *testing.T) {
	b := NewBroker(4)
	defer b.Close()

	ch1 := b.SubscribeUser("conn-1", "user-1")
	ch2 := b.SubscribeUser("conn-2", "user-1")

	require.Len(t, b.users["user-1"], 2)

	b.Unsubscribe("conn-1")
	_, ok1 := <-ch1
	assert.False(t, ok1)
	require.Len(t, b.users["user-1"], 1)

	b.SendToUser("user-1", port.NewEvent("ping", []byte("still-here")))
	select {
	case got := <-ch2:
		assert.Equal(t, []byte("still-here"), got.Data)
	case <-time.After(time.Second):
		t.Fatal("second tab should still receive events")
	}

	b.Unsubscribe("conn-2")
	_, exists := b.users["user-1"]
	assert.False(t, exists, "user index entry must be deleted when last tab disconnects")
}

func TestBroker_SubscribeUser_DuplicateConnIDReassignsUser(t *testing.T) {
	b := NewBroker(4)
	defer b.Close()

	first := b.SubscribeUser("shared-conn", "user-old")
	second := b.SubscribeUser("shared-conn", "user-new")

	_, okOld := <-first
	assert.False(t, okOld, "prior channel must close")
	_, hasOld := b.users["user-old"]
	assert.False(t, hasOld, "old user mapping must be cleaned up on collision")
	require.Contains(t, b.users["user-new"], "shared-conn")

	b.SendToUser("user-old", port.NewEvent("old", []byte("1")))
	select {
	case ev := <-second:
		t.Fatalf("reassigned conn must not receive events for old user: %+v", ev)
	case <-time.After(40 * time.Millisecond):
	}

	b.SendToUser("user-new", port.NewEvent("new", []byte("2")))
	select {
	case ev := <-second:
		assert.Equal(t, []byte("2"), ev.Data)
	case <-time.After(time.Second):
		t.Fatal("reassigned conn should receive events for new user")
	}
}
