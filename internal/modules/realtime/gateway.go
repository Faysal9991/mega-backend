package realtime

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/access"

	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/response"
	"github.com/Faysal9991/mega-backend/internal/platform/validation"
	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
)

type Gateway struct {
	store   Store
	cfg     config.RealtimeConfig
	writer  *response.Writer
	decoder *validation.Decoder
	mu      sync.Mutex
	closing bool
	pending int
	ips     map[string]int
	sockets map[*websocket.Conn]struct{}
	slots   int
	wg      sync.WaitGroup
}

func New(store Store, cfg config.RealtimeConfig, logger *slog.Logger) (*Gateway, error) {
	if store == nil || cfg.Connections < 1 || cfg.Pending < 1 || cfg.PendingPerIP < 1 || cfg.PerUser < 1 || cfg.PerInstallation < 1 {
		return nil, errors.New("realtime: dependencies and bounded limits required")
	}
	w, e := response.New(logger)
	if e != nil {
		return nil, e
	}
	d, e := validation.NewNonNullSnakeCaseDecoder(1024)
	if e != nil {
		return nil, e
	}
	return &Gateway{store: store, cfg: cfg, writer: w, decoder: d, ips: map[string]int{}, sockets: map[*websocket.Conn]struct{}{}}, nil
}
func (g *Gateway) Mount(r chi.Router) {
	if !g.cfg.Enabled {
		return
	}
	r.Get("/realtime", g.serve)
	r.Get("/notifications/unread", g.http("unread"))
	r.Post("/notifications/{id}/ack", g.http("ack"))
	r.Get("/identity/me/presence", g.http("presence"))
}
func (g *Gateway) http(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var out any
		var e error
		if r.URL.RawQuery != "" || r.URL.ForceQuery {
			e = access.Failure(apperror.ValidationFailed)
		} else {
			c := credentials(r)
			switch kind {
			case "ack":
				var empty struct{}
				e = g.decoder.Decode(r, &empty)
				if e == nil {
					e = g.store.Ack(r.Context(), c, chi.URLParam(r, "id"))
				}
				out = map[string]bool{"acknowledged": e == nil}
			case "unread":
				var p Page
				p, e = g.store.Poll(r.Context(), c, "", "", 1)
				out = map[string]int64{"unread_count": p.Unread}
			case "presence":
				out, e = g.store.Presence(r.Context(), c)
			}
		}
		if e != nil {
			if g.writer.Error(w, r, e) != nil {
				panic(http.ErrAbortHandler)
			}
		} else if g.writer.Success(w, r, 200, "REALTIME_REQUEST_COMPLETED", out, response.Options{}) != nil {
			panic(http.ErrAbortHandler)
		}
	}
}
func (g *Gateway) reject(w http.ResponseWriter, r *http.Request, c apperror.Code) {
	w.Header().Set("Cache-Control", "no-store")
	if c == apperror.RateLimited {
		w.Header().Set("Retry-After", "5")
	}
	if g.writer.Error(w, r, access.Failure(c)) != nil {
		panic(http.ErrAbortHandler)
	}
}
func (g *Gateway) origin(r *http.Request) bool {
	v := r.Header.Values("Origin")
	if len(v) == 0 {
		return g.cfg.Native
	}
	if len(v) != 1 {
		return false
	}
	for _, o := range g.cfg.Origins {
		if v[0] == o {
			return true
		}
	}
	return false
}

type authFrame struct {
	Type         string `json:"type"`
	Token        string `json:"access_token"`
	Installation string `json:"installation_id"`
	Cursor       string `json:"resume_cursor"`
	Client       string `json:"client"`
}
type control struct {
	Type string  `json:"type"`
	ID   *string `json:"notification_id"`
}

