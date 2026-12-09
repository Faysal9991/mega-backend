//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	deliverypg "github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/intents"
	"github.com/Faysal9991/mega-backend/internal/modules/effects"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	livepg "github.com/Faysal9991/mega-backend/internal/modules/live/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIntegrationRocket(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("isolated acknowledgement required")
	}
	load := func(prefix, role string) config.DatabaseConfig {
		c, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv(prefix + k) }, config.Test)
		if e != nil || c.Name != "biho_live_test" || c.User != role || c.SSLMode != "require" && c.SSLMode != "verify-full" {
			t.Fatal("isolated configuration")
		}
		c.MaxConns = 4
		return c
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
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
		t.Fatal("actual guard")
	}
	before := messengerFinancialReceipt(t, ctx, op)
	if os.WriteFile("/private/tmp/biho-rocket-before.sha256", []byte(before), 0600) != nil {
		t.Fatal("financial receipt")
	}
	p1, e := acceptancePool(t, ctx, load("TEST_", "biho_live_test_app"))
	if e != nil {
		t.Fatal(e)
	}
	defer p1.Close()
	p2, e := acceptancePool(t, ctx, load("TEST_", "biho_live_test_app"))
	if e != nil {
		t.Fatal(e)
	}
	defer p2.Close()
	limits := live.Limits{DatabaseTimeout: 30 * time.Second, Capacity: 100, Seats: 12, TokenTTL: time.Minute, ProviderTimeout: time.Second, EventAge: 24 * time.Hour}
	l1, e := livepg.New(p1, limits)
	if e != nil {
		t.Fatal(e)
	}
	l2, e := livepg.New(p2, limits)
	if e != nil {
		t.Fatal(e)
	}
	s1, e := deliverypg.New(p1, l1, nil, config.DeliveryConfig{DatabaseTimeout: 30 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	s2, e := deliverypg.New(p2, l2, nil, config.DeliveryConfig{DatabaseTimeout: 30 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	check := func(e error, want apperror.Code) {
		t.Helper()
		if want == "" && e != nil || want != "" && (e == nil || apperror.Public(e).Code() != want) {
			t.Fatalf("want%s got%v", want, e)
		}
	}
	exec := func(sql string, args ...any) { t.Helper(); _, e := op.Exec(ctx, sql, args...); check(e, "") }
	ids, inst, sessions := []string{access.ID(), access.ID(), access.ID(), access.ID()}, []string{access.ID(), access.ID(), access.ID(), access.ID()}, []string{access.ID(), access.ID(), access.ID(), access.ID()}
	creds := make([]access.Credentials, 4)
	for i := range creds {
		creds[i] = access.Credentials{Access: strings.Repeat("e", 11) + access.ID(), Installation: inst[i]}
	}
	manifest, e := os.CreateTemp("", "biho-rocket-fixture-*.json")
	if e != nil {
		t.Fatal(e)
	}
	manifestPath := manifest.Name()
	check(json.NewEncoder(manifest).Encode(map[string]any{"accounts": ids, "installations": inst, "sessions": sessions}), "")
	check(manifest.Close(), "")
	defer rocketCleanup(t, op, ids, inst, manifestPath)
	batch := &pgx.Batch{}
	for i, id := range ids {
		batch.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		batch.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic Events','')", id)
		batch.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", inst[i])
		batch.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", sessions[i], id, inst[i], identity.Digest(creds[i].Access))
	}
	check(op.SendBatch(ctx, batch).Close(), "")
	objects := &rocketObjects{messengerObjects: messengerObjects{data: map[string][]byte{}}, types: map[string]string{}}
	cfg := config.DeliveryConfig{MediaEnabled: true, Prefix: "rocket-fixture-" + access.ID(), PublicURL: "https://public.invalid", Timeout: time.Second, DatabaseTimeout: 30 * time.Second, TokenKey: config.Secret(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{6}, 32)))}
	media, e := deliverypg.New(p1, l1, objects, cfg)
	check(e, "")
	exec("INSERT INTO app.access_overrides(account_id,action,allowed,expires_at) SELECT $1,p,true,clock_timestamp()+interval '1 hour' FROM unnest(ARRAY['effects.manage','effects.trigger','media.manage']) p", ids[0])
	exec("INSERT INTO app.access_overrides(account_id,action,allowed,expires_at) VALUES($1,'effects.trigger',true,clock_timestamp()+interval '1 hour')", ids[1])
	var pixels bytes.Buffer
	check(png.Encode(&pixels, image.NewRGBA(image.Rect(0, 0, 8, 8))), "")
	pngData := pixels.Bytes()
	f := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.Black, color.White})
	var animated bytes.Buffer
	check(gif.EncodeAll(&animated, &gif.GIF{Image: []*image.Paletted{f, f}, Delay: []int{5, 5}}), "")
	svgaData, e := os.ReadFile("../compat/flutter_svga/assets/white.svga")
	check(e, "")
	upload := func(key, mime string, data []byte) string {
		t.Helper()
		sum := sha256.Sum256(data)
		u, e := media.Upload(ctx, creds[0], key, delivery.Upload{Purpose: "room_effect", ContentType: mime, Size: int64(len(data)), SHA256: base64.StdEncoding.EncodeToString(sum[:])})
		check(e, "")
		var k string
		check(op.QueryRow(ctx, "SELECT object_key FROM app.delivery_assets WHERE id=$1", u.Asset.ID).Scan(&k), "")
		objects.mu.Lock()
		objects.data[k] = append([]byte(nil), data...)
		objects.types[k] = mime
		objects.mu.Unlock()
		a, e := media.Complete(ctx, creds[0], u.Asset.ID)
		check(e, "")
		if a.State != "ready" || a.URL == "" {
			t.Fatal("effect READY approval")
		}
		return a.ID
	}
	pngID := upload("effect-png", "image/png", pngData)
	gifID := upload("effect-gif", "image/gif", animated.Bytes())
	svgaID := upload("effect-svga", "application/x-svga", svgaData)
	room, session := access.ID(), access.ID()
	exec("INSERT INTO app.live_rooms(id,session_id,owner_id,kind,title,state,capacity,seats) VALUES($1,$2,$3,'audio','Synthetic Rocket','open',4,0)", room, session, ids[0])
	exec("INSERT INTO app.live_members(room_id,account_id,role,state) VALUES($1,$2,'host','active'),($1,$3,'audience','active'),($1,$4,'admin','active')", room, ids[0], ids[1], ids[2])
	now := time.Now().UTC()
	change := effects.Change{Name: "Rocket 🚀", Type: "rocket_launch", Asset: svgaID, Format: "svga", DurationMS: 30000, Priority: 10, Enabled: true, Triggers: []string{"admin_test", "host_entrance", "scheduled_event"}, ValidUntil: now.Add(time.Hour), Reason: "isolated configuration"}
	_, e = s1.PutEffect(ctx, creds[2], "", "room-admin-denied", change)
	check(e, apperror.Forbidden)
	decode := func(v any) map[string]any {
		t.Helper()
		b, e := json.Marshal(v)
		check(e, "")
		var doc map[string]any
		check(json.Unmarshal(b, &doc), "")
		return doc
	}
	v, e := s1.PutEffect(ctx, creds[0], "", "configure", change)
	check(e, "")
	doc := decode(v)
	id := doc["effect_id"].(string)
	version := doc["version_id"].(string)
	actualFixtures := []map[string]any{}
	record := func(schema string, v any) {
		t.Helper()
		actualFixtures = append(actualFixtures, map[string]any{"schema": schema, "body": v})
		b, e := json.Marshal(actualFixtures)
		check(e, "")
		check(os.WriteFile("/private/tmp/biho-rocket-actual.json", b, 0600), "")
	}
	record("Preview", doc)

	v, e = s2.PutEffect(ctx, creds[0], "", "configure", change)
	check(e, "")
	if decode(v)["effect_id"] != id {
		t.Fatal("configuration duplicate")
	}
	// Activation validates the authoritative processed format, READY lifecycle and expiry.
	invalid := change
	invalid.Previous = version
	invalid.Asset = pngID
	_, e = s1.PutEffect(ctx, creds[0], id, "wrong-format", invalid)
	check(e, apperror.ValidationFailed)
	invalid = change
	invalid.Previous = version
	invalid.Asset = gifID
	invalid.Format = "gif"
	exec("UPDATE app.delivery_assets SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1", gifID)
	_, e = s1.PutEffect(ctx, creds[0], id, "expired-asset", invalid)
	check(e, apperror.ValidationFailed)
	exec("UPDATE app.delivery_assets SET expires_at=clock_timestamp()+interval '1 hour' WHERE id=$1", gifID)
	request := effects.Request{Room: room, Session: session, Category: "admin_test", Reason: "isolated explicit test"}
	_, e = s1.TriggerEffect(ctx, creds[2], id, "room-admin-trigger-denied", request)
	check(e, apperror.Forbidden)
	bad := request
	bad.Session = access.ID()
	_, e = s1.TriggerEffect(ctx, creds[0], id, "wrong-session", bad)
	check(e, apperror.Conflict)
	bad = request
	bad.Category = "host_entrance"
	_, e = s1.TriggerEffect(ctx, creds[1], id, "not-host", bad)
	check(e, apperror.Forbidden)
	first, e := s1.TriggerEffect(ctx, creds[0], id, "first", request)
	check(e, "")
	firstID := decode(first)["event_id"].(string)
	record("Event", first)
	again, e := s2.TriggerEffect(ctx, creds[0], id, "first", request)
	check(e, "")
	if decode(again)["event_id"] != firstID {
		t.Fatal("duplicate effect")
	}
	exec("UPDATE app.live_members SET state='kicked' WHERE room_id=$1 AND account_id=$2", room, ids[0])
	_, e = s2.TriggerEffect(ctx, creds[0], id, "first", request)
	check(e, apperror.Forbidden)
	exec("UPDATE app.live_members SET state='active' WHERE room_id=$1 AND account_id=$2", room, ids[0])
	change.Previous = version
	change.Enabled = false
	v, e = s1.PutEffect(ctx, creds[0], id, "disable", change)
	check(e, "")
	version = decode(v)["version_id"].(string)
	_, e = s2.TriggerEffect(ctx, creds[0], id, "disabled", request)
	check(e, apperror.Conflict)
	sink := &rocketSink{}
	d1, d2 := &deliverypg.Dispatcher{Repo: s1, Rooms: sink}, &deliverypg.Dispatcher{Repo: s2, Rooms: sink}
	worked, e := d1.Step(ctx, []string{"room_effect"})
	check(e, "")
	if !worked {
		t.Fatal("disabled event job not reconciled")
	}
	if sink.count() != 0 {
		t.Fatal("disabled animation sent")
	}
	change.Previous = version
	change.Enabled = true
	v, e = s2.PutEffect(ctx, creds[0], id, "enable", change)
	check(e, "")
	version = decode(v)["version_id"].(string)
	// Two instances reserve exactly two active effects; stable events replay once.
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i, store := range []*deliverypg.Repository{s1, s2} {
		wg.Go(func() { _, e := store.TriggerEffect(ctx, creds[i], id, "concurrent", request); errs <- e })
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		check(e, "")
	}
	_, e = s1.TriggerEffect(ctx, creds[1], id, "over-capacity", request)
	check(e, apperror.RateLimited)
	sink.mu.Lock()
	sink.fail = true
	sink.mu.Unlock()
	_, e = d1.Step(ctx, []string{"room_effect"})
	check(e, "")
	exec("UPDATE app.delivery_outbox SET available_at=clock_timestamp() WHERE topic='room_effect' AND aggregate_id IN(SELECT id FROM app.room_effect_events WHERE room_id=$1) AND state='pending'", room)
	for i := 0; i < 3; i++ {
		_, e = d2.Step(ctx, []string{"room_effect"})
		check(e, "")
	}
	sink.mu.Lock()
	if len(sink.sequences) != 2 || sink.sequences[0] >= sink.sequences[1] {
		t.Error("delivery retry/order", sink.sequences)
	}
	sink.mu.Unlock()
	if t.Failed() {
		return
	}
	// Replay has its own fresh session: ordered provider retries above may validly
	// consume the30s TTL. Keep expiry unchanged and verify an exact new event ID,
	// including isolation from effects in the original session.
	replayRoom, replaySession := access.ID(), access.ID()
	exec("INSERT INTO app.live_rooms(id,session_id,owner_id,kind,title,state,capacity,seats) VALUES($1,$2,$3,'audio','Synthetic replay','open',4,0)", replayRoom, replaySession, ids[2])
	exec("INSERT INTO app.live_members(room_id,account_id,role,state) VALUES($1,$2,'host','active'),($1,$3,'audience','active'),($1,$4,'audience','active')", replayRoom, ids[2], ids[0], ids[1])
	replayRequest := request
	replayRequest.Room = replayRoom
	replayRequest.Session = replaySession
	fresh, e := s1.TriggerEffect(ctx, creds[0], id, "fresh-replay", replayRequest)
	check(e, "")
	freshID := decode(fresh)["event_id"].(string)
	list, e := s2.ActiveEffects(ctx, creds[1], replayRoom, replaySession, 0)
	check(e, "")
	if len(list) != 1 {
		t.Fatal("bounded fresh-session replay", len(list))
	}
	var replayed effects.Event
	check(json.Unmarshal(list[0], &replayed), "")
	if replayed.ID != freshID || replayed.Session != replaySession || replayed.Room != replayRoom {
		t.Fatal("replay crossed sessions or changed event identity")
	}
	_, e = s1.ActiveEffects(ctx, creds[3], room, session, 0)
	check(e, apperror.NotFound)
	exec("UPDATE app.live_rooms SET locked=true WHERE id=$1", room)
	_, e = s1.ActiveEffects(ctx, creds[0], room, session, 0)
	check(e, apperror.Forbidden)
	exec("UPDATE app.live_rooms SET locked=false WHERE id=$1", room)
	exec("INSERT INTO app.live_global_bans(account_id,active) VALUES($1,true)", ids[1])
	_, e = s2.ActiveEffects(ctx, creds[1], room, session, 0)
	check(e, apperror.Forbidden)
	exec("DELETE FROM app.live_global_bans WHERE account_id=$1", ids[1])
	// No invented payment: a gift intent without a committed matching Wallet operation is skipped.
	tx, e := p1.Begin(ctx)
	check(e, "")
	fakeOp := access.ID()
	check(intents.Enqueue(ctx, tx, access.ID(), "gift_effect", fakeOp, map[string]string{"operation_id": fakeOp, "effect_version_id": version}, now), "")
	check(tx.Commit(ctx), "")
	_, e = d2.Step(ctx, []string{"gift_effect"})
	check(e, "")
	var giftEffects int
	check(op.QueryRow(ctx, "SELECT count(*) FROM app.room_effect_events WHERE source_kind='gift' AND actor_id=ANY($1::text[])", ids).Scan(&giftEffects), "")
	if giftEffects != 0 {
		t.Fatal("unsettled gift produced effect")
	}
	// Event references are metadata only; no change to booking or financial state.
	scheduled := access.ID()
	exec("INSERT INTO app.scheduled_events(id,owner_id,category,title,description,starts_at,ends_at,room_type,visibility,capacity,state,room_id) VALUES($1,$2,'birthday','Synthetic birthday','',clock_timestamp()-interval '1 minute',clock_timestamp()+interval '1 hour','audio','public',4,'live',$3)", scheduled, ids[0], room)
	_, e = s1.LinkEffect(ctx, creds[0], id, scheduled, "event-reference", "isolated reference")
	check(e, "")
	var money bool
	check(op.QueryRow(ctx, "SELECT app.call_money_enabled()").Scan(&money), "")
	if money {
		t.Fatal("money gate changed")
	}
	after := messengerFinancialReceipt(t, ctx, op)
	if before != after {
		t.Fatal("financial fingerprints changed")
	}
	t.Log("PASS Rocket READY PNG/GIF/SVGA/configuration/CAS/member/lock/ban/session/two-instance limits/replay/ordered retry/invalid gift isolation;14 financial fingerprints unchanged SHA256=" + after)
}

