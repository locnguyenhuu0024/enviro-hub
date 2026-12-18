package realtime

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/locnguyenhuu0024/enviro-hub/backend/internal/edge"
)

const (
	Path         = "/api/v1/stream"
	maxClients   = 32
	queueSize    = 256
	authTimeout  = 5 * time.Second
	writeTimeout = 10 * time.Second
	heartbeat    = 25 * time.Second
	readTimeout  = 60 * time.Second
)

type Envelope struct {
	Version   int             `json:"v"`
	Type      string          `json:"type"`
	Epoch     string          `json:"epoch"`
	Seq       uint64          `json:"seq"`
	Timestamp time.Time       `json:"ts"`
	Data      json.RawMessage `json:"data"`
}

type subscriber struct {
	conn     *websocket.Conn
	queue    chan Envelope
	overflow chan struct{}
}

type Hub struct {
	token   edge.Token
	origins edge.Origins
	proxy   edge.Proxy
	limiter *edge.Limiter
	slots   chan struct{}
	done    chan struct{}

	mu      sync.Mutex
	epoch   string
	seq     uint64
	clients map[*subscriber]bool // value indicates a subscribed, authenticated client
}

func New(token string, origins edge.Origins, proxy edge.Proxy, limiter *edge.Limiter) *Hub {
	var epoch [16]byte
	if _, err := rand.Read(epoch[:]); err != nil {
		panic("could not generate realtime epoch")
	}
	return &Hub{
		token: edge.NewToken(token), origins: origins, proxy: proxy, limiter: limiter,
		slots: make(chan struct{}, maxClients), done: make(chan struct{}),
		epoch: hex.EncodeToString(epoch[:]), clients: make(map[*subscriber]bool),
	}
}

func (h *Hub) envelope(kind string, data json.RawMessage) Envelope {
	return Envelope{Version: 1, Type: kind, Epoch: h.epoch, Seq: h.seq, Timestamp: time.Now().UTC(), Data: data}
}

// Broadcast serializes sequence allocation and queue insertion. No socket
// operation is performed under the lock or by a publisher.
func (h *Hub) Broadcast(kind string, data any) {
	payload, err := json.Marshal(data)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seq++
	event := h.envelope(kind, payload)
	for client, subscribed := range h.clients {
		if !subscribed {
			continue
		}
		h.enqueueLocked(client, event)
	}
}

// enqueueLocked requires h.mu and an active subscription.
func (h *Hub) enqueueLocked(client *subscriber, event Envelope) {
	select {
	case client.queue <- event:
	default:
		h.clients[client] = false
		close(client.overflow)
	}
}

func (h *Hub) Close() {
	h.mu.Lock()
	select {
	case <-h.done:
		h.mu.Unlock()
		return
	default:
		close(h.done)
	}
	clients := make([]*websocket.Conn, 0, len(h.clients))
	for client := range h.clients {
		clients = append(clients, client.conn)
	}
	h.mu.Unlock()
	for _, conn := range clients {
		_ = conn.Close()
	}
}

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if values := r.Header.Values("Origin"); len(values) > 0 &&
		(len(values) != 1 || !h.origins.Allows(origin) && !h.proxy.SameOrigin(r, origin)) {
		http.Error(w, "Forbidden origin", http.StatusForbidden)
		return
	}
	ip := h.proxy.ClientIP(r)
	if !websocket.IsWebSocketUpgrade(r) {
		valid := h.token.MatchesBearer(r.Header.Get("Authorization"))
		if retry := h.limiter.Attempt(ip, valid, time.Now()); retry > 0 {
			edge.RateLimited(w, retry)
		} else if !valid {
			w.Header().Set("WWW-Authenticate", "Bearer")
			edge.Problem(w, http.StatusUnauthorized, "A valid bearer token is required")
		} else {
			http.Error(w, "WebSocket upgrade required", http.StatusBadRequest)
		}
		return
	}
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		w.Header().Set("Retry-After", "1")
		edge.Problem(w, http.StatusTooManyRequests, "Realtime capacity reached")
		return
	}
	// The origin was checked before the upgrade using the edge policy.
	upgrader := websocket.Upgrader{
		HandshakeTimeout: writeTimeout,
		CheckOrigin:      func(*http.Request) bool { return true },
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	client := &subscriber{conn: conn, queue: make(chan Envelope, queueSize), overflow: make(chan struct{})}
	h.mu.Lock()
	select {
	case <-h.done:
		h.mu.Unlock()
		return
	default:
		h.clients[client] = false
	}
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.clients, client); h.mu.Unlock() }()

	if h.limiter.Retry(ip, time.Now()) > 0 {
		sendClose(conn, 4429, "Authentication temporarily locked")
		return
	}
	conn.SetReadLimit(4096)
	header := r.Header.Get("Authorization")
	valid := h.token.MatchesBearer(header)
	if header == "" {
		_ = conn.SetReadDeadline(time.Now().Add(authTimeout))
		kind, payload, err := conn.ReadMessage()
		var auth struct {
			Type  string
			Token string
		}
		valid = err == nil && kind == websocket.TextMessage && json.Unmarshal(payload, &auth) == nil && auth.Type == "auth" && h.token.Matches(auth.Token)
	}
	if h.limiter.Attempt(ip, valid, time.Now()) > 0 {
		sendClose(conn, 4429, "Authentication temporarily locked")
		return
	}
	if !valid {
		sendClose(conn, 4401, "Authentication failed")
		return
	}
	_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(readTimeout)) })

	h.mu.Lock()
	hello := h.envelope("hello", json.RawMessage(`{"heartbeat_sec":25}`))
	h.clients[client] = true
	h.mu.Unlock()
	if client.write(hello) != nil {
		client.closeSlow()
		return
	}

	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			kind, payload, err := conn.ReadMessage()
			if err != nil || conn.SetReadDeadline(time.Now().Add(readTimeout)) != nil {
				return
			}
			if kind != websocket.TextMessage {
				continue
			}
			var message struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(payload, &message) != nil || message.Type != "ping" {
				continue
			}
			h.mu.Lock()
			if h.clients[client] {
				h.enqueueLocked(client, h.envelope("pong", json.RawMessage(`{}`)))
			}
			h.mu.Unlock()
		}
	}()
	defer func() { _ = conn.Close(); <-readerDone }()
	client.run(readerDone, h.done, hello)
}

func (c *subscriber) write(e Envelope) error {
	_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	return c.conn.WriteJSON(e)
}

func sendClose(conn *websocket.Conn, code int, reason string) {
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(time.Second))
}

func (c *subscriber) closeSlow() { sendClose(c.conn, 4008, "Resync required") }

func (c *subscriber) run(readerDone, shutdown <-chan struct{}, last Envelope) {
	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()
	for {
		// Prefer overflow to queued messages, even when the queue is continuously ready.
		select {
		case <-c.overflow:
			last.Type, last.Timestamp, last.Data = "resync_required", time.Now().UTC(), json.RawMessage(`{}`)
			_ = c.write(last)
			c.closeSlow()
			return
		default:
		}
		select {
		case <-c.overflow:
			continue
		case <-readerDone:
			return
		case <-shutdown:
			return
		case event := <-c.queue:
			if c.write(event) != nil {
				c.closeSlow()
				return
			}
			last = event
		case <-ticker.C:
			if c.conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeTimeout)) != nil {
				c.closeSlow()
				return
			}
		}
	}
}
