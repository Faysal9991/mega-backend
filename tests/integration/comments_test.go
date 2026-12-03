//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	deliverypg "github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	livepg "github.com/Faysal9991/mega-backend/internal/modules/live/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type commentProvider struct {
	mu     sync.Mutex
	fail   bool
	events []live.CommentEvent
}

func (*commentProvider) SendGift(context.Context, string, []byte) error {
	return errors.New("unexpected gift")
}
func (p *commentProvider) SendComment(_ context.Context, _ string, b []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fail {
		p.fail = false
		return errors.New("controlled provider outage")
	}
	var e live.CommentEvent
	if json.Unmarshal(b, &e) != nil {
		return errors.New("invalid event")
	}
	p.events = append(p.events, e)
	return nil
}
func TestIntegrationRoomComments(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("isolated acknowledgment required")
	}
	load := func(prefix, role string) config.DatabaseConfig {
		c, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv(prefix + k) }, config.Test)
		if e != nil || c.Name != "biho_live_test" || c.User != role || (c.SSLMode != "require" && c.SSLMode != "verify-full") {
			t.Fatal("isolated test configuration")
		}
		c.MaxConns = 3
		return c
	}
	app, admin := load("TEST_", "biho_live_test_app"), load("TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	cc, e := platform.ConnectionConfig(admin)
	if e != nil {
		t.Fatal("config")
	}
	op, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("operator unavailable")
	}
	defer op.Close(context.Background())
	var db, role string
	if op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != admin.Name || role != admin.User {
		t.Fatal("authenticated guard")
	}
	m, e := platform.NewMigrator(admin)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.Up(ctx); e != nil {
		t.Fatal(e)
	}
	v, e := m.Version(ctx)
	m.Close()
	if e != nil || v != 19 {
		t.Fatal("schema17")
	}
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
	limits := live.Limits{Capacity: 10, Seats: 4, TokenTTL: time.Minute, ProviderTimeout: time.Second, EventAge: time.Hour, DatabaseTimeout: 30 * time.Second, Comments: live.CommentLimits{Burst: 100, PerMinute: 1000}}
	r1, e := livepg.New(p1, limits)
	if e != nil {
		t.Fatal(e)
	}
	r2, e := livepg.New(p2, limits)
	if e != nil {
		t.Fatal(e)
	}
	var existing int
	if e = op.QueryRow(ctx, "SELECT (SELECT count(*) FROM app.identity_accounts)+(SELECT count(*) FROM app.delivery_outbox WHERE topic='room_comment')").Scan(&existing); e != nil || existing != 0 {
		t.Fatal("fixture requires no existing accounts/comment intents; existing data preserved")
	}
	ids := []string{access.ID(), access.ID(), access.ID(), access.ID()}
	a, b, owner, outsider := ids[0], ids[1], ids[2], ids[3]
	room, session, staff := access.ID(), access.ID(), access.ID()
	pkgs := []string{access.ID(), access.ID()}
	versions := []string{access.ID(), access.ID()}
	assets := []string{access.ID(), access.ID(), access.ID(), access.ID(), access.ID()}
	visuals := []string{access.ID(), access.ID()}
	terms := []string{access.ID(), access.ID()}
	creds := map[string]access.Credentials{}
	manifest, e := os.CreateTemp("", "biho-comments-fixture-*.json")
	if e != nil {
		t.Fatal(e)
	}
	manifestPath := manifest.Name()
	_ = json.NewEncoder(manifest).Encode(map[string]any{"accounts": ids, "room": room, "session": session, "role": staff, "packages": pkgs, "versions": versions, "assets": assets, "terms": terms})
	manifest.Close()
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 90*time.Second)
		defer done()
		tx, e := op.Begin(clean)
		if e != nil {
			t.Error("cleanup begin")
			return
		}
		defer tx.Rollback(context.Background())
		statements := []string{
			"DELETE FROM app.delivery_outbox WHERE topic='notification_fanout' AND payload->>'package_id'=ANY($4::text[])",
			"DELETE FROM app.delivery_outbox WHERE topic='room_comment' AND aggregate_id IN(SELECT id FROM app.live_comment_events WHERE room_id=$2)",
			"DELETE FROM app.live_comment_commands WHERE room_id=$2", "DELETE FROM app.live_comment_events WHERE room_id=$2", "DELETE FROM app.live_comment_mutes WHERE room_id=$2", "DELETE FROM app.live_room_comments WHERE room_id=$2", "DELETE FROM app.live_comment_streams WHERE room_id=$2",
			"DELETE FROM app.package_revocations WHERE entitlement_id=ANY($6::text[])", "DELETE FROM app.package_entitlements WHERE id=ANY($6::text[])", "DELETE FROM app.package_visual_heads WHERE package_id=ANY($4::text[])", "DELETE FROM app.package_visual_versions WHERE package_id=ANY($4::text[])", "UPDATE app.package_catalog SET current_version=NULL WHERE id=ANY($4::text[])", "DELETE FROM app.package_versions WHERE package_id=ANY($4::text[])", "DELETE FROM app.delivery_assets WHERE id=ANY($5::text[])", "DELETE FROM app.package_catalog WHERE id=ANY($4::text[])",
			"DELETE FROM app.live_members WHERE room_id=$2", "DELETE FROM app.live_rooms WHERE id=$2", "DELETE FROM app.access_overrides WHERE account_id=ANY($1::text[])", "DELETE FROM app.live_global_bans WHERE account_id=ANY($1::text[])", "DELETE FROM app.access_audit WHERE actor=ANY($1::text[])", "DELETE FROM app.access_assignments WHERE account_id=ANY($1::text[])", "DELETE FROM app.access_role_permissions WHERE role_id=$3", "DELETE FROM app.access_roles WHERE id=$3", "DELETE FROM app.access_owners WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_sessions WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])", "DELETE FROM app.identity_installations WHERE id=ANY($1::text[])"}
		for i, s := range statements {
			if _, e = tx.Exec(clean, "WITH fixture AS(SELECT $1::text[],$2::text,$3::text,$4::text[],$5::text[],$6::text[]) "+s, ids, room, staff, pkgs, assets, terms); e != nil {
				t.Error("tracked cleanup step", i)
				return
			}
		}
		hashes := []string{}
		for _, id := range ids {
			hashes = append(hashes, identity.Digest("profiles-access:"+id))
		}
		if _, e = tx.Exec(clean, "DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($1::text[])", hashes); e != nil {
			t.Error("rate cleanup")
			return
		}
		if e = tx.Commit(clean); e != nil {
			t.Error("cleanup commit")
			return
		}
		os.Remove(manifestPath)
	}()
	batch := &pgx.Batch{}
	for _, id := range ids {
		c := access.Credentials{Access: strings.Repeat("x", 11) + id, Installation: id}
		creds[id] = c
		batch.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		batch.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic comments','')", id)
		batch.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", id)
		batch.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$1,$1,$2,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", id, identity.Digest(c.Access))
	}
	batch.Queue("INSERT INTO app.access_owners(account_id) VALUES($1)", owner)
	batch.Queue("INSERT INTO app.access_roles(id,name) VALUES($1,'Synthetic comments staff')", staff)
	for _, p := range access.ModeratorDefaults() {
		batch.Queue("INSERT INTO app.access_role_permissions(role_id,permission) VALUES($1,$2)", staff, p)
	}
	batch.Queue("INSERT INTO app.access_assignments(account_id,role_id) VALUES($1,$2)", b, staff)
	batch.Queue("INSERT INTO app.live_rooms(id,session_id,owner_id,kind,title,state,capacity,seats) VALUES($1,$2,$3,'audio','Synthetic comments','open',10,4)", room, session, a)
	for i, id := range ids[:3] {
		batch.Queue("INSERT INTO app.live_members(room_id,account_id,role,state,muted) VALUES($1,$2,$3,'active',true)", room, id, []string{"host", "admin", "audience"}[i])
	}
	result := op.SendBatch(ctx, batch)
	for range batch.Len() {
		if _, e = result.Exec(); e != nil {
			result.Close()
			t.Fatal("fixture setup")
		}
	}
	if e = result.Close(); e != nil {
		t.Fatal("setup commit")
	}
	post := func(r *livepg.Repository, actor, key, text string) (live.CommentEvent, error) {
		return r.CommentCommand(ctx, creds[actor], live.CommentCommand{Kind: "comment.created", RoomID: room, SessionID: session, Key: key, Text: text})
	}
	expect := func(e error, code apperror.Code) {
		t.Helper()
		if e == nil || apperror.Public(e).Code() != code {
			t.Fatalf("expected %s got safe code %s (%s)", code, apperror.Public(e).Code(), commentFailure(e))
		}
	}
	t.Run("Unicode membership idempotency and mute isolation", func(t *testing.T) {
		if _, e = post(r1, outsider, access.ID(), "not joined"); e == nil {
			t.Fatal("nonmember accepted")
		}
		bad := live.CommentCommand{Kind: "comment.created", RoomID: room, SessionID: access.ID(), Key: access.ID(), Text: "stale"}
		_, e = r1.CommentCommand(ctx, creds[a], bad)
		expect(e, apperror.Conflict)
		key := access.ID()
		var wg sync.WaitGroup
		responses := make(chan live.CommentEvent, 2)
		failures := make(chan error, 2)
		for _, r := range []*livepg.Repository{r1, r2} {
			wg.Go(func() {
				v, e := post(r, a, key, "বাংলা 👨‍👩‍👧‍👦")
				responses <- v
				failures <- e
			})
		}
		wg.Wait()
		close(responses)
		close(failures)
		for e := range failures {
			if e != nil {
				t.Fatal("concurrent submit", apperror.Public(e).Code(), commentFailure(e))
			}
		}
		var event string
		for v := range responses {
			if event != "" && v.ID != event {
				t.Fatal("duplicate event")
			}
			event = v.ID
		}
		_, e = post(r1, a, key, "changed")
		expect(e, apperror.Conflict)
		mute := live.CommentCommand{Kind: "comment.muted", RoomID: room, SessionID: session, Target: a, Key: access.ID(), Reason: "Synthetic moderation"}
		_, e = r1.CommentCommand(ctx, creds[b], mute)
		expect(e, apperror.Forbidden)
		for _, p := range []string{live.CommentMute, live.CommentDelete} {
			if _, e = op.Exec(ctx, "INSERT INTO app.access_role_permissions(role_id,permission) VALUES($1,$2)", staff, p); e != nil {
				t.Fatal("explicit grant")
			}
		}
		if _, e = r2.CommentCommand(ctx, creds[b], mute); e != nil {
			t.Fatal("comment mute", apperror.Public(e).Code(), commentFailure(e))
		}
		if _, e = r1.CommentCommand(ctx, creds[b], mute); e != nil {
			t.Fatal("mute replay")
		}
		_, e = post(r2, a, key, "বাংলা 👨‍👩‍👧‍👦")
		expect(e, apperror.Forbidden)
		if _, e = op.Exec(ctx, "DELETE FROM app.access_role_permissions WHERE role_id=$1 AND permission=$2", staff, live.CommentMute); e != nil {
			t.Fatal("revoke")
		}
		_, e = r1.CommentCommand(ctx, creds[b], mute)
		expect(e, apperror.Forbidden)
		mute.Kind = "comment.unmuted"
		mute.Key = access.ID()
		if _, e = r1.CommentCommand(ctx, creds[owner], mute); e != nil {
			t.Fatal("owner unmute")
		}
		var microphone bool
		var state string
		if e = op.QueryRow(ctx, "SELECT muted,state FROM app.live_members WHERE room_id=$1 AND account_id=$2", room, a).Scan(&microphone, &state); e != nil || !microphone || state != "active" {
			t.Fatal("comment moderation changed media/member")
		}
		protected := mute
		protected.Kind = "comment.muted"
		protected.Target = owner
		protected.Key = access.ID()
		if _, e = op.Exec(ctx, "INSERT INTO app.access_role_permissions(role_id,permission) VALUES($1,$2)", staff, live.CommentMute); e != nil {
			t.Fatal("grant")
		}
		_, e = r1.CommentCommand(ctx, creds[b], protected)
		expect(e, apperror.Forbidden)
		del := live.CommentCommand{Kind: "comment.deleted", RoomID: room, SessionID: session, Target: event, Key: access.ID(), Reason: "Synthetic deletion"}
		_, e = r1.CommentCommand(ctx, creds[a], del)
		expect(e, apperror.Forbidden)
		if _, e = r2.CommentCommand(ctx, creds[b], del); e != nil {
			t.Fatal("delete", apperror.Public(e).Code(), commentFailure(e))
		}
		if _, e = r1.CommentCommand(ctx, creds[b], del); e != nil {
			t.Fatal("delete replay")
		}
		replay, e := post(r2, a, key, "বাংলা 👨‍👩‍👧‍👦")
		if e != nil || replay.Kind != "comment.deleted" || replay.CommentID != event || replay.ID == event {
			t.Fatal("deleted retry did not return actual tombstone")
		}
		if _, e = op.Exec(ctx, "DELETE FROM app.access_role_permissions WHERE role_id=$1 AND permission=$2", staff, live.CommentDelete); e != nil {
			t.Fatal("delete permission revocation")
		}
		_, e = r1.CommentCommand(ctx, creds[b], del)
		expect(e, apperror.Forbidden)
		page, e := r2.CommentHistory(ctx, creds[a], room, session, "", 50)
		if e != nil {
			t.Fatal("history")
		}
		for _, v := range page.Events {
			if v.CommentID == event && v.Kind == "comment.created" {
				t.Fatal("deleted content exposed")
			}
		}
		var count int
		if e = op.QueryRow(ctx, "SELECT count(*) FROM app.access_audit WHERE actor=$1 AND action='comment.deleted'", b).Scan(&count); e != nil || count != 1 {
			t.Fatal("audit replay duplicated")
		}
	})
	t.Run("current package priority expiry revocation and SVGAs", func(t *testing.T) {
		batch := &pgx.Batch{}
		for i, p := range pkgs {
			batch.Queue("INSERT INTO app.package_catalog(id,code) VALUES($1,$2)", p, "comments_"+p[:8])
			batch.Queue("INSERT INTO app.package_versions(id,package_id,name,description,price,duration_seconds,powers,listing_priority,active) VALUES($1,$2,'Synthetic comment visuals','',100,3600,ARRAY['benefit.badge'],0,true)", versions[i], p)
			batch.Queue("UPDATE app.package_catalog SET current_version=$2 WHERE id=$1", p, versions[i])
			batch.Queue("INSERT INTO app.package_visual_versions(id,package_id,priority,bubble_color,actor_id,reason) VALUES($1,$2,$3,$4,$5,'Synthetic comment visual fixture')", visuals[i], p, []int32{1, 10}[i], []string{"#ABCDEF", ""}[i], owner)
			batch.Queue("INSERT INTO app.package_visual_heads(package_id,version_id) VALUES($1,$2)", p, visuals[i])
			batch.Queue("INSERT INTO app.package_entitlements(id,account_id,package_id,starts_at,expires_at,source) VALUES($1,$2,$3,clock_timestamp()-interval '2 hours',clock_timestamp()+interval '1 hour','direct')", terms[i], a, p)
		}
		for i, asset := range assets {
			pkgIndex := 0
			if i >= 2 {
				pkgIndex = 1
			}
			format, mime, purpose, category, profile := "png", "image/png", []string{"profile_frame", "package_badge", "comment_frame", "profile_frame", "chat_bubble_frame"}[i], []string{"profile_frame", "badge", "comment_frame", "profile_frame", "chat_bubble_frame"}[i], "package-raster-v1"
			fps, frames, images, pixels := 0, 1, 1, 64
			if i == 1 {
				format, mime, frames, images = "gif", "image/gif", 2, 2
			}
			if i == 2 {
				format, mime, profile, fps, frames = "svga", "application/x-svga", "svga-2x-bitmap-v1", 10, 3
			}
			key := "comments-fixture/" + asset + "/image." + format
			batch.Queue("INSERT INTO app.delivery_assets(id,owner_id,target_id,package_id,purpose,object_key,declared_type,declared_size,checksum,state,approved_key,public_url,width,height,format,frame_count,duration_ms,transparent,processing_profile,fps,embedded_images,decoded_pixels,overlay_eligible) VALUES($1,$2,$2,$3,$4,$5,$6,1,'synthetic metadata','ready',$5,$7,8,8,$8,$9,300,true,$10,$11,$12,$13,true)", asset, owner, pkgs[pkgIndex], purpose, key, mime, "https://media.example.invalid/"+key, format, frames, profile, fps, images, pixels)
			batch.Queue("INSERT INTO app.package_visual_assets(version_id,category,asset_id) VALUES($1,$2,$3)", visuals[pkgIndex], category, asset)
		}
		result := op.SendBatch(ctx, batch)
		for range batch.Len() {
			if _, e = result.Exec(); e != nil {
				result.Close()
				t.Fatal("visual fixture setup")
			}
		}
		if e = result.Close(); e != nil {
			t.Fatal("visual fixture commit")
		}
		terms = append(terms, access.ID())
		if _, e = op.Exec(ctx, "INSERT INTO app.package_entitlements(id,account_id,package_id,starts_at,expires_at,source) VALUES($1,$2,$3,clock_timestamp()-interval '2 hours',clock_timestamp()+interval '1 hour','direct')", terms[2], b, pkgs[0]); e != nil {
			t.Fatal("second sender terms")
		}
		if _, e = post(r2, b, access.ID(), "second sender badge"); e != nil {
			t.Fatal("second sender")
		}
		event, e := post(r1, a, access.ID(), "দেখুন visual 🙂")
		if e != nil {
			t.Fatal("visual comment", apperror.Public(e).Code(), commentFailure(e))
		}
		if len(event.Visuals) != 5 {
			t.Fatal("all visual categories", len(event.Visuals))
		}
		foundSVG, priority := false, false
		for _, v := range event.Visuals {
			if v.Format == "svga" && v.Category == "comment_frame" && v.FPS == 10 {
				foundSVG = true
			}
			if v.Category == "profile_frame" && v.AssetID == assets[3] {
				priority = true
			}
		}
		if !foundSVG || !priority {
			t.Fatal("SVGA/priority metadata")
		}
		if _, e = op.Exec(ctx, "INSERT INTO app.access_overrides(account_id,action,allowed,expires_at) VALUES($1,'benefit.badge',false,clock_timestamp()+interval '1 hour')", a); e != nil {
			t.Fatal("deny fixture")
		}
		event, e = post(r2, a, access.ID(), "deny badge")
		if e != nil || len(event.Visuals) != 4 {
			t.Fatal("explicit badge deny")
		}
		mixed, e := r1.CommentHistory(ctx, creds[a], room, session, "", 50)
		if e != nil {
			t.Fatal("mixed history")
		}
		unaffected := false
		for _, ev := range mixed.Events {
			if ev.SenderID == b {
				for _, v := range ev.Visuals {
					if v.Category == "badge" {
						unaffected = true
					}
				}
			}
		}
		if !unaffected {
			t.Fatal("one sender deny affected another sender")
		}
		if _, e = op.Exec(ctx, "DELETE FROM app.access_overrides WHERE account_id=$1", a); e != nil {
			t.Fatal(e)
		}
		if _, e = op.Exec(ctx, "UPDATE app.package_entitlements SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1", terms[1]); e != nil {
			t.Fatal(e)
		}
		event, e = post(r1, a, access.ID(), "expired high")
		if e != nil || len(event.Visuals) != 3 {
			t.Fatal("expiry fallback")
		}
		for _, v := range event.Visuals {
			if v.Category == "profile_frame" && v.AssetID != assets[0] {
				t.Fatal("lower package fallback")
			}
		}
		if _, e = op.Exec(ctx, "INSERT INTO app.package_revocations(entitlement_id,actor_id) VALUES($1,$2)", terms[0], owner); e != nil {
			t.Fatal(e)
		}
		event, e = post(r2, a, access.ID(), "revoked low")
		if e != nil || len(event.Visuals) != 0 {
			t.Fatal("revocation")
		}
		page, e := r1.CommentHistory(ctx, creds[a], room, session, "", 2)
		if e != nil || !page.More || page.Next == "" {
			t.Fatal("reconnect page")
		}
		for _, v := range page.Events {
			if len(v.Visuals) != 0 {
				t.Fatal("historical style falsely active")
			}
		}
		if _, e = r2.CommentHistory(ctx, creds[a], room, session, page.Next, 50); e != nil {
			t.Fatal("reconnect continuation")
		}
	})
	t.Run("restrictions separate mute and bounded quotas", func(t *testing.T) {
		if _, e = op.Exec(ctx, "INSERT INTO app.live_global_bans(account_id,active) VALUES($1,true)", a); e != nil {
			t.Fatal(e)
		}
		_, e = post(r2, a, access.ID(), "banned")
		expect(e, apperror.Forbidden)
		if _, e = op.Exec(ctx, "DELETE FROM app.live_global_bans WHERE account_id=$1", a); e != nil {
			t.Fatal(e)
		}
		if _, e = op.Exec(ctx, "UPDATE app.live_rooms SET locked=true WHERE id=$1", room); e != nil {
			t.Fatal(e)
		}
		if _, e = post(r1, a, access.ID(), "existing locked-room member"); e != nil {
			t.Fatal("room lock semantics changed")
		}
		if _, e = op.Exec(ctx, "INSERT INTO app.live_members(room_id,account_id,role,state) VALUES($1,$2,'audience','active')", room, outsider); e != nil {
			t.Fatal(e)
		}
		low := limits
		low.Comments = live.CommentLimits{Burst: 1, PerMinute: 1}
		limited, e := livepg.New(p2, low)
		if e != nil {
			t.Fatal(e)
		}
		key := access.ID()
		if _, e = post(limited, outsider, key, "quota first"); e != nil {
			t.Fatal("first quota")
		}
		_, e = post(limited, outsider, access.ID(), "quota second")
		expect(e, apperror.RateLimited)
		if _, e = post(limited, outsider, key, "quota first"); e != nil {
			t.Fatal("quota broke idempotency")
		}
		if _, e = op.Exec(ctx, "INSERT INTO app.access_overrides(account_id,action,room_id,allowed,expires_at) VALUES($1,'room.enter',$2,false,clock_timestamp()+interval '1 hour')", a, room); e != nil {
			t.Fatal(e)
		}
		_, e = post(r1, a, access.ID(), "entry denied")
		expect(e, apperror.Forbidden)
		if _, e = op.Exec(ctx, "DELETE FROM app.access_overrides WHERE account_id=$1", a); e != nil {
			t.Fatal(e)
		}
	})
	t.Run("exact sequence and current account state", func(t *testing.T) {
		if _, e = op.Exec(ctx, "INSERT INTO app.live_comment_streams(room_id,session_id,revision) VALUES($1,$2,9007199254740992) ON CONFLICT(room_id) DO UPDATE SET revision=9007199254740992", room, session); e != nil {
			t.Fatal(e)
		}
		ev, e := post(r1, a, access.ID(), "exact sequence")
		if e != nil || ev.Sequence != "9007199254740993" {
			t.Fatal("int64 sequence precision")
		}
		if _, e = op.Exec(ctx, "UPDATE app.identity_accounts SET status='restricted' WHERE id=$1", a); e != nil {
			t.Fatal(e)
		}
		_, e = post(r2, a, access.ID(), "restricted")
		expect(e, apperror.Unauthenticated)
		if _, e = op.Exec(ctx, "UPDATE app.identity_accounts SET status='active' WHERE id=$1", a); e != nil {
			t.Fatal(e)
		}
	})
	t.Run("durable provider retry and two-worker ordering", func(t *testing.T) {
		repo, e := deliverypg.New(p1, nil, delivery.UnavailableStore{}, config.DeliveryConfig{DatabaseTimeout: 30 * time.Second})
		if e != nil {
			t.Fatal(e)
		}
		other, e := deliverypg.New(p2, nil, delivery.UnavailableStore{}, config.DeliveryConfig{DatabaseTimeout: 30 * time.Second})
		if e != nil {
			t.Fatal(e)
		}
		var privateID string
		if e = op.QueryRow(ctx, "SELECT id FROM app.live_comment_events WHERE room_id=$1 AND kind='comment.muted' ORDER BY sequence LIMIT 1", room).Scan(&privateID); e != nil {
			t.Fatal("private event fixture")
		}
		if _, e = op.Exec(ctx, "INSERT INTO app.delivery_outbox(id,topic,aggregate_id,payload) VALUES($1,'room_comment',$1,jsonb_build_object('event_id',$1::text))", privateID); e != nil {
			t.Fatal("private outbox fixture")
		}
		provider := &commentProvider{fail: true}
		d1, d2 := &deliverypg.Dispatcher{Repo: repo, Rooms: provider}, &deliverypg.Dispatcher{Repo: other, Rooms: provider}
		for i := 0; i < 20; i++ {
			worked, e := d1.Step(ctx, []string{"room_comment"})
			if e != nil || !worked {
				t.Fatal("claim failure")
			}
			provider.mu.Lock()
			failed := !provider.fail
			provider.mu.Unlock()
			if failed {
				break
			}
		}
		if worked, e := d2.Step(ctx, []string{"room_comment"}); e != nil || worked {
			t.Fatal("later event overtook backoff predecessor")
		}
		if _, e = op.Exec(ctx, "UPDATE app.delivery_outbox SET available_at=clock_timestamp() WHERE topic='room_comment' AND aggregate_id IN(SELECT id FROM app.live_comment_events WHERE room_id=$1) AND state='pending'", room); e != nil {
			t.Fatal(e)
		}
		for i := 0; i < 25; i++ {
			var wg sync.WaitGroup
			errs := make(chan error, 2)
			for _, d := range []*deliverypg.Dispatcher{d1, d2} {
				wg.Go(func() { _, e := d.Step(ctx, []string{"room_comment"}); errs <- e })
			}
			wg.Wait()
			close(errs)
			for e := range errs {
				if e != nil {
					t.Fatal("worker failed")
				}
			}
			var remaining int
			if e = op.QueryRow(ctx, "SELECT count(*) FROM app.delivery_outbox WHERE topic='room_comment' AND aggregate_id IN(SELECT id FROM app.live_comment_events WHERE room_id=$1) AND state IN('pending','running')", room).Scan(&remaining); e != nil {
				t.Fatal(e)
			}
			if remaining == 0 {
				break
			}
			if i == 24 {
				t.Fatal("outbox not drained")
			}
		}
		provider.mu.Lock()
		defer provider.mu.Unlock()
		if len(provider.events) < 4 {
			t.Fatal("missing publications")
		}
		var prior int64
		seen := map[string]bool{}
		for _, ev := range provider.events {
			seq, e := strconv.ParseInt(ev.Sequence, 10, 64)
			if e != nil || seq <= prior || seen[ev.ID] || ev.SessionID != session || ev.Kind != "comment.created" && ev.Kind != "comment.deleted" {
				t.Fatal("event order/dedup/session mismatch")
			}
			prior = seq
			seen[ev.ID] = true
		}
	})
	if t.Failed() {
		return
	}
	t.Run("bounded retention through least-privilege helper", func(t *testing.T) {
		repo, e := deliverypg.New(p1, nil, delivery.UnavailableStore{}, config.DeliveryConfig{DatabaseTimeout: 30 * time.Second})
		if e != nil {
			t.Fatal(e)
		}
		d := &deliverypg.Dispatcher{Repo: repo}
		var target string
		if e = op.QueryRow(ctx, "SELECT id FROM app.live_room_comments WHERE room_id=$1 AND NOT deleted ORDER BY created_at DESC LIMIT 1", room).Scan(&target); e != nil {
			t.Fatal("retention target")
		}
		for _, sql := range []string{"UPDATE app.live_room_comments SET created_at=clock_timestamp()-interval '25 hours',updated_at=clock_timestamp()-interval '25 hours' WHERE id=$1", "UPDATE app.live_comment_events SET created_at=clock_timestamp()-interval '25 hours' WHERE id=$1", "UPDATE app.delivery_outbox SET created_at=clock_timestamp()-interval '25 hours' WHERE topic='room_comment' AND aggregate_id=$1", "UPDATE app.live_comment_commands SET created_at=clock_timestamp()-interval '25 hours' WHERE result->>'event_id'=$1"} {
			if _, e = op.Exec(ctx, sql, target); e != nil {
				t.Fatal("retention fixture")
			}
		}
		if e = d.Maintenance(ctx); e != nil {
			t.Fatal("bounded maintenance")
		}
		var n int
		if e = op.QueryRow(ctx, "SELECT (SELECT count(*) FROM app.live_room_comments WHERE id=$1)+(SELECT count(*) FROM app.delivery_outbox WHERE aggregate_id=$1 AND topic='room_comment')+(SELECT count(*) FROM app.live_comment_events WHERE id=$1)", target).Scan(&n); e != nil || n != 0 {
			t.Fatal("expired comment retention")
		}
	})
	if t.Failed() {
		return
	}
	t.Log("PASS synthetic two-instance comments, dedicated permissions/revocation/protected owner, independent mic mute, Unicode/idempotency/quotas, current PNG/GIF/SVGA styles, tombstone history and ordered fenced outbox retry; no financial writes or real provider")
}

func commentFailure(e error) string {
	var pg *pgconn.PgError
	if errors.As(e, &pg) {
		return fmt.Sprintf("SQLSTATE_%s %s", pg.Code, pg.Message)
	}
	if errors.Is(e, context.DeadlineExceeded) {
		return "DEADLINE"
	}
	return fmt.Sprintf("%T", e)
}