func (g *Gateway) decode(data []byte, dst any) error {
	r := &http.Request{Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data))}
	return g.decoder.Decode(r, dst)
}
func (g *Gateway) serve(w http.ResponseWriter, r *http.Request) {
	// Only explicitly configured proxy peers may attest HTTPS. Forwarded client
	// IP is never trusted: pending IP limits conservatively count the proxy peer.
	if !g.secure(r) || !g.origin(r) {
		g.reject(w, r, apperror.Forbidden)
		return
	}
	if r.URL.Path != "/api/v1/realtime" || r.URL.RawPath != "" || r.ContentLength != 0 || len(r.TransferEncoding) != 0 || r.URL.RawQuery != "" || r.URL.ForceQuery || len(r.Header.Values("Authorization")) > 0 || len(r.Header.Values("Sec-WebSocket-Protocol")) > 0 {
		g.reject(w, r, apperror.ValidationFailed)
		return
	}

	keys, versions := r.Header.Values("Sec-WebSocket-Key"), r.Header.Values("Sec-WebSocket-Version")
	if !websocket.IsWebSocketUpgrade(r) || len(keys) != 1 || len(versions) != 1 || versions[0] != "13" {
		g.reject(w, r, apperror.InvalidRequest)
		return
	}
	key, keyErr := base64.StdEncoding.DecodeString(keys[0])
	if keyErr != nil || len(key) != 16 {
		g.reject(w, r, apperror.InvalidRequest)
		return
	}
	ip, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil {
		g.reject(w, r, apperror.InvalidRequest)
		return
	}
	g.mu.Lock()
	if g.closing || g.slots >= g.cfg.Connections || g.pending >= g.cfg.Pending || g.ips[ip] >= g.cfg.PendingPerIP {
		g.mu.Unlock()
		g.reject(w, r, apperror.RateLimited)
		return
	}
	g.slots++
	g.pending++
	g.ips[ip]++
	g.wg.Add(1)
	g.mu.Unlock()
	pending := true
	releasePending := func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if pending {
			pending = false
			g.pending--
			g.ips[ip]--
			if g.ips[ip] == 0 {
				delete(g.ips, ip)
			}
		}
	}
	defer func() { releasePending(); g.mu.Lock(); g.slots--; g.mu.Unlock(); g.wg.Done() }()
	up := websocket.Upgrader{HandshakeTimeout: 5 * time.Second, ReadBufferSize: 1024, WriteBufferSize: 4096, CheckOrigin: g.origin}
	conn, e := up.Upgrade(w, r, nil)
	if e != nil {
		return
	}
	defer conn.Close()
	g.mu.Lock()
	if g.closing {
		g.mu.Unlock()
		return
	}
	g.sockets[conn] = struct{}{}
	g.mu.Unlock()
	defer func() { g.mu.Lock(); delete(g.sockets, conn); g.mu.Unlock() }()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	deadline := time.Now().Add(5 * time.Second)
	authCtx, authCancel := context.WithDeadline(ctx, deadline)
	defer authCancel()
	timer := time.AfterFunc(time.Until(deadline), func() { _ = conn.Close() })
	defer timer.Stop()
	conn.SetReadLimit(1024)
	_ = conn.SetReadDeadline(deadline)
	// Even protocol ping/pong is rejected before authentication; no auto response.
	conn.SetPingHandler(func(string) error { return errors.New("authentication required") })
	conn.SetPongHandler(func(string) error { return errors.New("authentication required") })
	kind, data, e := conn.ReadMessage()
	if e != nil || kind != websocket.TextMessage {
		return
	}
	var auth authFrame
	if g.decode(data, &auth) != nil || auth.Type != "auth" || auth.Client != "browser" && auth.Client != "native" || auth.Client == "native" && !g.cfg.Native || r.Header.Get("Origin") == "" && auth.Client != "native" || auth.Cursor != "" && !access.ValidID(auth.Cursor) {
		return
	}
	c := access.Credentials{Access: auth.Token, Installation: auth.Installation}
	id := access.ID()
	// Always remove a possible committed lease, including authentication timeout races.
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), time.Second)
		defer done()
		_ = g.store.Close(cleanup, id)
	}()
	if e = g.store.Open(authCtx, c, id, g.cfg.Instance, g.cfg.PerUser, g.cfg.PerInstallation); e != nil || authCtx.Err() != nil {
		return
	}
	if !timer.Stop() {
		return
	}
	authCancel()
	releasePending()
	if !g.write(conn, map[string]any{"type": "authenticated", "version": 1, "connection_id": id}) {
		return
	}
	// One reader and one writer, bounded input queue. Read deadlines require a
	// timely pong or control frame; traffic cannot create an unbounded backlog.
	messages := make(chan control, 8)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer cancel()
		conn.SetReadLimit(512)
		_ = conn.SetReadDeadline(time.Now().Add(45 * time.Second))
		window := time.Now()
		count := 0
		limited := func() bool {
			if time.Since(window) >= time.Second {
				window = time.Now()
				count = 0
			}
			count++
			return count > 10
		}
		conn.SetPingHandler(func(string) error { return errors.New("use defined ping control") })
		conn.SetPongHandler(func(data string) error {
			if limited() || data != "" {
				return errors.New("invalid pong")
			}
			return conn.SetReadDeadline(time.Now().Add(45 * time.Second))
		})
		for {
			kind, data, e := conn.ReadMessage()
			if e != nil || kind != websocket.TextMessage || limited() {
				return
			}
			var m control
			if g.decode(data, &m) != nil || m.Type != "ack" && m.Type != "ping" && m.Type != "close" || m.Type == "ack" && (m.ID == nil || !access.ValidID(*m.ID)) || m.Type != "ack" && m.ID != nil {
				return
			}
			if conn.SetReadDeadline(time.Now().Add(45*time.Second)) != nil {
				return
			}
			select {
			case messages <- m:
			default:
				return
			}
		}
	}()
	defer func() { _ = conn.Close(); <-finished }()
	poll := time.NewTicker(2 * time.Second)
	defer poll.Stop()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	cursor := auth.Cursor
	send := func() bool {
		p, e := g.store.Poll(ctx, c, id, cursor, 8)
		if e != nil {
			code, reason := 1013, "RETRY_LATER"
			switch apperror.Public(e).Code() {
			case apperror.Conflict:
				code, reason = 4009, "CURSOR_EXPIRED"
			case apperror.Unauthenticated, apperror.Forbidden:
				code, reason = 4001, "AUTH_REQUIRED"
			}
			_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(time.Second))
			return false
		}
		for _, event := range p.Events {
			if !g.write(conn, map[string]any{"type": "notification", "version": 1, "event": event}) {
				return false
			}
			cursor = event.ID
		}
		if p.Typing != nil && !g.write(conn, map[string]any{"type": "messenger_typing", "version": 1, "items": p.Typing}) {
			return false
		}
		return g.write(conn, map[string]any{"type": "state", "version": 1, "unread_count": p.Unread, "has_more": p.More})
	}
	if !send() {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-messages:
			switch m.Type {
			case "close":
				return
			case "ack":
				if g.store.Ack(ctx, c, *m.ID) != nil || !g.write(conn, map[string]any{"type": "acknowledged", "version": 1, "notification_id": *m.ID}) {
					return
				}
			case "ping":
				if _, e := g.store.Presence(ctx, c); e != nil || !g.write(conn, map[string]any{"type": "pong", "version": 1}) {
					return
				}
			}
		case <-poll.C:
			if !send() {
				return
			}
		case <-ping.C:
			if conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
				return
			}
		}
	}
}
func (g *Gateway) write(c *websocket.Conn, v any) bool {
	if c.SetWriteDeadline(time.Now().Add(5*time.Second)) != nil {
		return false
	}
	return c.WriteJSON(v) == nil
}

// Close joins hijacked connections before the composition root closes PostgreSQL.
func (g *Gateway) Close() {
	g.mu.Lock()
	g.closing = true
	for c := range g.sockets {
		_ = c.Close()
	}
	g.mu.Unlock()
	g.wg.Wait()
}

func credentials(r *http.Request) access.Credentials {
	a, i := r.Header.Values("Authorization"), r.Header.Values("X-Installation-ID")
	if len(a) != 1 || len(i) != 1 || !strings.HasPrefix(a[0], "Bearer ") {
		return access.Credentials{}
	}
	token := strings.TrimPrefix(a[0], "Bearer ")
	if strings.ContainsAny(token, " \t\r\n") {
		return access.Credentials{}
	}
	return access.Credentials{Access: token, Installation: i[0]}
}

func (g *Gateway) secure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	host, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil {
		return false
	}
	ip, e := netip.ParseAddr(host)
	if e != nil {
		return false
	}
	proto := r.Header.Values("X-Forwarded-Proto")
	if len(proto) != 1 || proto[0] != "https" {
		return false
	}
	for _, prefix := range g.cfg.TrustedProxies {
		if prefix.Contains(ip.Unmap()) {
			return true
		}
	}
	return false
}
