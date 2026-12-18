package realtime

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/edge"
)

func TestSlowSubscriberDoesNotBlockBroadcast(t *testing.T) {
	hub := New("test-token", nil, edge.Proxy{}, edge.NewLimiter())
	defer hub.Close()
	ready := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		client := &subscriber{conn: conn, queue: make(chan Envelope, queueSize), overflow: make(chan struct{})}
		hub.mu.Lock()
		hub.clients[client] = true
		initial := hub.envelope("hello", nil)
		hub.mu.Unlock()
		defer func() { hub.mu.Lock(); delete(hub.clients, client); hub.mu.Unlock() }()
		close(ready)
		<-release
		client.run(make(chan struct{}), hub.done, initial)
	}))
	defer server.Close()
	defer closeIfOpen(release)
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	<-ready
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		for i := 0; i <= queueSize; i++ {
			hub.Broadcast("measurement", map[string]int{"value": i})
		}
	}()
	select {
	case <-sent:
	case <-time.After(time.Second):
		t.Fatal("broadcast waited for the stalled subscriber")
	}
	close(release)
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var msg Envelope
	if err := conn.ReadJSON(&msg); err != nil || msg.Type != "resync_required" {
		t.Fatalf("expected resync_required, got %q (%v)", msg.Type, err)
	}
	if _, _, err := conn.ReadMessage(); !websocket.IsCloseError(err, 4008) {
		t.Fatalf("expected 4008, got %v", err)
	}
}

func closeIfOpen(ch chan struct{}) {
	select {
	case <-ch:
	default:
		close(ch)
	}
}
