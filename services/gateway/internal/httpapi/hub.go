package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"tickketz/pkg/events"
)

const (
	maxSockets      = 10_000
	maxSocketsPerIP = 50
)

var wsClients = promauto.NewGauge(prometheus.GaugeOpts{Name: "ws_clients", Help: "Browser yang tersambung lewat WebSocket."})

type client struct {
	send chan []byte
	kick context.CancelFunc
}

type Hub struct {
	originHost string

	mu    sync.RWMutex
	rooms map[string]map[*client]struct{} // kunci: event_id
	perIP map[string]int
	total int
}

func NewHub(originHost string) *Hub {
	return &Hub{originHost: originHost, rooms: map[string]map[*client]struct{}{}, perIP: map[string]int{}}
}

func (h *Hub) Listen(ctx context.Context, nc *nats.Conn) error {
	sub, err := nc.Subscribe(events.SeatChangedPrefix+"*", func(msg *nats.Msg) {
		body, err := json.Marshal(map[string]any{"type": "seat.changed", "data": json.RawMessage(msg.Data)})
		if err != nil {
			slog.Error("membaca perubahan kursi", "error", err)
			return
		}
		h.Broadcast(strings.TrimPrefix(msg.Subject, events.SeatChangedPrefix), body)
	})
	if err != nil {
		return fmt.Errorf("berlangganan perubahan kursi: %w", err)
	}
	<-ctx.Done()
	_ = sub.Unsubscribe()
	h.closeAll()
	return nil
}

func (h *Hub) Broadcast(eventID string, msg []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.rooms[eventID] {
		select {
		case c.send <- msg:
		default:
			c.kick() // antrean penuh: klien terlalu lambat, ia akan menyambung ulang dan memuat ulang peta
		}
	}
}

func (h *Hub) closeAll() {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, room := range h.rooms {
		for c := range room {
			c.kick()
		}
	}
}

func (a *API) serveSocket(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.URL.Query().Get("event_id"))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "INVALID_EVENT_ID", "event_id tidak valid")
		return
	}
	ip := a.clientIP(r)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	c := &client{send: make(chan []byte, 64), kick: cancel}
	if !a.Hub.join(id.String(), ip, c) {
		writeError(w, r, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak sambungan")
		return
	}
	defer a.Hub.leave(id.String(), ip, c)

	// Accept menolak Origin selain Host ini dan alamat publik yang dikonfigurasi.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: []string{a.Hub.originHost}})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(512) // browser tidak perlu mengirim apa pun
	ctx = conn.CloseRead(ctx)

	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = conn.Close(websocket.StatusTryAgainLater, "sambungkan ulang")
			return
		case msg := <-c.send:
			if err := withTimeout(ctx, func(ctx context.Context) error { return conn.Write(ctx, websocket.MessageText, msg) }); err != nil {
				return
			}
		case <-ping.C:
			if err := withTimeout(ctx, conn.Ping); err != nil {
				return
			}
		}
	}
}

func withTimeout(ctx context.Context, fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return fn(ctx)
}

func (h *Hub) join(eventID, ip string, c *client) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.total >= maxSockets || h.perIP[ip] >= maxSocketsPerIP {
		return false
	}
	if h.rooms[eventID] == nil {
		h.rooms[eventID] = map[*client]struct{}{}
	}
	h.rooms[eventID][c] = struct{}{}
	h.perIP[ip]++
	h.total++
	wsClients.Set(float64(h.total))
	return true
}

func (h *Hub) leave(eventID, ip string, c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.rooms[eventID], c)
	if len(h.rooms[eventID]) == 0 {
		delete(h.rooms, eventID)
	}
	if h.perIP[ip]--; h.perIP[ip] <= 0 {
		delete(h.perIP, ip)
	}
	h.total--
	wsClients.Set(float64(h.total))
}