type rocketObjects struct {
	messengerObjects
	types map[string]string
}

func (o *rocketObjects) Head(ctx context.Context, k string) (delivery.Object, error) {
	v, e := o.messengerObjects.Head(ctx, k)
	if e != nil {
		return v, e
	}
	o.mu.Lock()
	v.ContentType = o.types[k]
	o.mu.Unlock()
	return v, nil
}

type rocketSink struct {
	mu        sync.Mutex
	fail      bool
	sequences []int64
}

func (s *rocketSink) SendGift(context.Context, string, []byte) error { return nil }
func (s *rocketSink) SendEffect(_ context.Context, session string, p []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		s.fail = false
		return errors.New("synthetic provider unavailable")
	}
	var e effects.Event
	if len(p) > 2048 || json.Unmarshal(p, &e) != nil || e.Session != session || e.Asset.URL == "" {
		return errors.New("unsafe effect packet")
	}
	s.sequences = append(s.sequences, e.Sequence)
	return nil
}
func (s *rocketSink) count() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.sequences) }
func rocketCleanup(t *testing.T, op *pgx.Conn, ids, inst []string, manifest string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tx, e := op.Begin(ctx)
	if e != nil {
		t.Error(e)
		return
	}
	defer tx.Rollback(ctx)
	var catalogIDs []string
	if e = tx.QueryRow(ctx, "SELECT coalesce(array_agg(DISTINCT effect_id),'{}'::text[]) FROM app.effect_versions WHERE actor_id=ANY($1::text[])", ids).Scan(&catalogIDs); e != nil {
		t.Error(e)
		return
	}
	catalog := "SELECT effect_id FROM app.effect_versions WHERE actor_id=ANY($1::text[])"
	batch := &pgx.Batch{}
	for _, sql := range []string{"DELETE FROM app.delivery_outbox WHERE topic='room_effect' AND aggregate_id IN(SELECT id FROM app.room_effect_events WHERE actor_id=ANY($1::text[])) OR topic='gift_effect' AND payload->>'effect_version_id' IN(SELECT id FROM app.effect_versions WHERE actor_id=ANY($1::text[]))", "DELETE FROM app.room_effect_events WHERE actor_id=ANY($1::text[])", "DELETE FROM app.effect_streams WHERE room_id IN(SELECT id FROM app.live_rooms WHERE owner_id=ANY($1::text[]))", "DELETE FROM app.event_effect_links WHERE effect_id IN(" + catalog + ")", "UPDATE app.effect_catalog SET current_version=NULL WHERE id IN(" + catalog + ")", "DELETE FROM app.effect_versions WHERE actor_id=ANY($1::text[])"} {
		batch.Queue(sql, ids)
	}
	if e = tx.SendBatch(ctx, batch).Close(); e != nil {
		t.Error("exact Rocket cleanup; manifest retained", e)
		return
	}
	if _, e = tx.Exec(ctx, "DELETE FROM app.effect_catalog WHERE id=ANY($1::text[])", catalogIDs); e != nil {
		t.Error(e)
		return
	}
	hashes := []string{}
	for _, a := range ids {
		hashes = append(hashes, identity.Digest("effect-trigger:"+a))
	}
	if _, e = tx.Exec(ctx, "DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($1::text[])", hashes); e != nil {
		t.Error(e)
		return
	}
	if e = tx.Commit(ctx); e != nil {
		t.Error(e)
		return
	} // Existing scoped fixture cleanup owns accounts/media/Access, never financial rows.
	clean, done := context.WithTimeout(context.Background(), time.Minute)
	defer done()
	if _, e = op.Exec(clean, "DELETE FROM app.live_members WHERE account_id=ANY($1::text[])", ids); e != nil {
		t.Error(e)
		return
	}
	eventsCleanup(t, op, ids, inst, manifest)
}
