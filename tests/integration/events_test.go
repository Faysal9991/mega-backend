//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	deliverypg "github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/events"
	eventshttp "github.com/Faysal9991/mega-backend/internal/modules/events/httpapi"
	eventspg "github.com/Faysal9991/mega-backend/internal/modules/events/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	livepg "github.com/Faysal9991/mega-backend/internal/modules/live/postgres"
	realtimesql "github.com/Faysal9991/mega-backend/internal/modules/realtime/postgres/realtimesql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIntegrationEvents(t *testing.T) {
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
	if os.WriteFile("/private/tmp/biho-events-before.sha256", []byte(before), 0600) != nil {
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
	s1, e := eventspg.New(p1, l1, 30*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	s2, e := eventspg.New(p2, l2, 30*time.Second)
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
	manifest, e := os.CreateTemp("", "biho-events-fixture-*.json")
	if e != nil {
		t.Fatal(e)
	}
	manifestPath := manifest.Name()
	check(json.NewEncoder(manifest).Encode(map[string]any{"accounts": ids, "installations": inst, "sessions": sessions}), "")
	check(manifest.Close(), "")
	defer eventsCleanup(t, op, ids, inst, manifestPath)
	batch := &pgx.Batch{}
	for i, id := range ids {
		batch.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		batch.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic Events','')", id)
		batch.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", inst[i])
		batch.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", sessions[i], id, inst[i], identity.Digest(creds[i].Access))
	}
	check(op.SendBatch(ctx, batch).Close(), "")
	objects := &messengerObjects{data: map[string][]byte{}}
	dr, e := deliverypg.New(p1, nil, objects, config.DeliveryConfig{MediaEnabled: true, Prefix: "events-fixture-" + access.ID(), PublicURL: "https://public.invalid", Timeout: time.Second, DatabaseTimeout: 30 * time.Second, TokenKey: config.Secret(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{5}, 32)))})
	check(e, "")
	var pixels bytes.Buffer
	check(png.Encode(&pixels, image.NewRGBA(image.Rect(0, 0, 8, 8))), "")
	data := pixels.Bytes()
	sum := sha256.Sum256(data)
	upload := func(purpose, key string) string {
		t.Helper()
		u, e := dr.Upload(ctx, creds[0], key, delivery.Upload{Purpose: purpose, ContentType: "image/png", Size: int64(len(data)), SHA256: base64.StdEncoding.EncodeToString(sum[:])})
		check(e, "")
		var objectKey string
		check(op.QueryRow(ctx, "SELECT object_key FROM app.delivery_assets WHERE id=$1", u.Asset.ID).Scan(&objectKey), "")
		objects.mu.Lock()
		objects.data[objectKey] = append([]byte(nil), data...)
		objects.mu.Unlock()
		a, e := dr.Complete(ctx, creds[0], u.Asset.ID)
		check(e, "")
		if a.State != "ready" || a.URL != "" {
			t.Fatal("private poster processor")
		}
		return a.ID
	}
	poster := upload("event_poster", "poster")
	feedImage := upload("feed_image", "wrong-purpose")
	_, e = dr.ReadFeedImage(ctx, poster, false)
	check(e, apperror.NotFound)
	run := func(s *eventspg.Store, a int, id, key string, c events.Command, want apperror.Code) events.Result {
		t.Helper()
		v, e := s.Command(ctx, creds[a], id, key, c, false)
		check(e, want)
		return v
	}
	var now time.Time
	check(op.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now), "")
	d := events.Details{Title: "বাংলা 🎵", Description: "Synthetic schedule", Category: "music", Poster: feedImage, Start: now.Add(time.Hour), End: now.Add(2 * time.Hour), RoomType: "audio", Visibility: "invite_only", Capacity: 4}
	run(s1, 0, "", "purpose-denied", events.Command{Action: "create", Details: &d}, apperror.ValidationFailed)
	d.Poster = poster
	v := run(s1, 0, "", "create", events.Command{Action: "create", Details: &d}, "")
	same := run(s2, 0, "", "create", events.Command{Action: "create", Details: &d}, "")
	if same.Event != v.Event {
		t.Fatal("duplicate event")
	}
	d.Title = "changed"
	run(s2, 0, "", "create", events.Command{Action: "create", Details: &d}, apperror.Conflict)
	d.Title = "বাংলা 🎵"
	_, e = s1.Get(ctx, creds[1], v.Event)
	check(e, apperror.NotFound)
	v = run(s1, 0, v.Event, "publish", events.Command{Action: "publish", Revision: v.Revision}, "")
	run(s1, 1, v.Event, "forbidden-host", events.Command{Action: "cancel", Revision: v.Revision}, apperror.NotFound)
	_, e = s1.Command(ctx, creds[1], v.Event, "staff-denied", events.Command{Action: "cancel", Revision: v.Revision, Reason: "test"}, true)
	check(e, apperror.Forbidden)
	run(s1, 0, v.Event, "invite-nonfriend", events.Command{Action: "invite", Target: ids[1]}, apperror.Forbidden)
	exec("INSERT INTO app.social_edges(owner_id,kind,peer_id) VALUES($1,'friend',$2),($2,'friend',$1),($1,'friend',$3),($3,'friend',$1)", ids[0], ids[1], ids[2])
	v = run(s1, 0, v.Event, "invite-one", events.Command{Action: "invite", Target: ids[1]}, "")
	v = run(s1, 0, v.Event, "invite-two", events.Command{Action: "invite", Target: ids[2]}, "")
	_, e = s2.Get(ctx, creds[1], v.Event)
	check(e, "")
	// Actual HTTP envelopes and private poster download, using production middleware.
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler, e := eventshttp.New(s1, dr, logger)
	check(e, "")
	cfg, e := config.Load(func(string) (string, bool) { return "", false })
	check(e, "")
	router, e := httpserver.NewRouter(cfg.HTTP, logger, httpserver.NewLifecycle(nil), handler.Mount)
	check(e, "")
	fixtures := []map[string]any{}
	for _, tc := range []struct{ path, schema string }{{"/events/" + v.Event, "EventResponse"}, {"/events?mode=mine&limit=1", "EventPageResponse"}, {"/events/categories", "CategoriesResponse"}} {
		request := httptest.NewRequest("GET", "/api/v1"+tc.path, nil)
		request.Header.Set("Authorization", "Bearer "+creds[0].Access)
		request.Header.Set("X-Installation-ID", creds[0].Installation)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request)
		if w.Code != 200 {
			t.Fatal("actual Events API", w.Code, w.Body.String())
		}
		var body any
		check(json.Unmarshal(w.Body.Bytes(), &body), "")
		fixtures = append(fixtures, map[string]any{"schema": tc.schema, "body": body})
	}
	serialized, e := json.Marshal(fixtures)
	check(e, "")
	check(os.WriteFile("/private/tmp/biho-events-api-fixtures.json", serialized, 0600), "")
	t.Run("private_poster_HTTP_deadline", func(t *testing.T) {
		request := httptest.NewRequest("GET", "/api/v1/events/"+v.Event+"/poster", nil)
		request.Header.Set("Authorization", "Bearer "+creds[1].Access)
		request.Header.Set("X-Installation-ID", creds[1].Installation)
		imageResponse := httptest.NewRecorder()
		router.ServeHTTP(imageResponse, request)
		if imageResponse.Code != 200 || imageResponse.Header().Get("Content-Type") != "image/png" {
			t.Fatal("authorized private poster", imageResponse.Code)
		}
	})

	_, e = s2.Get(ctx, creds[3], v.Event)
	check(e, apperror.NotFound)
	slot := run(s1, 0, v.Event, "slot", events.Command{Action: "slot", SlotTitle: "Song", SlotStart: d.Start, Duration: 10, SlotCapacity: 1}, "")
	v = slot
	run(s1, 0, v.Event, "overlap-slot", events.Command{Action: "slot", SlotTitle: "Overlap", SlotStart: d.Start.Add(time.Minute), Duration: 10, SlotCapacity: 1}, apperror.Conflict)
	b1 := run(s1, 1, v.Event, "request-one", events.Command{Action: "request", Slot: *slot.Slot}, "")
	b2 := run(s2, 2, v.Event, "request-two", events.Command{Action: "request", Slot: *slot.Slot}, "")
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i, b := range []events.Result{b1, b2} {
		wg.Go(func() {
			s := s1
			if i == 1 {
				s = s2
			}
			_, e := s.Command(ctx, creds[0], v.Event, "approve-"+*b.Booking, events.Command{Action: "approve", Booking: *b.Booking}, false)
			errs <- e
		})
	}
	wg.Wait()
	close(errs)
	success, conflicts := 0, 0
	for e := range errs {
		if e == nil {
			success++
		} else if apperror.Public(e).Code() == apperror.Conflict {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatal("concurrent overbooking", success, conflicts)
	}

	// One performer cannot reserve overlapping windows in separate events.
	var winner string
	check(op.QueryRow(ctx, "SELECT account_id FROM app.event_bookings WHERE event_id=$1 AND state='approved'", v.Event).Scan(&winner), "")
	winnerIndex := 1
	if winner == ids[2] {
		winnerIndex = 2
	}
	publicDetails := d
	publicDetails.Visibility = "public"
	other := run(s1, 0, "", "overlap-event", events.Command{Action: "create", Details: &publicDetails}, "")
	other = run(s1, 0, other.Event, "overlap-publish", events.Command{Action: "publish", Revision: other.Revision}, "")
	otherSlot := run(s1, 0, other.Event, "overlap-event-slot", events.Command{Action: "slot", SlotTitle: "Concurrent performance", SlotStart: d.Start, Duration: 10, SlotCapacity: 1}, "")
	otherBooking := run(s2, winnerIndex, other.Event, "overlap-request", events.Command{Action: "request", Slot: *otherSlot.Slot}, "")
	run(s1, 0, other.Event, "overlap-approve", events.Command{Action: "approve", Booking: *otherBooking.Booking}, apperror.Conflict)
	other = run(s1, 0, other.Event, "cancel-other", events.Command{Action: "cancel", Revision: otherBooking.Revision}, "")
	run(s2, 0, other.Event, "cancel-other", events.Command{Action: "cancel", Revision: otherBooking.Revision}, "")
	performers, e := s2.People(ctx, creds[1], v.Event, "performers", "", 20)
	check(e, "")
	if len(performers.Items) == 0 {
		t.Fatal("performer page")
	}
	p, e := s1.List(ctx, creds[0], "mine", "", 1)
	check(e, "")
	if len(p.Items) != 1 {
		t.Fatal("owner list")
	}
	// Independently claimed outbox work across two dispatcher instances.
	d1, d2 := &deliverypg.Dispatcher{Repo: dr, Events: s1}, &deliverypg.Dispatcher{Repo: dr, Events: s2}
	for i := 0; i < 12; i++ {
		worked, e := d1.Step(ctx, []string{"event_notice"})
		check(e, "")
		if !worked {
			break
		}
		worked, e = d2.Step(ctx, []string{"event_notice"})
		check(e, "")
		if !worked {
			break
		}
	}

	// RSVP enables reminders; operator advances only this fixture's durable due time.
	run(s1, 1, v.Event, "interested", events.Command{Action: "rsvp", RSVP: "going"}, "")
	exec("UPDATE app.delivery_outbox o SET available_at=clock_timestamp() FROM app.event_notices n WHERE n.id=o.payload->>'notice_id' AND n.event_id=$1 AND n.kind='reminder_15m'", v.Event)
	worked, e := d2.Step(ctx, []string{"event_notice"})
	check(e, "")
	if !worked {
		t.Fatal("due reminder not claimed")
	}
	var reminderCount int
	check(op.QueryRow(ctx, "SELECT count(*) FROM app.notifications WHERE account_id=$1 AND kind='scheduled_event' AND payload->>'event_type'='reminder_15m'", ids[1]).Scan(&reminderCount), "")
	if reminderCount != 1 {
		t.Fatal("reminder recipient isolation", reminderCount)
	}

	var reminderJob, reminderLease string
	var reminderPayload []byte
	check(op.QueryRow(ctx, "SELECT o.id,o.lease_id,o.payload FROM app.delivery_outbox o JOIN app.event_notices n ON n.id=o.payload->>'notice_id' WHERE n.event_id=$1 AND n.kind='reminder_15m'", v.Event).Scan(&reminderJob, &reminderLease, &reminderPayload), "")
	check(s1.Deliver(ctx, reminderJob, reminderLease, reminderPayload), "")
	check(op.QueryRow(ctx, "SELECT count(*) FROM app.notifications WHERE account_id=$1 AND kind='scheduled_event' AND payload->>'event_type'='reminder_15m'", ids[1]).Scan(&reminderCount), "")
	if reminderCount != 1 {
		t.Fatal("duplicate reminder replay")
	}
	var noticeCount int
	check(op.QueryRow(ctx, "SELECT count(*) FROM app.notifications WHERE account_id=$1 AND kind='scheduled_event'", ids[1]).Scan(&noticeCount), "")
	if noticeCount == 0 {
		t.Fatal("durable inbox")
	}
	exec("INSERT INTO app.social_edges(owner_id,kind,peer_id) VALUES($1,'block',$2)", ids[0], ids[1])
	_, e = s2.Get(ctx, creds[1], v.Event)
	check(e, apperror.NotFound)
	inbox, e := realtimesql.New(p2).Inbox(ctx, realtimesql.InboxParams{AccountID: ids[1], AfterSequence: 0, Limit: 20})
	check(e, "")
	for _, n := range inbox {
		if n.Kind == "scheduled_event" {
			t.Fatal("blocked replay leaked")
		}
	}
	exec("DELETE FROM app.social_edges WHERE owner_id=$1 AND peer_id=$2 AND kind='block'", ids[0], ids[1])
	// Rescheduling cancels retained bookings rather than moving consent implicitly.
	raw, e := s1.Get(ctx, creds[0], v.Event)
	check(e, "")
	var doc struct {
		Revision int64 `json:"revision"`
	}
	check(json.Unmarshal(raw, &doc), "")
	d.Start = d.Start.Add(24 * time.Hour)
	d.End = d.End.Add(24 * time.Hour)
	v = run(s1, 0, v.Event, "reschedule", events.Command{Action: "reschedule", Revision: doc.Revision, Details: &d}, "")
	var retained, oldJobs int
	check(op.QueryRow(ctx, "SELECT count(*) FROM app.event_bookings WHERE event_id=$1 AND state='canceled'", v.Event).Scan(&retained), "")
	check(op.QueryRow(ctx, "SELECT count(*) FROM app.delivery_outbox o JOIN app.event_notices n ON n.id=o.payload->>'notice_id' WHERE n.event_id=$1 AND n.schedule_revision<2 AND o.state IN('pending','running')", v.Event).Scan(&oldJobs), "")
	if retained != 2 || oldJobs != 0 {
		t.Fatal("reschedule recovery", retained, oldJobs)
	}
	exec("UPDATE app.identity_accounts SET status='restricted' WHERE id=$1", ids[2])
	_, e = s1.Get(ctx, creds[2], v.Event)
	check(e, apperror.Unauthenticated)
	exec("UPDATE app.identity_accounts SET status='active' WHERE id=$1", ids[2])

	categoryCode := "synthetic_" + strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r + 'g' - '0'
		}
		return r
	}, ids[3][:16])
	check(s1.Category(ctx, creds[3], "category-denied", events.CategoryChange{Code: "birthday", Label: "Birthday", Enabled: true, Revision: 1, Reason: "test"}), apperror.Forbidden)
	exec("INSERT INTO app.access_overrides(account_id,action,allowed,expires_at) VALUES($1,'events.categories.manage',true,clock_timestamp()+interval '1 hour')", ids[3])
	check(s1.Category(ctx, creds[3], "category-create", events.CategoryChange{Code: categoryCode, Label: "Synthetic category", Enabled: true, Revision: 0, Reason: "isolated test"}), "")
	check(s2.Category(ctx, creds[3], "category-create", events.CategoryChange{Code: categoryCode, Label: "Synthetic category", Enabled: true, Revision: 0, Reason: "isolated test"}), "")
	check(s1.Category(ctx, creds[3], "category-update", events.CategoryChange{Code: categoryCode, Label: "Synthetic category", Enabled: false, Revision: 1, Reason: "isolated test"}), "")
	check(s2.Category(ctx, creds[3], "category-stale", events.CategoryChange{Code: categoryCode, Label: "Synthetic category", Enabled: true, Revision: 1, Reason: "isolated test"}), apperror.Conflict)
	exec("INSERT INTO app.live_global_bans(account_id,active) VALUES($1,true)", ids[2])
	_, e = s2.Get(ctx, creds[2], v.Event)
	check(e, apperror.Forbidden)
	exec("DELETE FROM app.live_global_bans WHERE account_id=$1", ids[2])
	// Test clock advancement via isolated operator fixture; no production clock override.
	exec("UPDATE app.scheduled_events SET starts_at=clock_timestamp()-interval '1 minute',ends_at=clock_timestamp()+interval '1 hour' WHERE id=$1", v.Event)
	room, roomSession := access.ID(), access.ID()
	exec("INSERT INTO app.live_rooms(id,session_id,owner_id,kind,title,state,capacity,seats,visibility,locked) VALUES($1,$2,$3,'audio','Synthetic Events','open',4,2,'private',true)", room, roomSession, ids[0])
	v = run(s1, 0, v.Event, "start", events.Command{Action: "start", Revision: v.Revision, Room: room}, "")
	var members int
	check(op.QueryRow(ctx, "SELECT count(*) FROM app.live_members WHERE room_id=$1", room).Scan(&members), "")
	if members != 0 {
		t.Fatal("event bypassed Live admission")
	}
	v = run(s1, 0, v.Event, "complete", events.Command{Action: "complete", Revision: v.Revision}, "")
	var roomState string
	check(op.QueryRow(ctx, "SELECT state FROM app.live_rooms WHERE id=$1", room).Scan(&roomState), "")
	if roomState != "open" {
		t.Fatal("event changed Live authority")
	}

	// Two maintenance instances complete the same overdue schedule once.
	due := run(s1, 0, "", "due-create", events.Command{Action: "create", Details: &d}, "")
	due = run(s1, 0, due.Event, "due-publish", events.Command{Action: "publish", Revision: due.Revision}, "")
	exec("UPDATE app.scheduled_events SET starts_at=clock_timestamp()-interval '2 hours',ends_at=clock_timestamp()-interval '1 hour' WHERE id=$1", due.Event)
	maintenanceErrors := make(chan error, 2)
	for _, store := range []*eventspg.Store{s1, s2} {
		wg.Go(func() { maintenanceErrors <- store.Maintain(ctx) })
	}
	wg.Wait()
	close(maintenanceErrors)
	for err := range maintenanceErrors {
		check(err, "")
	}
	var completionCount int
	check(op.QueryRow(ctx, "SELECT count(*) FROM app.event_audit WHERE event_id=$1 AND action='complete' AND actor_id IS NULL", due.Event).Scan(&completionCount), "")
	if completionCount != 1 {
		t.Fatal("duplicate maintenance completion", completionCount)
	}
	dueDocument, e := s2.Get(ctx, creds[0], due.Event)
	check(e, "")
	var dueState struct {
		State string `json:"state"`
	}
	check(json.Unmarshal(dueDocument, &dueState), "")
	if dueState.State != "completed" {
		t.Fatal("overdue schedule not completed")
	}
	var money bool
	check(op.QueryRow(ctx, "SELECT app.call_money_enabled()").Scan(&money), "")
	if money {
		t.Fatal("monetary gate enabled")
	}
	after := messengerFinancialReceipt(t, ctx, op)
	if before != after {
		t.Fatal("financial fingerprint changed")
	}
	if !t.Failed() {
		t.Logf("PASS event lifecycle/private posters/bookings/two-pool race/block replay/reschedule/room admission;14 financial tables unchanged SHA256=%s", after)
	} else {
		t.Logf("Core lifecycle checks reached financial comparison SHA256=%s; HTTP subtest failed, overall acceptance FAIL", after)
	}
}
func eventsCleanup(t *testing.T, op *pgx.Conn, ids, inst []string, manifest string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tx, e := op.Begin(ctx)
	if e != nil {
		t.Error("Events cleanup begin", e)
		return
	}
	defer tx.Rollback(ctx)
	events := "SELECT id FROM app.scheduled_events WHERE owner_id=ANY($1::text[])"
	sqls := []string{"DELETE FROM app.delivery_outbox WHERE topic='event_notice' AND payload->>'notice_id' IN(SELECT n.id FROM app.event_notices n JOIN app.scheduled_events e ON e.id=n.event_id WHERE e.owner_id=ANY($1::text[]))", "DELETE FROM app.event_commands WHERE actor_id=ANY($1::text[])", "DELETE FROM app.event_categories WHERE code IN(SELECT details->>'code' FROM app.event_audit WHERE actor_id=ANY($1::text[]) AND action='category' AND details->>'code' LIKE 'synthetic_%')", "DELETE FROM app.event_audit WHERE actor_id=ANY($1::text[]) OR event_id IN(" + events + ")"}
	for _, table := range []string{"event_notices", "event_bookings", "event_slots", "event_audience"} {
		sqls = append(sqls, "DELETE FROM app."+table+" WHERE event_id IN("+events+")")
	}
	sqls = append(sqls, "DELETE FROM app.scheduled_events WHERE owner_id=ANY($1::text[])", "DELETE FROM app.live_rooms WHERE owner_id=ANY($1::text[])", "DELETE FROM app.live_global_bans WHERE account_id=ANY($1::text[])")
	for _, sql := range sqls {
		if _, e = tx.Exec(ctx, sql, ids); e != nil {
			t.Error("exact Events cleanup failed; manifest retained", e)
			return
		}
	}
	hashes := []string{}
	for _, id := range ids {
		hashes = append(hashes, identity.Digest("events-write:"+id))
	}
	if _, e = tx.Exec(ctx, "DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($1::text[])", hashes); e != nil {
		t.Error(e)
		return
	}
	if e = tx.Commit(ctx); e != nil {
		t.Error(e)
		return
	}
	feedCleanup(t, op, ids, inst, manifest)
}
