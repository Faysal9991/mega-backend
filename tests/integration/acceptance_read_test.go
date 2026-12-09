//go:build integration

package integration_test

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	deliverypg "github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	livepg "github.com/Faysal9991/mega-backend/internal/modules/live/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"os"
	"strings"
	"testing"
	"time"
)

// Exercises the previously panicking public repository boundary, not a type-cast imitation.
func TestIntegrationAcceptanceEffectRead(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("isolated acknowledgement required")
	}
	load := func(prefix, role string) config.DatabaseConfig {
		c, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv(prefix + k) }, config.Test)
		if e != nil || c.Name != "biho_live_test" || c.User != role {
			t.Fatal("isolated settings")
		}
		c.MaxConns = 2
		return c
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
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
	var version int64
	if op.QueryRow(ctx, "SELECT current_database(),current_user,(SELECT max(version_id) FROM migration.goose_db_version WHERE is_applied)").Scan(&db, &role, &version) != nil || db != "biho_live_test" || role != "biho_live_test_migrator" || version != 27 {
		t.Fatal("actual isolated identity/migration27 required")
	}
	before := messengerFinancialReceipt(t, ctx, op)
	actor, installation, userSession, room, session := access.ID(), access.ID(), access.ID(), access.ID(), access.ID()
	credentials := access.Credentials{Access: strings.Repeat("p", 11) + access.ID(), Installation: installation}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		b := &pgx.Batch{}
		b.Queue("DELETE FROM app.live_members WHERE room_id=$1", room)
		b.Queue("DELETE FROM app.live_rooms WHERE id=$1 AND owner_id=$2", room, actor)
		b.Queue("DELETE FROM app.live_global_bans WHERE account_id=$1", actor)
		b.Queue("DELETE FROM app.identity_sessions WHERE account_id=$1", actor)
		b.Queue("DELETE FROM app.identity_accounts WHERE id=$1", actor)
		b.Queue("DELETE FROM app.identity_installations WHERE id=$1", installation)
		b.Queue("DELETE FROM app.identity_rate_limits WHERE scope_hash=$1", identity.Digest("profiles-access:"+actor))
		if e := op.SendBatch(clean, b).Close(); e != nil {
			t.Error("exact read fixture cleanup", e)
		}
	}()
	b := &pgx.Batch{}
	b.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", actor)
	b.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic acceptance','')", actor)
	b.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", installation)
	b.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", userSession, actor, installation, identity.Digest(credentials.Access))
	b.Queue("INSERT INTO app.live_rooms(id,session_id,owner_id,kind,title,state,capacity,seats) VALUES($1,$2,$3,'audio','Synthetic acceptance','open',4,0)", room, session, actor)
	b.Queue("INSERT INTO app.live_members(room_id,account_id,role,state) VALUES($1,$2,'host','active')", room, actor)
	if e = op.SendBatch(ctx, b).Close(); e != nil {
		t.Fatal(e)
	}
	pool, e := acceptancePool(t, ctx, load("TEST_", "biho_live_test_app"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	l, e := livepg.New(pool, live.Limits{DatabaseTimeout: 30 * time.Second, Capacity: 100, Seats: 12, TokenTTL: time.Minute, ProviderTimeout: time.Second, EventAge: 24 * time.Hour})
	if e != nil {
		t.Fatal(e)
	}
	repo, e := deliverypg.New(pool, l, nil, config.DeliveryConfig{DatabaseTimeout: 30 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	rows, e := repo.ActiveEffects(ctx, credentials, room, session, 0)
	if e != nil || len(rows) != 0 {
		t.Fatalf("authorized empty replay: %v", e)
	}
	_, e = repo.ActiveEffects(ctx, credentials, room, access.ID(), 0)
	if e == nil || apperror.Public(e).Code() != apperror.Conflict {
		t.Fatal("stale room session not rejected", e)
	}
	if _, e = op.Exec(ctx, "INSERT INTO app.live_global_bans(account_id,active) VALUES($1,true)", actor); e != nil {
		t.Fatal(e)
	}
	_, e = repo.ActiveEffects(ctx, credentials, room, session, 0)
	if e == nil || apperror.Public(e).Code() != apperror.Forbidden {
		t.Fatal("global ban not enforced", e)
	}
	if before != messengerFinancialReceipt(t, ctx, op) {
		t.Fatal("financial fingerprints changed")
	}
	t.Log("PASS shared authorized effect read/no panic/current session/global ban; migration27/exact identities and14 financial fingerprints unchanged")
}
