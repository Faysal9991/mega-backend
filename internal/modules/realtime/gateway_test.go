package realtime

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeStore struct {
	mu                    sync.Mutex
	revoked               bool
	opened, closed, acked int
	events                []Event
}

func (s *fakeStore) Open(_ context.Context, c access.Credentials, _, _ string, _, _ int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c.Access != strings.Repeat("x", 43) || c.Installation != strings.Repeat("a", 32) {
		return access.Failure(apperror.Unauthenticated)
	}
	s.opened++
	return nil
}
func (s *fakeStore) Close(context.Context, string) error {
	s.mu.Lock()
	s.closed++
	s.mu.Unlock()
	return nil
}
func (s *fakeStore) Poll(_ context.Context, _ access.Credentials, _, cursor string, _ int) (p Page, e error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.revoked {
		return p, access.Failure(apperror.Unauthenticated)
	}
	p.Events = []Event{}
	if cursor == "" {
		p.Events = append(p.Events, s.events...)
	}
	p.Unread = 1
	return
}
func (s *fakeStore) Ack(context.Context, access.Credentials, string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.revoked {
		return access.Failure(apperror.Unauthenticated)
	}
	s.acked++
	return nil
}
func (s *fakeStore) Presence(context.Context, access.Credentials) (Presence, error) {
	return Presence{true, 1}, nil
}
func testGateway(t *testing.T, native bool) (*Gateway, *fakeStore, *httptest.Server, *websocket.Dialer) {
	t.Helper()
	store := &fakeStore{}
	g, e := New(store, config.RealtimeConfig{Enabled: true, Native: native, Origins: []string{"https://client.test"}, Connections: 4, Pending: 2, PendingPerIP: 1, PerUser: 2, PerInstallation: 1}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := config.Load(func(string) (string, bool) { return "", false })
	if e != nil {
		t.Fatal(e)
	}
	cfg.HTTP.RequestTimeout = 50 * time.Millisecond
	cfg.HTTP.MaxConcurrentRequests = 1
	r, e := httpserver.NewRouter(cfg.HTTP, slog.New(slog.NewTextHandler(io.Discard, nil)), httpserver.NewLifecycle(nil), func(r chi.Router) { g.Mount(r) })
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewTLSServer(r)
	t.Cleanup(func() { g.Close(); server.Close() })
	return g, store, server, &websocket.Dialer{TLSClientConfig: server.Client().Transport.(*http.Transport).TLSClientConfig, HandshakeTimeout: time.Second}
}
func dial(t *testing.T, s *httptest.Server, d *websocket.Dialer, origin string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	h := http.Header{}
	if origin != "" {
		h.Set("Origin", origin)
	}
	return d.Dial("wss"+strings.TrimPrefix(s.URL, "https")+"/api/v1/realtime", h)
}
func auth(t *testing.T, c *websocket.Conn) {
	t.Helper()
	if e := c.WriteJSON(map[string]any{"type": "auth", "access_token": strings.Repeat("x", 43), "installation_id": strings.Repeat("a", 32), "client": "browser"}); e != nil {
		t.Fatal(e)
	}
}
func read(t *testing.T, c *websocket.Conn) map[string]any {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
	var m map[string]any
	if e := c.ReadJSON(&m); e != nil {
		t.Fatal("expected protocol frame", e)
	}
	return m
}
func TestGatewayReplayAckAndMutationRejection(t *testing.T) {
	_, store, s, d := testGateway(t, false)
	store.events = []Event{{ID: strings.Repeat("b", 32), Version: 1, Type: "account_event", Payload: json.RawMessage(`{}`)}}
	c, _, e := dial(t, s, d, "https://client.test")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	auth(t, c)
	if read(t, c)["type"] != "authenticated" || read(t, c)["type"] != "notification" || read(t, c)["type"] != "state" {
		t.Fatal("ordered initial replay")
	}
	_ = c.WriteJSON(map[string]string{"type": "ack", "notification_id": strings.Repeat("b", 32)})
	if read(t, c)["type"] != "acknowledged" {
		t.Fatal("ack")
	}
	_ = c.WriteMessage(websocket.TextMessage, []byte(`{"type":"wallet.transfer","amount":1}`))
	_ = c.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, e = c.ReadMessage(); e == nil || timedOut(e) {
		t.Fatal("arbitrary operation accepted")
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.acked != 1 {
		t.Fatal("unexpected acknowledgements")
	}
}
func TestGatewayRejectsUnsafeHandshake(t *testing.T) {
	_, _, s, d := testGateway(t, false)
	for _, origin := range []string{"", "null", "https://client.test.evil", "https://CLIENT.test", "https://client.test/"} {
		c, r, e := dial(t, s, d, origin)
		if c != nil {
			c.Close()
		}
		if e == nil || r == nil || r.StatusCode != 403 {
			t.Fatal("unsafe origin accepted")
		}
		r.Body.Close()
	}
	for _, suffix := range []string{"?access_token=synthetic"} {
		_, r, e := d.Dial("wss"+strings.TrimPrefix(s.URL, "https")+"/api/v1/realtime"+suffix, http.Header{"Origin": []string{"https://client.test"}})
		if e == nil || r == nil || r.StatusCode != 422 {
			t.Fatal("query accepted")
		}
		r.Body.Close()
	}
	d.Subprotocols = []string{"credential"}
	_, r, e := dial(t, s, d, "https://client.test")
	if e == nil || r == nil || r.StatusCode != 422 {
		t.Fatal("subprotocol accepted")
	}
	r.Body.Close()
}
func TestGatewayFirstFrameStrict(t *testing.T) {
	for _, raw := range []string{`{"type":"ack","notification_id":"x"}`, `{"type":"auth","type":"auth"}`, `{"type":"auth","access_token":null}`, `{"type":"auth","extra":"x"}`, strings.Repeat("x", 1025), `{"type":"auth","access_token":"bad","installation_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","client":"browser"}`} {
		t.Run(strconvTestName(raw), func(t *testing.T) {
			_, store, s, d := testGateway(t, false)
			c, _, e := dial(t, s, d, "https://client.test")
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			_ = c.WriteMessage(websocket.TextMessage, []byte(raw))
			_ = c.SetReadDeadline(time.Now().Add(time.Second))
			if _, _, e = c.ReadMessage(); e == nil || timedOut(e) {
				t.Fatal("private/auth response for invalid first frame")
			}
			store.mu.Lock()
			defer store.mu.Unlock()
			if store.opened != 0 {
				t.Fatal("invalid credentials opened lease")
			}
		})
	}
}
func strconvTestName(raw string) string {
	if len(raw) > 70 {
		return "oversized"
	}
	return raw
}
func TestGatewayPendingBoundAndFiveSecondTimeout(t *testing.T) {
	g, _, s, d := testGateway(t, false)
	c, _, e := dial(t, s, d, "https://client.test")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	_, r, e := dial(t, s, d, "https://client.test")
	if e == nil || r == nil || r.StatusCode != 429 {
		t.Fatal("pending IP bound")
	}
	r.Body.Close()
	started := time.Now()
	_ = c.SetReadDeadline(time.Now().Add(6 * time.Second))
	if _, _, e = c.ReadMessage(); e == nil || time.Since(started) > 5500*time.Millisecond {
		t.Fatal("authentication was not bounded to five seconds")
	}
	g.Close()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.pending != 0 || g.slots != 0 || len(g.ips) != 0 {
		t.Fatal("pending capacity leaked")
	}
}
func TestGatewayRevocationAndShutdown(t *testing.T) {
	g, store, s, d := testGateway(t, false)
	c, _, e := dial(t, s, d, "https://client.test")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	auth(t, c)
	read(t, c)
	read(t, c)
	store.mu.Lock()
	store.revoked = true
	store.mu.Unlock()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, _, e = c.ReadMessage(); e == nil || timedOut(e) {
		t.Fatal("revoked session remained open")
	}
	g.Close()
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.closed != 1 {
		t.Fatal("lease not cleaned")
	}
}
func TestGatewayNativeExplicitPolicy(t *testing.T) {
	_, _, s, d := testGateway(t, true)
	c, _, e := dial(t, s, d, "")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	_ = c.WriteJSON(authFrame{Type: "auth", Token: strings.Repeat("x", 43), Installation: strings.Repeat("a", 32), Client: "native"})
	if read(t, c)["type"] != "authenticated" {
		t.Fatal("explicit authenticated native policy")
	}
}

func TestGatewayProtocolContract(t *testing.T) {
	_, store, s, d := testGateway(t, false)
	b, e := os.ReadFile("../../../contracts/openapi/fixtures/realtime.json")
	if e != nil {
		t.Fatal(e)
	}
	var fixtures []struct {
		Schema string
		Body   json.RawMessage
	}
	if json.Unmarshal(b, &fixtures) != nil {
		t.Fatal("fixture")
	}
	var expected map[string]any
	for _, f := range fixtures {
		if f.Schema == "NotificationFrame" {
			if json.Unmarshal(f.Body, &expected) != nil {
				t.Fatal("fixture")
			}
			var frame struct{ Event Event }
			if json.Unmarshal(f.Body, &frame) != nil {
				t.Fatal("fixture")
			}
			store.events = []Event{frame.Event}
		}
	}
	c, _, e := dial(t, s, d, "https://client.test")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	auth(t, c)
	read(t, c)
	actual := read(t, c)
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("actual notification differs from shared contract fixture")
	}
	read(t, c)
	if read(t, c)["type"] != "state" {
		t.Fatal("ordinary HTTP request deadline terminated socket")
	}
}
func TestGatewayOwnHTTPBoundary(t *testing.T) {
	g, _, s, _ := testGateway(t, false)
	_ = g
	client := s.Client()
	for _, tc := range []struct {
		path, method, body string
		status             int
	}{{"/notifications/unread", "GET", "", 200}, {"/identity/me/presence", "GET", "", 200}, {"/notifications/" + strings.Repeat("a", 32) + "/ack", "POST", "{}", 200}, {"/notifications/" + strings.Repeat("a", 32) + "/ack", "POST", `{"actor_id":"spoof"}`, 400}, {"/identity/other/presence", "GET", "", 404}, {"/notifications/unread?account_id=spoof", "GET", "", 422}} {
		r, e := http.NewRequest(tc.method, s.URL+"/api/v1"+tc.path, strings.NewReader(tc.body))
		if e != nil {
			t.Fatal(e)
		}
		r.Header.Set("Authorization", "Bearer "+strings.Repeat("x", 43))
		r.Header.Set("X-Installation-ID", strings.Repeat("a", 32))
		if tc.method == "POST" {
			r.Header.Set("Content-Type", "application/json")
		}
		resp, e := client.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.status || resp.Header.Get("Cache-Control") != "no-store" && tc.status != 404 {
			t.Fatal("HTTP privacy/validation boundary", tc.path, resp.StatusCode)
		}
	}
}
func TestGatewayTLSProxyTrust(t *testing.T) {
	g, _, _, _ := testGateway(t, false)
	r := httptest.NewRequest("GET", "http://backend/api/v1/realtime", nil)
	r.RemoteAddr = "192.0.2.10:1234"
	r.Header.Set("X-Forwarded-Proto", "https")
	if g.secure(r) {
		t.Fatal("untrusted forwarded HTTPS accepted")
	}
	g.cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("192.0.2.10/32")}
	if !g.secure(r) {
		t.Fatal("explicit proxy policy")
	}
	r.Header.Add("X-Forwarded-Proto", "https")
	if g.secure(r) {
		t.Fatal("ambiguous forwarded TLS accepted")
	}
}
func TestGatewayGlobalAndActiveLimits(t *testing.T) {
	for _, mode := range []string{"global_pending", "active"} {
		t.Run(mode, func(t *testing.T) {
			g, _, s, d := testGateway(t, false)
			g.cfg.PendingPerIP = 4
			if mode == "global_pending" {
				g.cfg.Pending = 1
			} else {
				g.cfg.Connections = 1
			}
			c, _, e := dial(t, s, d, "https://client.test")
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			if mode == "active" {
				auth(t, c)
				read(t, c)
				read(t, c)
			}
			other, r, e := dial(t, s, d, "https://client.test")
			if other != nil {
				other.Close()
			}
			if e == nil || r == nil || r.StatusCode != 429 {
				t.Fatal("global connection/pending admission")
			}
			r.Body.Close()
		})
	}
}
func TestGatewayControlFloodCloses(t *testing.T) {
	_, _, s, d := testGateway(t, false)
	c, _, e := dial(t, s, d, "https://client.test")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	auth(t, c)
	read(t, c)
	read(t, c)
	for range 20 {
		if e = c.WriteJSON(map[string]string{"type": "ping"}); e != nil {
			break
		}
	}
	_ = c.SetReadDeadline(time.Now().Add(time.Second))
	for range 21 {
		if _, _, e = c.ReadMessage(); e != nil {
			if timedOut(e) {
				t.Fatal("control flood was not closed")
			}
			return
		}
	}
	t.Fatal("unbounded control flood")
}

