//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/agency"
	agencypg "github.com/Faysal9991/mega-backend/internal/modules/agency/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/live/postgres/livesql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/requestmeta"
	"github.com/jackc/pgx/v5"
)

type safetyProvider struct {
	controlledProvider
	removed      []string
	snapshotFail bool
}

func (p *safetyProvider) Participant(ctx context.Context, r live.Room, m live.Member) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if m.State != "active" {
		p.removed = append(p.removed, m.AccountID)
	}
	return ctx.Err()
}
func (p *safetyProvider) Snapshot(ctx context.Context, r live.Room) (live.Snapshot, error) {
	if p.snapshotFail {
		return live.Snapshot{}, errors.New("controlled provider outage")
	}
	snapshot, e := p.controlledProvider.Snapshot(ctx, r)
	// Controlled complete evidence stream; the stock adapter does not attest.
	snapshot.MediaContinuityVerified = true
	return snapshot, e
}
func TestIntegrationRoomLockMedia(t *testing.T) {
	app := isolated(t, "TEST_", "biho_live_test_app")
	mc := isolated(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	cc, e := platform.ConnectionConfig(mc)
	if e != nil {
		t.Fatal(e)
	}
	op, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("isolated operator unavailable")
	}
	defer op.Close(context.Background())
	var db, user string
	if e := op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &user); e != nil || db != mc.Name || user != mc.User {
		t.Fatal("actual isolated identity guard")
	}
	// Upgrade only: never reset or discard pre-existing test data.
	migrator, e := platform.NewMigrator(mc)
	if e != nil {
		t.Fatal(e)
	}
	if e := migrator.Up(ctx); e != nil {
		t.Fatal(e)
	}
	version, e := migrator.Version(ctx)
	if e != nil || version != 18 {
		t.Fatal("migration16", e)
	}
	if e := migrator.Close(); e != nil {
		t.Fatal(e)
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
	limits := live.Limits{DatabaseTimeout: 30 * time.Second, Capacity: 20, Seats: 5, TokenTTL: time.Minute, ProviderTimeout: time.Second, EventAge: 24 * time.Hour, Compatibility: live.Compatibility{AudioHostAudio: true, VideoHostVideo: true}}
	r1, e := New(p1, limits)
	if e != nil {
		t.Fatal(e)
	}
	r2, e := New(p2, limits)
	if e != nil {
		t.Fatal(e)
	}
	if e := r1.Ready(ctx); e != nil {
		t.Fatal(e)
	}
	ids := []string{access.ID(), access.ID(), access.ID(), access.ID(), access.ID(), access.ID(), access.ID()}
	admin, owner, guest, audio, video, agencyOwner, moderator := ids[0], ids[1], ids[2], ids[3], ids[4], ids[5], ids[6]
	roles := []string{access.ID(), access.ID()}
	creds := map[string]access.Credentials{}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 60*time.Second)
		defer done()
		statements := []string{
			"DELETE FROM app.live_media_intervals WHERE participant_sid IN(SELECT participant_sid FROM app.live_presence WHERE account_id=ANY($1::text[]))",
			"DELETE FROM app.live_media_observations WHERE participant_sid IN(SELECT participant_sid FROM app.live_presence WHERE account_id=ANY($1::text[]))",
			"DELETE FROM app.live_lock_admissions WHERE room_id IN(SELECT id FROM app.live_rooms WHERE owner_id=ANY($1::text[]))",
			"DELETE FROM app.live_commands WHERE actor_id=ANY($1::text[])", "DELETE FROM app.live_policies WHERE actor_id=ANY($1::text[])",
			"DELETE FROM app.live_events WHERE room_id IN(SELECT id FROM app.live_rooms WHERE owner_id=ANY($1::text[]))",
			"DELETE FROM app.live_presence WHERE account_id=ANY($1::text[])",
			"DELETE FROM app.live_operations WHERE room_id IN(SELECT id FROM app.live_rooms WHERE owner_id=ANY($1::text[]))",
			"DELETE FROM app.live_members WHERE room_id IN(SELECT id FROM app.live_rooms WHERE owner_id=ANY($1::text[]))",
			"DELETE FROM app.live_rooms WHERE owner_id=ANY($1::text[])",
			"DELETE FROM app.agency_activity_contexts WHERE account_id=ANY($1::text[]) OR agency_id=ANY($1::text[])",
			"DELETE FROM app.agency_host_associations WHERE account_id=ANY($1::text[])", "DELETE FROM app.agencies WHERE id=ANY($1::text[])",
			"DELETE FROM app.access_overrides WHERE account_id=ANY($1::text[])", "DELETE FROM app.access_audit WHERE actor=ANY($1::text[])",
			"DELETE FROM app.access_assignments WHERE account_id=ANY($1::text[])",
			"DELETE FROM app.access_role_permissions WHERE role_id=ANY($2::text[])", "DELETE FROM app.access_roles WHERE id=ANY($2::text[])",
			"DELETE FROM app.identity_sessions WHERE account_id=ANY($1::text[])", "DELETE FROM app.profiles WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])", "DELETE FROM app.identity_installations WHERE id=ANY($1::text[])",
		}
		for i, s := range statements {
			if _, e := op.Exec(clean, "WITH fixture AS(SELECT $1::text[],$2::text[]) "+s, ids, roles); e != nil {
				t.Errorf("tracked cleanup %d: %v", i, e)
				return
			}
		}
		hashes := []string{}
		for _, id := range ids {
			hashes = append(hashes, identity.Digest("profiles-access:"+id))
		}
		if _, e := op.Exec(clean, "DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($1::text[])", hashes); e != nil {
			t.Error("rate fixture cleanup", e)
		}
	}()
	batch := &pgx.Batch{}
	for _, id := range ids {
		c := access.Credentials{Access: strings.Repeat("x", 11) + id, Installation: id}
		creds[id] = c
		batch.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		batch.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic room safety','')", id)
		batch.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", id)
		batch.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$1,$1,$2,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", id, identity.Digest(c.Access))
	}
	batch.Queue("INSERT INTO app.agencies(id,name,status) VALUES($1,'Synthetic media agency','active')", agencyOwner)
	for i, actor := range []string{admin, moderator} {
		batch.Queue("INSERT INTO app.access_roles(id,name) VALUES($1,$1)", roles[i])
		batch.Queue("INSERT INTO app.access_assignments(account_id,role_id) VALUES($1,$2)", actor, roles[i])
		powers := []string{live.PolicyManage, live.RoomModerate, live.ActivityRead}
		if i == 1 {
			powers = []string{"room.lock", "room.unlock", "room.join.hidden", "room.enter.private"}
		}
		for _, power := range powers {
			batch.Queue("INSERT INTO app.access_role_permissions(role_id,permission) VALUES($1,$2)", roles[i], power)
		}
	}
	results := op.SendBatch(ctx, batch)
	if e := results.Close(); e != nil {
		t.Fatal(e)
	}
	tx, e := op.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	for i, actor := range []string{audio, video} {
		classification := agency.AudioHost
		if i == 1 {
			classification = agency.VideoHost
		}
		if e := agencypg.Bind(tx).InsertNow(ctx, access.ID(), actor, agencyOwner, classification); e != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(e)
		}
	}
	if e := tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	command := func(kind, id string) live.Command {
		return live.Command{Kind: kind, ID: id, Key: access.ID(), Reason: "Synthetic room safety policy"}
	}
	exec := func(actor string, c live.Command) live.Result {
		t.Helper()
		v, e := r1.Execute(ctx, creds[actor], c)
		if e != nil {
			t.Fatal(c.Kind, e)
		}
		return v
	}
	expect := func(e error, code apperror.Code) {
		t.Helper()
		if e == nil || apperror.Public(e).Code() != code {
			t.Fatalf("wanted %s got %v", code, e)
		}
	}
	provider := &safetyProvider{}
	drain := func(id string) {
		t.Helper()
		for range 30 {
			pending, e := livesql.New(p1).Pending(ctx, id)
			if e != nil {
				t.Fatal(e)
			}
			if !pending {
				return
			}
			if e := r1.Flush(ctx, id, provider); e != nil && apperror.Public(e).Code() != apperror.ServiceUnavailable {
				t.Fatal(e)
			}
		}
		t.Fatal("provider backlog")
	}
	create := func(actor, kind string) live.Room {
		c := command("room.create", "")
		c.Status = kind
		c.Name = "Synthetic safety room"
		c.Capacity = 10
		if kind == "audio" {
			c.Seats = 3
		}
		out := exec(actor, c)
		drain(out.RoomID)
		return decode[live.Room](t, out.Data)
	}
	normal := create(owner, "audio")
	_ = create(guest, "video")
	aroom := create(audio, "audio")
	vroom := create(video, "video")
	if _, e := livesql.New(p1).Association(ctx, owner); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("ordinary room created agency classification")
	}
	ingest := func(actor, sid string, room live.Room) {
		t.Helper()
		if e := r1.Ingest(ctx, live.Event{ID: access.ID(), Type: "participant_joined", SessionID: room.SessionID, RoomSID: "RM_" + room.ID, AccountID: actor, ParticipantSID: sid, At: time.Now().UTC()}); e != nil {
			t.Fatal(e)
		}
	}
	sidOwner, sidGuest := "PA_"+owner, "PA_"+guest
	ingest(owner, sidOwner, normal)
	join := command("room.join", normal.ID)
	exec(guest, join)
	ingest(guest, sidGuest, normal)
	drain(normal.ID)
	if _, e := r1.Grant(ctx, creds[guest], normal.ID); e != nil {
		t.Fatal("pre-lock grant", e)
	}
	t.Run("lock authorization and stale admission", func(t *testing.T) {
		_, e := r1.Execute(ctx, creds[guest], command("room.lock", normal.ID))
		expect(e, apperror.Forbidden)
		for _, v := range []struct {
			actor string
			room  live.Room
		}{{audio, aroom}, {video, vroom}} {
			_, e := r1.Execute(ctx, creds[v.actor], command("room.lock", v.room.ID))
			expect(e, apperror.Forbidden)
		}
		lockCtx := requestmeta.WithID(ctx, "lock-media-request")
		lock := command("room.lock", normal.ID)
		if _, e := r1.Execute(lockCtx, creds[owner], lock); e != nil {
			t.Fatal(e)
		}
		row, e := livesql.New(p2).Room(ctx, normal.ID)
		if e != nil || !row.Locked || row.LockActorID.String != owner || row.LockRevision != 1 {
			t.Fatal("durable lock state", e)
		}
		var correlation string
		if e := op.QueryRow(ctx, "SELECT correlation FROM app.access_audit WHERE actor=$1 AND target=$2 AND action='room.lock'", owner, normal.ID).Scan(&correlation); e != nil || correlation != "lock-media-request" {
			t.Fatal("durable correlation", e)
		}
		for _, sid := range []string{sidOwner, sidGuest} {
			p, e := livesql.New(p1).Presence(ctx, sid)
			if e != nil || p.EndedAt.Valid {
				t.Fatal("lock disconnected existing participant", e)
			}
		}
		_, e = r2.Grant(ctx, creds[guest], normal.ID)
		expect(e, apperror.Forbidden)
		_, e = r2.Execute(ctx, creds[agencyOwner], command("room.join", normal.ID))
		expect(e, apperror.Forbidden)
		// A previously issued token can still reach a self-hosted SFU; signed join
		// evidence must queue physical removal, including active business members.
		ingest(guest, "PA_stale_"+guest, normal)
		drain(normal.ID)
		if len(provider.removed) == 0 || provider.removed[len(provider.removed)-1] != guest {
			t.Fatal("stale connection not removed")
		}
		hidden := command("room.join", normal.ID)
		hidden.Hidden = true
		exec(moderator, hidden)
		drain(normal.ID)
		g, e := r2.Grant(ctx, creds[moderator], normal.ID)
		if e != nil || !g.Member.Hidden {
			t.Fatal("global moderator hidden entry", e)
		}
		failed := *r1
		failed.guard = auditFailGuard{r1.guard}
		_, e = failed.Execute(ctx, creds[owner], command("room.unlock", normal.ID))
		expect(e, apperror.ServiceUnavailable)
		row, _ = livesql.New(p1).Room(ctx, normal.ID)
		if !row.Locked || row.LockRevision != 1 {
			t.Fatal("audit rollback failed")
		}
		exec(owner, command("room.unlock", normal.ID))
	})
	t.Run("agency restriction dominates direct grants", func(t *testing.T) {
		if access.PackagePower("room.lock") || access.PackagePower("room.unlock") {
			t.Fatal("purchasable lock bypass")
		}
		if _, e := op.Exec(ctx, "INSERT INTO app.access_overrides(account_id,action,allowed,expires_at) VALUES($1,'room.lock',true,clock_timestamp()+interval '1 hour')", audio); e != nil {
			t.Fatal(e)
		}
		_, e := r2.Execute(ctx, creds[audio], command("room.lock", aroom.ID))
		expect(e, apperror.Forbidden)
		current, e := livesql.New(p1).LatestLivePolicy(ctx)
		previous := ""
		if e == nil {
			previous = current.ID
		} else if !errors.Is(e, pgx.ErrNoRows) {
			t.Fatal(e)
		}
		safety := live.DefaultSafety()
		safety.Lock.AgencyHost = true
		safety.Audio.GraceSeconds = 0
		c := command("policy.publish", "")
		c.Policy = &live.Policy{PreviousID: previous, Capacity: 20, Seats: 5, Compatibility: limits.Compatibility, Safety: &safety}
		policy := decode[live.Policy](t, exec(admin, c).Data)
		exec(audio, command("room.lock", aroom.ID))
		exec(audio, command("room.unlock", aroom.ID))
		c.Key = access.ID()
		_, e = r2.Execute(ctx, creds[admin], c)
		expect(e, apperror.Conflict)
		// Publishing invalidates the old accounting; fresh connection evidence is required.
		_ = policy
	})
	t.Run("media pause grace recovery and signed disorder", func(t *testing.T) {
		sid := "PA_media_" + audio
		ingest(audio, sid, aroom)
		drain(aroom.ID)
		provider.people = []live.Participant{{Identity: audio, SID: sid, Tracks: []live.Track{{ID: "TR_mic", Source: "microphone", Muted: true}}}}
		if e := r1.ObserveRoom(ctx, aroom.ID, provider); e != nil {
			t.Fatal(e)
		}
		obs, e := livesql.New(p1).LastMediaObservation(ctx, sid)
		if e != nil || !obs.Enforced || !obs.ViolationSince.Valid || obs.Signature != "" {
			t.Fatal("zero-grace warning", e)
		}
		sessions, e := r1.Sessions(ctx, audio, time.Now().Add(-time.Hour), time.Now())
		if e != nil || len(sessions) != 0 {
			t.Fatal("muted media credited", e)
		}
		provider.people[0].Tracks[0].Muted = false
		if e := r1.ObserveRoom(ctx, aroom.ID, provider); e != nil {
			t.Fatal(e)
		}
		recovery, e := livesql.New(p1).LastMediaObservation(ctx, sid)
		if e != nil || recovery.Signature != "attested|TR_mic" || recovery.ViolationSince.Valid {
			t.Fatal("verified recovery", e)
		}
		if e := r2.ObserveRoom(ctx, aroom.ID, provider); e != nil {
			t.Fatal(e)
		}
		sessions, e = r1.Sessions(ctx, audio, time.Now().Add(-time.Hour), time.Now())
		if e != nil || len(sessions) != 1 || !sessions[0].Start.Equal(recovery.ObservedAt.Time) {
			t.Fatal("corroborated recovery window", len(sessions), e)
		}
		interval := sessions[0]
		overlapID := access.ID()
		presence, e := livesql.New(p1).Presence(ctx, sid)
		if e != nil {
			t.Fatal(e)
		}
		if e := livesql.New(p1).RecordMediaInterval(ctx, livesql.RecordMediaIntervalParams{ID: overlapID, ParticipantSid: sid, AssociationID: presence.AssociationID.String, PolicyID: recovery.PolicyID, StartedAt: ts(interval.Start.Add(time.Microsecond)), EndedAt: ts(interval.End)}); e != nil {
			t.Fatal(e)
		}
		days, e := r1.DailyActivity(ctx, audio, []agency.ActivityWindow{{Date: interval.Start.Format("2006-01-02"), Start: interval.Start, End: interval.End}})
		if e != nil || len(days) != 1 || days[0].Duration != interval.End.Sub(interval.Start) {
			t.Fatal("daily union multiplied overlap", days, e)
		}
		revision, e := r1.ActivityRevision(ctx, audio)
		if e != nil {
			t.Fatal(e)
		}
		delayed := live.Event{ID: access.ID(), Type: "track_unpublished", SessionID: aroom.SessionID, RoomSID: "RM_" + aroom.ID, AccountID: audio, ParticipantSID: sid, At: interval.Start.Add(interval.End.Sub(interval.Start) / 2), Track: live.Track{ID: "TR_mic", Source: "microphone"}}
		if e := r1.Ingest(ctx, delayed); e != nil {
			t.Fatal(e)
		}
		if e := r2.Ingest(ctx, delayed); e != nil {
			t.Fatal("duplicate event", e)
		}
		sessions, e = r1.Sessions(ctx, audio, time.Now().Add(-time.Hour), time.Now())
		if e != nil || len(sessions) != 0 {
			t.Fatal("out-of-order event failed to veto uncertain window", e)
		}
		afterRevision, e := r1.ActivityRevision(ctx, audio)
		if e != nil || afterRevision <= revision {
			t.Fatal("late provider event did not invalidate financial evidence", e)
		}
		// Runtime cannot rewrite completed observations or interval evidence.
		if _, e := p1.Exec(ctx, "UPDATE app.live_media_observations SET signature='forged' WHERE participant_sid=$1", sid); e == nil {
			t.Fatal("runtime rewrote evidence")
		}
		provider.people[0].Tracks[0].Muted = true
		if e := r1.ObserveRoom(ctx, aroom.ID, provider); e != nil {
			t.Fatal(e)
		}
		var warnings int
		if e := op.QueryRow(ctx, "SELECT count(*) FROM app.access_audit WHERE actor=$1 AND action='live.media.warn'", audio).Scan(&warnings); e != nil || warnings != 2 {
			t.Fatal("durable interruption warnings", warnings, e)
		}
	})
	t.Run("camera enforcement reconnect and unknown snapshots", func(t *testing.T) {
		latest, e := livesql.New(p1).LatestLivePolicy(ctx)
		if e != nil {
			t.Fatal(e)
		}
		var policy live.Policy
		if e := json.Unmarshal(latest.Config, &policy); e != nil {
			t.Fatal(e)
		}
		policy.PreviousID = latest.ID
		policy.Safety.Video.GraceSeconds = 0
		policy.Safety.Video.Action = "remove_participant"
		c := command("policy.publish", "")
		c.Policy = &policy
		exec(admin, c)
		sid := "PA_camera_" + video
		ingest(video, sid, vroom)
		drain(vroom.ID)
		provider.people = []live.Participant{{Identity: video, SID: sid, Tracks: []live.Track{{ID: "TR_only_mic", Source: "microphone"}}}}
		if e := r1.ObserveRoom(ctx, vroom.ID, provider); e != nil {
			t.Fatal(e)
		}
		m, e := livesql.New(p2).Member(ctx, livesql.MemberParams{RoomID: vroom.ID, AccountID: video})
		if e != nil || m.State != "left" {
			t.Fatal("missing camera did not enforce session rule", e)
		}
		drain(vroom.ID)
		exec(video, command("room.join", vroom.ID))
		status, e := r1.Read(ctx, creds[video], live.Query{Kind: "media.status", ID: vroom.ID, Limit: 20})
		if e != nil || decode[live.MediaStatus](t, status.Data).State != "unverified" {
			t.Fatal("reconnect inherited a historical warning", e)
		}
		sid = "PA_camera_recovery_" + video
		ingest(video, sid, vroom)
		drain(vroom.ID)
		provider.people = []live.Participant{{Identity: video, SID: sid, Tracks: []live.Track{{ID: "TR_camera", Source: "camera"}}}}
		if e := r1.ObserveRoom(ctx, vroom.ID, provider); e != nil {
			t.Fatal(e)
		}
		provider.snapshotFail = true
		if e := r1.ObserveRoom(ctx, vroom.ID, provider); e == nil {
			t.Fatal("provider outage hidden")
		}
		provider.snapshotFail = false
		unknown, e := livesql.New(p1).LastMediaObservation(ctx, sid)
		if e != nil || unknown.Signature != "" || unknown.Enforced {
			t.Fatal("outage fabricated enforcement/evidence", e)
		}
		if e := r1.ObserveRoom(ctx, vroom.ID, provider); e != nil {
			t.Fatal(e)
		}
		sessions, e := r1.Sessions(ctx, video, time.Now().Add(-time.Hour), time.Now())
		if e != nil || len(sessions) != 0 {
			t.Fatal("outage window credited", e)
		}
		if e := r2.ObserveRoom(ctx, vroom.ID, provider); e != nil {
			t.Fatal(e)
		}
		sessions, e = r1.Sessions(ctx, video, time.Now().Add(-time.Hour), time.Now())
		if e != nil || len(sessions) != 1 {
			t.Fatal("camera reconnect failed to resume verified time", e)
		}
	})
	t.Run("ownership and agency transitions use current authority", func(t *testing.T) {
		latest, e := livesql.New(p1).LatestLivePolicy(ctx)
		if e != nil {
			t.Fatal(e)
		}
		var policy live.Policy
		if e := json.Unmarshal(latest.Config, &policy); e != nil {
			t.Fatal(e)
		}
		policy.PreviousID = latest.ID
		policy.Safety.Lock.AgencyHost = false
		policy.Safety.Lock.AgencyGrantBypass = false
		c := command("policy.publish", "")
		c.Policy = &policy
		exec(admin, c)
		exec(owner, command("room.lock", normal.ID))
		tx, e := op.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(772341909)"); e != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(e)
		}
		if e := agencypg.Bind(tx).InsertNow(ctx, access.ID(), owner, agencyOwner, agency.AudioHost); e != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(e)
		}
		if e := tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
		_, e = r2.Execute(ctx, creds[owner], command("room.unlock", normal.ID))
		expect(e, apperror.Forbidden)
		exec(moderator, command("room.unlock", normal.ID))
		exec(owner, command("host.leave", ""))
		exec(owner, command("room.lock", normal.ID))
		if _, e := op.Exec(ctx, "UPDATE app.live_rooms SET owner_id=$2 WHERE id=$1", normal.ID, agencyOwner); e != nil {
			t.Fatal(e)
		}
		_, e = r2.Execute(ctx, creds[owner], command("room.unlock", normal.ID))
		expect(e, apperror.Forbidden)
		exec(agencyOwner, command("room.unlock", normal.ID))
		if _, e := op.Exec(ctx, "UPDATE app.live_rooms SET owner_id=$2 WHERE id=$1", normal.ID, owner); e != nil {
			t.Fatal(e)
		}
	})
	t.Run("concurrent lock and join serialize across instances", func(t *testing.T) {
		var wg sync.WaitGroup
		errors := make(chan error, 2)
		wg.Go(func() { _, e := r1.Execute(ctx, creds[owner], command("room.lock", normal.ID)); errors <- e })
		wg.Go(func() { _, e := r2.Execute(ctx, creds[agencyOwner], command("room.join", normal.ID)); errors <- e })
		wg.Wait()
		for range 2 {
			e := <-errors
			if e != nil && apperror.Public(e).Code() != apperror.Forbidden {
				t.Fatal(e)
			}
		}
		if _, e := r2.Grant(ctx, creds[agencyOwner], normal.ID); e == nil {
			t.Fatal("locked token after concurrency")
		}
	})
}
