//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	deliverypg "github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/messenger"
	messengerhttp "github.com/Faysal9991/mega-backend/internal/modules/messenger/httpapi"
	messengerpg "github.com/Faysal9991/mega-backend/internal/modules/messenger/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/realtime"
	realtimepg "github.com/Faysal9991/mega-backend/internal/modules/realtime/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/social"
	socialpg "github.com/Faysal9991/mega-backend/internal/modules/social/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type messengerObjects struct {
	mu            sync.Mutex
	data          map[string][]byte
	privateWrites int
}

func (m *messengerObjects) Presign(context.Context, string, string, int64, string, time.Duration) (string, http.Header, error) {
	return "https://storage.invalid/synthetic", http.Header{}, nil
}
func (m *messengerObjects) Head(_ context.Context, k string) (delivery.Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.data[k]
	if !ok {
		return delivery.Object{}, errors.New("missing synthetic object")
	}
	return delivery.Object{Size: int64(len(b)), ContentType: "image/png", ETag: "synthetic-etag"}, nil
}
func (m *messengerObjects) Read(_ context.Context, k, etag string, max int64) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.data[k]
	if !ok || etag != "synthetic-etag" || int64(len(b)) > max {
		return nil, errors.New("bounded object mismatch")
	}
	return append([]byte(nil), b...), nil
}
func (m *messengerObjects) Put(_ context.Context, k string, b []byte, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[k] = append([]byte(nil), b...)
	return nil
}
func (m *messengerObjects) PutPrivate(ctx context.Context, k string, b []byte, mime string) error {
	m.mu.Lock()
	m.privateWrites++
	m.mu.Unlock()
	return m.Put(ctx, k, b, mime)
}
func (m *messengerObjects) Delete(_ context.Context, k string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, k)
	return nil
}
func messengerFinancialReceipt(t *testing.T, ctx context.Context, op *pgx.Conn) string {
	t.Helper()
	h := sha256.New()
	for _, table := range []string{"wallet_accounts", "economy_policies", "economy_commands", "wallet_operations", "wallet_entries", "wallet_withdrawals", "wallet_withdrawal_events", "room_gifts", "package_purchases", "package_profit", "package_financial_policies", "withdrawal_methods", "withdrawal_method_versions", "withdrawal_receiver_snapshots"} {
		rows, e := op.Query(ctx, "SELECT to_jsonb(t)::text FROM app."+table+" t ORDER BY to_jsonb(t)::text LIMIT 10001")
		if e != nil {
			t.Fatal("financial read audit", e)
		}
		h.Write([]byte(table))
		n := 0
		for rows.Next() {
			var raw string
			if rows.Scan(&raw) != nil {
				t.Fatal("receipt scan")
			}
			h.Write([]byte(raw))
			h.Write([]byte{'\n'})
			n++
		}
		rows.Close()
		if rows.Err() != nil || n > 10000 {
			t.Fatal("bounded receipt")
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

type messengerSocketStore struct {
	realtime.Store
	t *testing.T
}

func (s messengerSocketStore) Open(ctx context.Context, c access.Credentials, id, instance string, users, installations int) error {
	e := s.Store.Open(ctx, c, id, instance, users, installations)
	if e != nil {
		var pg *pgconn.PgError
		state := ""
		if errors.As(e, &pg) {
			state = pg.Code
		}
		s.t.Logf("new Messenger socket open failed: code=%s deadline=%t SQLSTATE=%s", apperror.Public(e).Code(), errors.Is(e, context.DeadlineExceeded), state)
	}
	return e
}
func TestIntegrationMessenger(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("acknowledged isolated target required")
	}
	load := func(prefix, role string) config.DatabaseConfig {
		c, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv(prefix + k) }, config.Test)
		if e != nil || c.Name != "biho_live_test" || c.User != role || c.SSLMode != "require" && c.SSLMode != "verify-full" {
			t.Fatal("isolated configuration")
		}
		c.MaxConns = 4
		return c
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	cc, e := platform.ConnectionConfig(load("TEST_MIGRATION_", "biho_live_test_migrator"))
	if e != nil {
		t.Fatal(e)
	}
	op, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("isolated operator")
	}
	defer op.Close(context.Background())
	var db, role string
	if op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != "biho_live_test" || role != "biho_live_test_migrator" {
		t.Fatal("actual target guard")
	}
	before := messengerFinancialReceipt(t, ctx, op)
	var pendingJobs int
	if op.QueryRow(ctx, "SELECT count(*) FROM app.delivery_outbox WHERE topic='push' AND state IN('running','pending')").Scan(&pendingJobs) != nil || pendingJobs != 0 {
		t.Fatal("no unrelated active push jobs permitted")
	}
	app := load("TEST_", "biho_live_test_app")
	p1, e := platform.Open(ctx, app)
	if e != nil {
		t.Fatal(e)
	}
	defer p1.Close()
	p2, e := platform.Open(ctx, app)
	if e != nil {
		t.Fatal(e)
	}
	defer p2.Close()
	limits := messenger.DefaultLimits()
	limits.Unread = 3
	s1, e := messengerpg.New(p1, 30*time.Second, limits)
	if e != nil {
		t.Fatal(e)
	}
	s2, e := messengerpg.New(p2, 30*time.Second, limits)
	if e != nil {
		t.Fatal(e)
	}
	social1, e := socialpg.New(p1, 30*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	ws1, e := realtimepg.New(p1)
	if e != nil {
		t.Fatal(e)
	}
	ws2, e := realtimepg.New(p2)
	if e != nil {
		t.Fatal(e)
	}
	ws1.WithTyping(s1.TypingSnapshot)
	ws2.WithTyping(s2.TypingSnapshot)
	ids := []string{access.ID(), access.ID(), access.ID()}
	inst := []string{access.ID(), access.ID(), access.ID(), access.ID()}
	sessions := []string{access.ID(), access.ID(), access.ID(), access.ID()}
	creds := make([]access.Credentials, 4)
	for i := range creds {
		creds[i] = access.Credentials{Access: strings.Repeat("m", 11) + access.ID(), Installation: inst[i]}
	}
	pkg, version, visual, term, expiredTerm := access.ID(), access.ID(), access.ID(), access.ID(), access.ID()
	prefix := "messenger-fixture-" + access.ID()
	key := bytes.Repeat([]byte{7}, 32)
	manifest, e := os.CreateTemp("", "biho-messenger-fixture-*.json")
	if e != nil {
		t.Fatal(e)
	}
	manifestPath := manifest.Name()
	if e = json.NewEncoder(manifest).Encode(map[string]any{"accounts": ids, "installations": inst, "sessions": sessions, "package": pkg, "version": version, "visual": visual, "terms": []string{term, expiredTerm}, "prefix": prefix}); e != nil {
		t.Fatal(e)
	}
	if e = manifest.Close(); e != nil {
		t.Fatal(e)
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 45*time.Second)
		defer done()
		tx, e := op.Begin(clean)
		if e != nil {
			t.Error("cleanup begin; manifest retained")
			return
		}
		defer tx.Rollback(clean)
		hashes := []string{}
		for _, id := range ids {
			for _, scope := range []string{"social:", "profiles-access:", "messenger-send:"} {
				hashes = append(hashes, identity.Digest(scope+id))
			}
		}
		convs := "SELECT id FROM app.messenger_conversations WHERE low_id=ANY($1::text[]) OR high_id=ANY($1::text[])"
		sqls := []string{"DELETE FROM app.delivery_outbox WHERE topic='push' AND payload->>'installation_id'=ANY($2::text[]) OR topic='notification_fanout' AND payload->>'package_id'=$3 OR topic='media_gc' AND payload->>'asset_id' IN(SELECT id FROM app.delivery_assets WHERE owner_id=ANY($1::text[]))", "DELETE FROM app.ws_connections WHERE account_id=ANY($1::text[])", "DELETE FROM app.notifications WHERE account_id=ANY($1::text[])", "DELETE FROM app.push_devices WHERE account_id=ANY($1::text[])", "DELETE FROM app.notification_preferences WHERE account_id=ANY($1::text[])", "DELETE FROM app.delivery_commands WHERE actor_id=ANY($1::text[])", "DELETE FROM app.access_audit WHERE actor=ANY($1::text[])", "DELETE FROM app.messenger_commands WHERE actor_id=ANY($1::text[])"}
		for _, table := range []string{"messenger_typing", "messenger_reports", "messenger_events", "messenger_devices", "messenger_reactions", "messenger_hidden", "messenger_pending"} {
			sqls = append(sqls, "DELETE FROM app."+table+" WHERE conversation_id IN("+convs+")")
		}
		sqls = append(sqls, "DELETE FROM app.messenger_edits WHERE message_id IN(SELECT id FROM app.messenger_messages WHERE conversation_id IN("+convs+"))", "DELETE FROM app.messenger_messages WHERE conversation_id IN("+convs+")", "DELETE FROM app.messenger_members WHERE conversation_id IN("+convs+")", "DELETE FROM app.messenger_conversations WHERE id IN("+convs+")", "DELETE FROM app.package_visual_heads WHERE package_id=$3", "DELETE FROM app.package_visual_versions WHERE package_id=$3", "DELETE FROM app.package_revocations WHERE entitlement_id IN(SELECT id FROM app.package_entitlements WHERE package_id=$3)", "DELETE FROM app.package_entitlements WHERE package_id=$3", "UPDATE app.package_catalog SET current_version=NULL WHERE id=$3", "DELETE FROM app.package_versions WHERE package_id=$3", "DELETE FROM app.delivery_assets WHERE owner_id=ANY($1::text[])", "DELETE FROM app.package_catalog WHERE id=$3", "DELETE FROM app.access_overrides WHERE account_id=ANY($1::text[])", "DELETE FROM app.social_edges WHERE owner_id=ANY($1::text[]) OR peer_id=ANY($1::text[])", "DELETE FROM app.social_block_history WHERE actor_id=ANY($1::text[]) OR target_id=ANY($1::text[])", "DELETE FROM app.identity_sessions WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])", "DELETE FROM app.identity_installations WHERE id=ANY($2::text[])", "DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($4::text[])")
		batch := &pgx.Batch{}
		for _, sql := range sqls {
			batch.Queue("WITH fixture AS(SELECT $1::text[],$2::text[],$3::text,$4::text[]) "+sql, ids, inst, pkg, hashes)
		}
		if e = tx.SendBatch(clean, batch).Close(); e != nil {
			t.Error("exact cleanup failed; manifest retained", e)
			return
		}
		var residue int
		if e = tx.QueryRow(clean, "SELECT (SELECT count(*) FROM app.identity_accounts WHERE id=ANY($1::text[]))+(SELECT count(*) FROM app.messenger_conversations WHERE low_id=ANY($1::text[]) OR high_id=ANY($1::text[]))+(SELECT count(*) FROM app.notifications WHERE account_id=ANY($1::text[]))+(SELECT count(*) FROM app.delivery_outbox WHERE topic='push' AND payload->>'installation_id'=ANY($2::text[]))+(SELECT count(*) FROM app.delivery_assets WHERE owner_id=ANY($1::text[]))", ids, inst).Scan(&residue); e != nil || residue != 0 {
			t.Error("fixture residue; rollback/manifest retained", e)
			return
		}
		if e = tx.Commit(clean); e != nil {
			t.Error(e)
			return
		}
		if e = os.Remove(manifestPath); e != nil {
			t.Error(e)
		}
	}()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, e := op.Exec(ctx, sql, args...); e != nil {
			t.Fatal("synthetic fixture", e)
		}
	}
	check := func(err error, code apperror.Code) {
		t.Helper()
		if code == "" && err != nil || code != "" && (err == nil || apperror.Public(err).Code() != code) {
			var pg *pgconn.PgError
			state := ""
			if errors.As(err, &pg) {
				state = pg.Code
			}
			t.Fatalf("expected %s got %v SQLSTATE=%s deadline=%t", code, err, state, errors.Is(err, context.DeadlineExceeded))
		}
	}
	seed := &pgx.Batch{}
	for _, id := range ids {
		seed.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		seed.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic Messenger','')", id)
	}
	for i := range inst {
		account := i
		if account == 3 {
			account = 1
		}
		seed.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", inst[i])
		seed.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", sessions[i], ids[account], inst[i], identity.Digest(creds[i].Access))
	}
	check(op.SendBatch(ctx, seed).Close(), "")
	_, e = s1.Open(ctx, creds[0], ids[1])
	check(e, apperror.Forbidden)
	_, e = social1.Privacy(ctx, creds[1], &social.Privacy{FriendRequests: "everyone", Presence: "nobody"})
	check(e, "")
	req, e := social1.Mutate(ctx, creds[0], ids[1], "friend-send", social.Request{Action: "send"})
	check(e, "")
	_, e = social1.Mutate(ctx, creds[1], ids[0], "friend-accept", social.Request{Action: "accept", RequestID: req.RequestID})
	check(e, "")
	var wg sync.WaitGroup
	opened := make(chan messenger.Result, 2)
	errs := make(chan error, 2)
	for i, s := range []*messengerpg.Store{s1, s2} {
		wg.Add(1)
		go func(i int, s *messengerpg.Store) {
			defer wg.Done()
			v, e := s.Open(ctx, creds[i], ids[1-i])
			opened <- v
			errs <- e
		}(i, s)
	}
	wg.Wait()
	close(opened)
	close(errs)
	for e := range errs {
		check(e, "")
	}
	conversation := ""
	for v := range opened {
		if conversation != "" && conversation != v.ConversationID {
			t.Fatal("duplicate conversation")
		}
		conversation = v.ConversationID
	}
	if conversation == "" {
		t.Fatal("no conversation")
	}
	_, e = s2.List(ctx, creds[2], conversation+"/messages", "", 10)
	check(e, apperror.NotFound)
	exec("INSERT INTO app.notification_preferences(account_id,account_event) VALUES($1,true)", ids[1])
	for _, i := range []int{1, 3} {
		token := "synthetic-messenger-" + inst[i]
		cipher, e := delivery.Seal(key, token, inst[i])
		check(e, "")
		exec("INSERT INTO app.push_devices(installation_id,account_id,session_id,platform,token_hash,token_cipher) VALUES($1,$2,$3,'android',$4,$5)", inst[i], ids[1], sessions[i], identity.Digest(token), cipher)
	}
	run := func(s *messengerpg.Store, a int, k string, in messenger.Command, want apperror.Code) messenger.Result {
		t.Helper()
		v, e := s.Command(ctx, creds[a], conversation, k, in)
		check(e, want)
		return v
	}
	sent := make(chan messenger.Result, 2)
	errs = make(chan error, 2)
	for _, s := range []*messengerpg.Store{s1, s2} {
		wg.Add(1)
		go func(s *messengerpg.Store) {
			defer wg.Done()
			v, e := s.Command(ctx, creds[0], conversation, "send-once", messenger.Command{Action: "send", Text: "বাংলা English 😀"})
			sent <- v
			errs <- e
		}(s)
	}
	wg.Wait()
	close(sent)
	close(errs)
	for e := range errs {
		check(e, "")
	}
	var first messenger.Result
	for v := range sent {
		if first.MessageID != "" && first.MessageID != v.MessageID {
			t.Fatal("duplicate retry")
		}
		first = v
	}
	if first.Sequence != 1 || first.SentAt == nil {
		t.Fatal("sent receipt")
	}
	run(s1, 0, "send-once", messenger.Command{Action: "send", Text: "changed"}, apperror.Conflict)
	objects := &messengerObjects{data: map[string][]byte{}}
	dr, e := deliverypg.New(p1, nil, objects, config.DeliveryConfig{MediaEnabled: true, Prefix: prefix, PublicURL: "https://public.invalid", Timeout: time.Second, DatabaseTimeout: 30 * time.Second, TokenKey: config.Secret(base64.StdEncoding.EncodeToString(key))})
	check(e, "")
	push := &notificationPush{fail: true}
	dispatcher := &deliverypg.Dispatcher{Repo: dr, Push: push, Workers: 1}
	for i := 0; i < 2; i++ {
		worked, e := dispatcher.Step(ctx, []string{"push"})
		check(e, "")
		if !worked {
			t.Fatal("missing push")
		}
	}
	exec("UPDATE app.delivery_outbox SET available_at=clock_timestamp() WHERE topic='push' AND state='pending' AND payload->>'installation_id'=ANY($1::text[])", inst)
	worked, e := dispatcher.Step(ctx, []string{"push"})
	check(e, "")
	if !worked || push.calls != 3 || push.kind != "account_event" {
		t.Fatal("generic offline push/retry")
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg, e := config.Load(func(string) (string, bool) { return "", false })
	check(e, "")
	var reply messenger.Result
	if os.Getenv("MESSENGER_SKIP_REALTIME") != "1" {
		// Two TLS gateways, independent pools; no unrelated-user subscriptions exist.
		gateway := func(store *realtimepg.Store, instance string) (*realtime.Gateway, *httptest.Server) {
			t.Helper()
			g, e := realtime.New(messengerSocketStore{Store: store, t: t}, config.RealtimeConfig{Enabled: true, Origins: []string{"https://messenger.test"}, Connections: 8, Pending: 4, PendingPerIP: 4, PerUser: 4, PerInstallation: 2, Instance: instance}, logger)
			check(e, "")
			r, e := httpserver.NewRouter(cfg.HTTP, logger, httpserver.NewLifecycle(nil), g.Mount)
			check(e, "")
			srv := httptest.NewTLSServer(r)
			return g, srv
		}
		g1, server1 := gateway(ws1, "messenger-one")
		g2, server2 := gateway(ws2, "messenger-two")
		defer server1.Close()
		defer server2.Close()
		defer g1.Close()
		defer g2.Close()
		dial := func(server *httptest.Server, c access.Credentials, cursor string) *websocket.Conn {
			t.Helper()
			// The established protocol requires bounded reconnect backoff on a
			// transient close; it does not promise immediate replacement admission.
			var last error
			for attempt := 0; attempt < 3; attempt++ {
				if attempt > 0 {
					timer := time.NewTimer(time.Second)
					select {
					case <-timer.C:
					case <-ctx.Done():
						timer.Stop()
						t.Fatal("reconnect canceled")
					}
				}
				d := websocket.Dialer{TLSClientConfig: &tls.Config{RootCAs: server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs}, HandshakeTimeout: 5 * time.Second}
				conn, _, e := d.Dial("wss"+strings.TrimPrefix(server.URL, "https")+"/api/v1/realtime", http.Header{"Origin": []string{"https://messenger.test"}})
				if e != nil {
					last = e
					continue
				}
				e = conn.WriteJSON(map[string]any{"type": "auth", "access_token": c.Access, "installation_id": c.Installation, "resume_cursor": cursor, "client": "browser"})
				if e == nil {
					conn.SetReadDeadline(time.Now().Add(15 * time.Second))
					var f map[string]any
					e = conn.ReadJSON(&f)
					if e == nil && f["type"] == "authenticated" {
						return conn
					}
				}
				last = e
				conn.Close()
			}
			t.Fatal("TLS gateway authentication after bounded client retry", last)
			return nil
		}
		c1, c2 := dial(server1, creds[0], ""), dial(server2, creds[1], "")
		defer c1.Close()
		defer c2.Close()
		waitFrame := func(conn *websocket.Conn, predicate func(map[string]any) bool) map[string]any {
			t.Helper()
			conn.SetReadDeadline(time.Now().Add(15 * time.Second))
			for i := 0; i < 40; i++ {
				var f map[string]any
				if e = conn.ReadJSON(&f); e != nil {
					t.Fatal("bounded socket frame", e)
				}
				if predicate(f) {
					return f
				}
			}
			t.Fatal("expected authorized realtime frame")
			return nil
		}
		notification := func(event string) func(map[string]any) bool {
			return func(f map[string]any) bool {
				if f["type"] != "notification" {
					return false
				}
				v, ok := f["event"].(map[string]any)
				return ok && v["reference"] == event
			}
		}
		frame := waitFrame(c2, notification(first.EventID))
		event := frame["event"].(map[string]any)
		resume := event["notification_id"].(string)
		encoded, _ := json.Marshal(event)
		if bytes.Contains(encoded, []byte("বাংলা")) {
			t.Fatal("private body in socket notification")
		}
		reply = run(s2, 1, "reply", messenger.Command{Action: "send", Text: "reply 👋", ReplyID: first.MessageID}, "")
		if reply.Sequence != 2 {
			t.Fatal("message ordering")
		}
		waitFrame(c1, notification(reply.EventID))
		check(s1.Typing(ctx, creds[0], conversation, true), "")
		waitFrame(c2, func(f map[string]any) bool {
			if f["type"] != "messenger_typing" {
				return false
			}
			items, ok := f["items"].([]any)
			return ok && len(items) == 1
		})
		check(s1.Typing(ctx, creds[0], conversation, false), "")
		waitFrame(c2, func(f map[string]any) bool {
			items, ok := f["items"].([]any)
			return f["type"] == "messenger_typing" && ok && len(items) == 0
		})
		privatePresence, e := s1.Presence(ctx, creds[0], conversation)
		check(e, "")
		if privatePresence.Online || privatePresence.LastSeen != nil {
			t.Fatal("default presence leak")
		}
		_, e = social1.Privacy(ctx, creds[1], &social.Privacy{FriendRequests: "everyone", Presence: "friends"})
		check(e, "")
		visible, e := s1.Presence(ctx, creds[0], conversation)
		check(e, "")
		if !visible.Online || visible.LastSeen == nil {
			t.Fatal("consented current presence")
		}
		c1.Close()
		c2.Close()
		// Reconnect through the other instance; resume excludes the previously received event.
		reconnected := dial(server1, creds[1], resume)
		waitFrame(reconnected, func(f map[string]any) bool {
			if notification(first.EventID)(f) {
				t.Fatal("resume replayed an already received event")
			}
			return notification(reply.EventID)(f)
		})
		reconnected.Close()
		g1.Close()
	} else {
		t.Log("NOT TESTED in this targeted invocation: WSS; final acceptance must run without MESSENGER_SKIP_REALTIME")
		reply = run(s2, 1, "reply", messenger.Command{Action: "send", Text: "reply 👋", ReplyID: first.MessageID}, "")
	}
	run(s2, 1, "seen-device1", messenger.Command{Action: "seen", ThroughSeq: 1}, "")
	run(s1, 3, "seen-device2", messenger.Command{Action: "seen", ThroughSeq: 1}, "")
	run(s1, 0, "seen-reply", messenger.Command{Action: "seen", ThroughSeq: 2}, "")
	run(s2, 1, "delivered-old", messenger.Command{Action: "delivered", ThroughSeq: 1}, "")
	run(s1, 0, "bad-marker", messenger.Command{Action: "seen", ThroughSeq: 999}, apperror.ValidationFailed)
	history := func(a int) []messenger.Message {
		t.Helper()
		p, e := s1.List(ctx, creds[a], conversation+"/messages", "", 100)
		check(e, "")
		return p.Items.([]messenger.Message)
	}
	msgs := history(0)
	if len(msgs) != 2 || msgs[1].Seen == nil || msgs[1].Delivered == nil {
		t.Fatal("seen implies delivered")
	}
	seenTime := *msgs[1].Seen
	run(s1, 3, "seen-again", messenger.Command{Action: "seen", ThroughSeq: 1}, "")
	msgs = history(0)
	if !msgs[1].Seen.Equal(seenTime) {
		t.Fatal("receipt timestamp changed on retry")
	}
	var devices int
	if op.QueryRow(ctx, "SELECT count(*) FROM app.messenger_devices WHERE conversation_id=$1 AND account_id=$2 AND seen_seq=1", conversation, ids[1]).Scan(&devices) != nil || devices != 2 {
		t.Fatal("multi-device marker isolation")
	}
	run(s2, 1, "edit-foreign", messenger.Command{Action: "edit", MessageID: first.MessageID, Revision: 1, Text: "forged"}, apperror.Forbidden)
	run(s1, 0, "edit-own", messenger.Command{Action: "edit", MessageID: first.MessageID, Revision: 1, Text: "edited বাংলা"}, "")
	run(s1, 0, "stale-edit", messenger.Command{Action: "edit", MessageID: first.MessageID, Revision: 1, Text: "stale"}, apperror.Conflict)
	for i, emoji := range []string{"👍", "🔥", ""} {
		run(s2, 1, fmt.Sprintf("reaction-%d", i), messenger.Command{Action: "react", MessageID: first.MessageID, Emoji: emoji}, "")
	}
	run(s2, 1, "self-delete", messenger.Command{Action: "delete_self", MessageID: reply.MessageID}, "")
	if len(history(1)) != 1 || len(history(0)) != 2 {
		t.Fatal("delete-self visibility")
	}
	run(s1, 0, "delete-all", messenger.Command{Action: "delete_everyone", MessageID: first.MessageID, Revision: 2}, "")
	msgs = history(0)
	if !msgs[1].Deleted || msgs[1].Text != "" || msgs[1].Asset != "" || string(msgs[1].Reactions) != "[]" {
		t.Fatal("tombstone contract")
	}
	var retained int
	if op.QueryRow(ctx, "SELECT count(*) FROM app.messenger_edits WHERE message_id=$1 AND body<>''", first.MessageID).Scan(&retained) != nil || retained != 0 {
		t.Fatal("deleted content retained in edit bodies")
	}
	run(s1, 0, "invalid-reply", messenger.Command{Action: "send", Text: "denied", ReplyID: access.ID()}, apperror.NotFound)
	// Existing image validator, private object writes and authorized binary proxy.
	var buf bytes.Buffer
	check(png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 2, 2))), "")
	imageBytes := buf.Bytes()
	sum := sha256.Sum256(imageBytes)
	upload, e := dr.Upload(ctx, creds[0], "private-image", delivery.Upload{Purpose: "messenger_image", ContentType: "image/png", Size: int64(len(imageBytes)), SHA256: base64.StdEncoding.EncodeToString(sum[:])})
	check(e, "")
	check(objects.Put(ctx, prefix+"/private/messenger/pending/"+upload.Asset.ID, imageBytes, "image/png"), "")
	asset, e := dr.Complete(ctx, creds[0], upload.Asset.ID)
	check(e, "")
	if asset.URL != "" || asset.ThumbnailURL != "" || objects.privateWrites != 2 {
		t.Fatal("private asset published")
	}
	imageMessage := run(s1, 0, "image-send", messenger.Command{Action: "send", AssetID: asset.ID}, "")
	run(s2, 1, "foreign-asset", messenger.Command{Action: "send", AssetID: asset.ID}, apperror.Forbidden)
	run(s1, 0, "invalid-asset", messenger.Command{Action: "send", AssetID: access.ID()}, apperror.Forbidden)
	mh, e := messengerhttp.New(s1, dr, logger)
	check(e, "")
	router, e := httpserver.NewRouter(cfg.HTTP, logger, httpserver.NewLifecycle(nil), mh.Mount)
	check(e, "")
	httpCall := func(a int, path string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/v1/messenger/"+path, nil)
		r.Header.Set("Authorization", "Bearer "+creds[a].Access)
		r.Header.Set("X-Installation-ID", creds[a].Installation)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	path := "conversations/" + conversation + "/messages/" + imageMessage.MessageID + "/attachment?preview=true"
	response := httpCall(1, path)
	if response.Code != 200 || response.Header().Get("Cache-Control") != "private,no-store" || !bytes.HasPrefix(response.Body.Bytes(), []byte{137, 80, 78, 71}) {
		t.Fatal("private preview proxy", response.Code)
	}
	if httpCall(2, path).Code != 404 {
		t.Fatal("cross-user attachment access")
	}
	// Active visual benefit, expiry, revocation and explicit badge deny use existing projection.
	seed = &pgx.Batch{}
	seed.Queue("INSERT INTO app.package_catalog(id,code) VALUES($1,$2)", pkg, "messenger_"+pkg[:8])
	seed.Queue("INSERT INTO app.package_versions(id,package_id,name,description,price,duration_seconds,powers,listing_priority,active) VALUES($1,$2,'Synthetic Messenger','',1,3600,ARRAY['benefit.badge'],0,true)", version, pkg)
	seed.Queue("UPDATE app.package_catalog SET current_version=$2 WHERE id=$1", pkg, version)
	seed.Queue("INSERT INTO app.package_visual_versions(id,package_id,priority,bubble_color,actor_id,reason) VALUES($1,$2,1,'#AABBCC',$3,'Synthetic Messenger')", visual, pkg, ids[0])
	seed.Queue("INSERT INTO app.package_visual_heads(package_id,version_id) VALUES($1,$2)", pkg, visual)
	badge := access.ID()
	seed.Queue("INSERT INTO app.delivery_assets(id,owner_id,purpose,target_id,package_id,object_key,declared_type,declared_size,checksum,state,approved_key,public_url,width,height) VALUES($1,$2,'package_badge',$2,$3,$1,'image/png',1,'synthetic metadata','ready',$1,'https://media.invalid/badge.png',8,8)", badge, ids[0], pkg)
	seed.Queue("INSERT INTO app.package_visual_assets(version_id,category,asset_id) VALUES($1,'badge',$2)", visual, badge)
	seed.Queue("INSERT INTO app.package_entitlements(id,account_id,package_id,starts_at,expires_at,source) VALUES($1,$2,$3,clock_timestamp()-interval '2 hours',clock_timestamp()-interval '1 hour','direct')", expiredTerm, ids[0], pkg)
	check(op.SendBatch(ctx, seed).Close(), "")
	page, e := s1.List(ctx, creds[0], conversation+"/messages", "", 10)
	check(e, "")
	if len(page.Visuals[ids[0]]) != 0 {
		t.Fatal("expired package style leaked")
	}
	exec("INSERT INTO app.package_entitlements(id,account_id,package_id,starts_at,expires_at,source) VALUES($1,$2,$3,clock_timestamp()-interval '1 hour',clock_timestamp()+interval '1 hour','direct')", term, ids[0], pkg)
	page, e = s1.List(ctx, creds[0], conversation+"/messages", "", 10)
	check(e, "")
	if len(page.Visuals[ids[0]]) != 2 {
		t.Fatal("effective bubble/badge missing")
	}
	exec("INSERT INTO app.access_overrides(account_id,action,allowed,expires_at) VALUES($1,'benefit.badge',false,clock_timestamp()+interval '1 hour')", ids[0])
	page, e = s1.List(ctx, creds[0], conversation+"/messages", "", 10)
	check(e, "")
	if len(page.Visuals[ids[0]]) != 1 {
		t.Fatal("explicit badge deny ignored")
	}
	exec("INSERT INTO app.package_revocations(entitlement_id,actor_id) VALUES($1,$2)", term, ids[0])
	page, e = s2.List(ctx, creds[1], conversation+"/messages", "", 10)
	check(e, "")
	if len(page.Visuals[ids[0]]) != 0 {
		t.Fatal("revoked style leaked")
	}
	actualFixtures := []map[string]any{}
	for _, item := range []struct{ path, schema string }{{"conversations", "ConversationsResponse"}, {"conversations/" + conversation + "/messages", "MessagesResponse"}, {"conversations/" + conversation + "/events", "EventsResponse"}, {"conversations/" + conversation + "/presence", "PresenceResponse"}} {
		r := httpCall(0, item.path)
		if r.Code != 200 {
			t.Fatal("actual HTTP envelope", r.Code)
		}
		var body map[string]any
		check(json.Unmarshal(r.Body.Bytes(), &body), "")
		actualFixtures = append(actualFixtures, map[string]any{"schema": item.schema, "body": body})
	}
	if name := os.Getenv("MESSENGER_HTTP_FIXTURE_FILE"); name != "" {
		b, e := json.Marshal(actualFixtures)
		check(e, "")
		check(os.WriteFile(name, b, 0600), "")
	}
	// Bounded backlog: only three unseen messages; receipt clearing allows progress.
	run(s1, 0, "backlog-2", messenger.Command{Action: "send", Text: "two"}, "")
	run(s1, 0, "backlog-3", messenger.Command{Action: "send", Text: "three"}, "")
	run(s1, 0, "backlog-full", messenger.Command{Action: "send", Text: "excess"}, apperror.RateLimited)
	run(s2, 1, "read-backlog", messenger.Command{Action: "seen", ThroughSeq: 5}, "")
	page, e = s1.List(ctx, creds[0], conversation+"/messages", "", 2)
	check(e, "")
	if !page.More || page.Next == nil {
		t.Fatal("history cursor")
	}
	next, e := s2.List(ctx, creds[0], conversation+"/messages", *page.Next, 2)
	check(e, "")
	if len(next.Items.([]messenger.Message)) < 1 {
		t.Fatal("empty history continuation")
	}
	eventPage, e := s1.List(ctx, creds[0], conversation+"/events", "", 2)
	check(e, "")
	if !eventPage.More || eventPage.Next == nil {
		t.Fatal("durable event replay cursor")
	}
	// Blocking and friendship removal gate existing history, replay, sends and receipts.
	_, e = social1.Mutate(ctx, creds[0], ids[1], "block-messenger", social.Request{Action: "block"})
	check(e, "")
	run(s2, 1, "blocked-send", messenger.Command{Action: "send", Text: "denied"}, apperror.Forbidden)
	_, e = s1.List(ctx, creds[0], conversation+"/messages", "", 10)
	check(e, apperror.Forbidden)
	run(s2, 1, "blocked-receipt", messenger.Command{Action: "seen", ThroughSeq: 5}, apperror.Forbidden)
	run(s2, 1, "report-blocked", messenger.Command{Action: "report", MessageID: imageMessage.MessageID, Reason: "abuse"}, "")
	inbox, e := ws2.Poll(ctx, creds[1], "", "", 50)
	check(e, "")
	for _, n := range inbox.Events {
		if n.Type == "messenger_event" {
			t.Fatal("blocked inbox replay leaked")
		}
	}
	_, e = social1.Mutate(ctx, creds[0], ids[1], "unblock-messenger", social.Request{Action: "unblock"})
	check(e, "")
	run(s1, 0, "not-refriended", messenger.Command{Action: "send", Text: "denied"}, apperror.Forbidden)
	exec("UPDATE app.identity_accounts SET status='restricted' WHERE id=$1", ids[1])
	run(s1, 0, "report-restricted-peer", messenger.Command{Action: "report", Reason: "spam"}, "")
	_, e = s2.List(ctx, creds[1], "conversations", "", 10)
	check(e, apperror.Unauthenticated)
	exec("UPDATE app.identity_accounts SET status='active' WHERE id=$1", ids[1])
	exec("UPDATE app.identity_installations SET restricted=true WHERE id=$1", inst[0])
	_, e = s1.List(ctx, creds[0], "conversations", "", 10)
	if e == nil {
		t.Fatal("restricted device authorized")
	}
	exec("UPDATE app.identity_installations SET restricted=false WHERE id=$1", inst[0])
	after := messengerFinancialReceipt(t, ctx, op)
	if before != after {
		t.Fatal("financial records changed")
	}
	t.Logf("PASS unique conversation, two-pool retry/order, multi-device receipts, reply/reaction/edit/tombstone, private image, privacy/block/report, generic push retry (WSS evidence only when not explicitly skipped);14 financial tables unchanged SHA256=%s", after)
}
