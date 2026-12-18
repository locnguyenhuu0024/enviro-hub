package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/edge"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/realtime"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/store"
)

func TestTask08Stream(t *testing.T) {
	limiter := edge.NewLimiter()
	hub := realtime.New(testToken, nil, edge.Proxy{}, limiter)
	defer hub.Close()
	server := httptest.NewServer(New(testToken, nil, nil, nil, nil, SystemOptions{Hub: hub, Limiter: limiter}))
	defer server.Close()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/stream"
	t.Run("auth timeout", func(t *testing.T) {
		conn, _, err := websocket.DefaultDialer.Dial(url, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(7 * time.Second))
		if _, _, err = conn.ReadMessage(); !websocket.IsCloseError(err, 4401) {
			t.Fatalf("expected 4401, got %v", err)
		}
	})
	t.Run("hello then broadcast", func(t *testing.T) {
		conn, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": {"Bearer " + testToken}})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		var hello, next realtime.Envelope
		if err = conn.ReadJSON(&hello); err != nil || hello.Type != "hello" {
			t.Fatalf("hello=%+v, err=%v", hello, err)
		}
		hub.Broadcast("measurement", map[string]int{"value": 1})
		if err = conn.ReadJSON(&next); err != nil || next.Type != "measurement" || next.Seq != hello.Seq+1 || next.Epoch != hello.Epoch {
			t.Fatalf("measurement=%+v, err=%v", next, err)
		}
		seen := time.Now().UTC()
		devices := []store.Device{{ID: "node-a", LastSeenAt: &seen, SampleIntervalSec: 60}}
		states := publishLiveness(hub, devices, nil, seen)
		publishLiveness(hub, devices, states, seen.Add(3*time.Minute))
		for _, state := range []string{"online", "stale"} {
			var e realtime.Envelope
			if err := conn.ReadJSON(&e); err != nil || e.Type != "liveness" || !strings.Contains(string(e.Data), `"state":"`+state+`"`) {
				t.Fatalf("expected liveness %s, got %s (%v)", state, e.Data, err)
			}
		}
	})
	t.Run("first message authentication", func(t *testing.T) {
		conn, _, err := websocket.DefaultDialer.Dial(url, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if err := conn.WriteJSON(map[string]string{"type": "auth", "token": testToken}); err != nil {
			t.Fatal(err)
		}
		var hello realtime.Envelope
		if err := conn.ReadJSON(&hello); err != nil || hello.Type != "hello" {
			t.Fatalf("first message authentication failed: got %q (%v)", hello.Type, err)
		}
	})
	t.Run("origin and shared limiter", func(t *testing.T) {
		conn, res, err := websocket.DefaultDialer.Dial(url, http.Header{"Origin": {"https://other.example"}})
		if conn != nil {
			_ = conn.Close()
		}
		if err == nil || res == nil || res.StatusCode != 403 {
			t.Fatal("cross-origin upgrade accepted")
		}
		_ = res.Body.Close()
		// The missing-auth attempt in the first subtest already counted once.
		for i := 0; i < 9; i++ {
			res, err := http.Get(server.URL + "/api/v1/devices")
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if res.StatusCode != 401 {
				t.Fatalf("failure %d returned %d", i, res.StatusCode)
			}
		}
		conn, _, err = websocket.DefaultDialer.Dial(url, http.Header{"Authorization": {"Bearer " + testToken}})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, _, err = conn.ReadMessage(); !websocket.IsCloseError(err, 4429) {
			t.Fatalf("expected shared lock close, got %v", err)
		}
	})
}