func timedOut(e error) bool { var n net.Error; return errors.As(e, &n) && n.Timeout() }

// Deliberately oversized synthetic output fills the kernel send buffer to test
// transport backpressure. Actual inbox payloads are constrained to2KiB by SQL.
func TestGatewaySlowConsumerWriteDeadline(t *testing.T) {
	g, store, s, d := testGateway(t, false)
	store.events = []Event{{ID: strings.Repeat("b", 32), Version: 1, Type: "account_event", Payload: json.RawMessage(`{"test":"` + strings.Repeat("x", 8<<20) + `"}`)}}
	c, _, e := dial(t, s, d, "https://client.test")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	auth(t, c)
	read(t, c)
	started := time.Now()
	for time.Since(started) < 7*time.Second {
		store.mu.Lock()
		closed := store.closed
		store.mu.Unlock()
		if closed > 0 {
			if time.Since(started) < 4*time.Second {
				t.Fatal("pressure setup failed to block network write")
			}
			g.Close()
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("slow consumer exceeded write deadline")
}
func TestGatewayMalformedUpgradeUsesErrorEnvelope(t *testing.T) {
	_, _, s, _ := testGateway(t, false)
	for _, tc := range []struct {
		key, query string
		status     int
	}{{"invalid-base64", "", 400}, {"", "", 400}, {"invalid", "?access_token=synthetic", 422}} {
		r, e := http.NewRequest("GET", s.URL+"/api/v1/realtime"+tc.query, nil)
		if e != nil {
			t.Fatal(e)
		}
		r.Header.Set("Origin", "https://client.test")
		r.Header.Set("Connection", "Upgrade")
		r.Header.Set("Upgrade", "websocket")
		r.Header.Set("Sec-WebSocket-Version", "13")
		r.Header.Set("Sec-WebSocket-Key", tc.key)
		resp, e := s.Client().Do(r)
		if e != nil {
			t.Fatal(e)
		}
		var envelope map[string]any
		e = json.NewDecoder(resp.Body).Decode(&envelope)
		resp.Body.Close()
		if e != nil || resp.StatusCode != tc.status || envelope["success"] != false || envelope["request_id"] == nil {
			t.Fatal("malformed upgrade bypassed standard safe envelope")
		}
	}
}
