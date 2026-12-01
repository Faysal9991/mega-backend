//go:build integration

package postgres

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/profiles"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
)

func TestIntegrationSharedAuthorization(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("isolated acknowledgment required")
	}
	load := func(prefix, role string) config.DatabaseConfig {
		t.Helper()
		v, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv(prefix + k) }, config.Test)
		if e != nil || v.Name != "biho_live_test" || v.User != role {
			t.Fatal("isolated roles/config required")
		}
		v.MaxConns = 3
		return v
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	cfg := load("TEST_", "biho_live_test_app")
	mc := load("TEST_MIGRATION_", "biho_live_test_migrator")
	cc, e := platform.ConnectionConfig(mc)
	if e != nil {
		t.Fatal(e)
	}
	observer, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("observer unavailable")
	}
	defer observer.Close(context.Background())
	var db, role string
	if e = observer.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role); e != nil || db != mc.Name || role != mc.User {
		t.Fatal("target guard")
	}
	var owners int
	if e = observer.QueryRow(ctx, "SELECT count(*) FROM app.access_owners").Scan(&owners); e != nil || owners != 0 {
		t.Fatal("fixture never replaces existing authority")
	}
	p1, e := platform.Open(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer p1.Close()
	p2, e := platform.Open(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer p2.Close()
	r1, _ := New(p1)
	r2, _ := New(p2)
	s1, _ := access.New(r1)
	ids := []string{access.ID(), access.ID(), access.ID()}
	root, a, b := ids[0], ids[1], ids[2]
	roleID := access.ID()
	creds := map[string]access.Credentials{}
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		hashes := []string{}
		for _, id := range ids {
			hashes = append(hashes, identity.Digest("profiles-access:"+id))
		}
		statements := []string{"DELETE FROM app.access_audit WHERE actor=ANY($1::text[])", "DELETE FROM app.live_global_bans WHERE account_id=ANY($1::text[])", "DELETE FROM app.access_assignments WHERE account_id=ANY($1::text[])", "DELETE FROM app.access_role_permissions WHERE role_id=$2", "DELETE FROM app.access_roles WHERE id=$2", "DELETE FROM app.access_owners WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_sessions WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])", "DELETE FROM app.identity_installations WHERE id=ANY($1::text[])", "DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($3::text[])"}
		for _, sql := range statements {
			if _, e := observer.Exec(cleanup, "WITH fixture AS(SELECT $1::text[],$2::text,$3::text[]) "+sql, ids, roleID, hashes); e != nil {
				t.Error("exact fixture cleanup", e)
				return
			}
		}
	}()
	batch := &pgx.Batch{}
	for _, id := range ids {
		c := access.Credentials{Access: strings.Repeat("x", 11) + id, Installation: id}
		creds[id] = c
		batch.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		batch.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic shared authorization','')", id)
		batch.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", id)
		batch.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$1,$1,$2,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", id, identity.Digest(c.Access))
	}
	batch.Queue("INSERT INTO app.access_owners(account_id) VALUES($1)", root)
	batch.Queue("INSERT INTO app.access_roles(id,name) VALUES($1,$1)", roleID)
	for _, permission := range []string{access.UsersRead, "room.participant.mute", "live.participant.global_ban"} {
		batch.Queue("INSERT INTO app.access_role_permissions(role_id,permission) VALUES($1,$2)", roleID, permission)
	}
	for _, id := range []string{a, b} {
		batch.Queue("INSERT INTO app.access_assignments(account_id,role_id) VALUES($1,$2)", id, roleID)
	}
	results := observer.SendBatch(ctx, batch)
	for range batch.Len() {
		if _, e = results.Exec(); e != nil {
			results.Close()
			t.Fatal("fixture setup", e)
		}
	}
	if e = results.Close(); e != nil {
		t.Fatal(e)
	}
	// Poll actual server lock state, never infer ordering from an arbitrary sleep.
	waiters := func(n int) {
		t.Helper()
		probe, done := context.WithTimeout(ctx, 15*time.Second)
		defer done()
		for {
			var count int
			e := observer.QueryRow(probe, "SELECT count(*) FROM pg_locks WHERE locktype='advisory' AND classid=0 AND objid=772341909 AND objsubid=1 AND NOT granted AND database=(SELECT oid FROM pg_database WHERE datname=current_database())").Scan(&count)
			if e != nil {
				t.Fatal("waiter observation", e)
			}
			if count >= n {
				return
			}
		}
	}
	await := func(ch <-chan error) {
		t.Helper()
		select {
		case e := <-ch:
			if e != nil {
				t.Fatal(e)
			}
		case <-ctx.Done():
			t.Fatal("bounded transaction did not finish")
		}
	}
	entered := func(ch <-chan struct{}) {
		t.Helper()
		select {
		case <-ch:
		case <-ctx.Done():
			t.Fatal("read did not enter")
		}
	}
	hold := func(r *Repository, c access.Credentials, shared bool) (chan struct{}, chan struct{}, chan error) {
		start, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
		if shared {
			go func() {
				done <- r.WithinRead(ctx, c, "", false, "", func(u access.ReadUnit) error {
					if _, ok := u.(access.Unit); ok {
						return errors.New("read view exposes mutation interface")
					}
					close(start)
					select {
					case <-release:
						return nil
					case <-ctx.Done():
						return ctx.Err()
					}
				})
			}()
		} else {
			go func() {
				done <- r.Within(ctx, c, "", false, "", func(access.Unit) error {
					close(start)
					select {
					case <-release:
						return nil
					case <-ctx.Done():
						return ctx.Err()
					}
				})
			}()
		}
		return start, release, done
	}
	t.Run("shared overlap same actor two pools and no upgrade", func(t *testing.T) {
		start, release, done := hold(r1, creds[a], true)
		defer func() {
			select {
			case <-release:
			default:
				close(release)
			}
		}()
		entered(start)
		e := r2.read(ctx, creds[a], "", false, "", func(u *unit) error {
			var shared, exclusive int
			var isolation string
			if e := u.transaction.QueryRow(ctx, "SELECT count(*) FILTER(WHERE mode='ShareLock')::int,count(*) FILTER(WHERE mode='ExclusiveLock')::int FROM pg_locks WHERE pid=pg_backend_pid() AND locktype='advisory' AND classid=0 AND objid=772341909 AND granted").Scan(&shared, &exclusive); e != nil {
				return e
			}
			if shared != 1 || exclusive != 0 {
				return errors.New("unexpected read advisory mode")
			}
			if e := u.transaction.QueryRow(ctx, "SHOW transaction_isolation").Scan(&isolation); e != nil {
				return e
			}
			if isolation != "read committed" {
				return errors.New("stale snapshot isolation")
			}
			if e := u.Audit(ctx, access.Audit{Actor: a, Target: a, Action: "read_forbidden", Reason: "Synthetic read-only guard", Correlation: access.ID()}); apperror.Public(e).Code() != apperror.Forbidden {
				return errors.New("read audit write accepted")
			}
			if e := u.Assign(ctx, b, []string{}); apperror.Public(e).Code() != apperror.Forbidden {
				return errors.New("read mutation accepted")
			}
			name := "Unexpected write"
			if _, e := u.UpdateProfile(ctx, a, profiles.Patch{DisplayName: &name}); apperror.Public(e).Code() != apperror.Forbidden {
				return errors.New("read profile write accepted")
			}
			if !u.effective.Allows(access.UsersRead) {
				return errors.New("missing current grant")
			}
			return nil
		})
		if e != nil {
			t.Fatal(e)
		}
		// release before joining (the defer is only failure cleanup).
		close(release)
		await(done)
	})
	t.Run("queued exclusive revocation precedes later read", func(t *testing.T) {
		start, release, done := hold(r1, creds[a], true)
		entered(start)
		defer func() {
			select {
			case <-release:
			default:
				close(release)
			}
		}()
		writer := make(chan error, 1)
		go func() {
			writer <- s1.Assign(ctx, creds[root], b, []string{}, "Synthetic revoke behind reader", access.ID())
		}()
		waiters(1)
		later := make(chan error, 1)
		go func() {
			later <- r2.WithinRead(ctx, creds[b], access.UsersRead, false, "", func(access.ReadUnit) error { return errors.New("revoked read callback entered") })
		}()
		waiters(2)
		close(release)
		await(done)
		await(writer)
		if e := <-later; apperror.Public(e).Code() != apperror.Forbidden {
			t.Fatal("revoked permission not current", e)
		}
		if e := s1.Assign(ctx, creds[root], b, []string{roleID}, "Synthetic restore role", access.ID()); e != nil {
			t.Fatal(e)
		}
	})
	t.Run("global live ban orders reads and reinstates current powers", func(t *testing.T) {
		start, release, done := hold(r1, creds[a], true)
		entered(start)
		defer func() {
			select {
			case <-release:
			default:
				close(release)
			}
		}()
		set := func(active bool) error {
			return r2.Within(ctx, creds[root], "", true, b, func(view access.Unit) error {
				u := view.(*unit)
				if _, e := u.transaction.Exec(ctx, "INSERT INTO app.live_global_bans(account_id,active) VALUES($1,$2) ON CONFLICT(account_id) DO UPDATE SET active=EXCLUDED.active", b, active); e != nil {
					return e
				}
				return u.Audit(ctx, access.Audit{Actor: root, Target: b, Action: "shared_test.ban", Reason: "Synthetic lock ordering", Correlation: access.ID(), Fields: []string{"global_live_banned"}})
			})
		}
		writer := make(chan error, 1)
		go func() { writer <- set(true) }()
		waiters(1)
		later := make(chan error, 1)
		go func() {
			later <- r1.WithinRead(ctx, creds[b], "room.participant.mute", false, "", func(access.ReadUnit) error { return errors.New("banned read callback entered") })
		}()
		waiters(2)
		close(release)
		await(done)
		await(writer)
		if e := <-later; apperror.Public(e).Code() != apperror.Forbidden {
			t.Fatal("banned grant retained", e)
		}
		if e := set(false); e != nil {
			t.Fatal(e)
		}
		powers, e := r2.Powers(ctx, creds[b], "")
		if e != nil || !powers.Allows("room.participant.mute") {
			t.Fatal("restored grant missing", e)
		}
	})
	t.Run("cancel queued reader rollback and no leaked lock", func(t *testing.T) {
		start, release, done := hold(r1, creds[root], false)
		entered(start)
		defer func() {
			select {
			case <-release:
			default:
				close(release)
			}
		}()
		canceled, stop := context.WithCancel(ctx)
		defer stop()
		reader := make(chan error, 1)
		go func() {
			reader <- r2.WithinRead(canceled, creds[b], "", false, "", func(access.ReadUnit) error { return errors.New("canceled callback entered") })
		}()
		waiters(1)
		stop()
		if e := <-reader; !errors.Is(e, context.Canceled) {
			t.Fatal("cancellation not preserved", e)
		}
		close(release)
		await(done)
		sentinel := errors.New("synthetic read rollback")
		e := r2.WithinRead(ctx, creds[b], "", false, "", func(access.ReadUnit) error { return sentinel })
		if !errors.Is(e, sentinel) {
			t.Fatal("rollback error not preserved", e)
		}
		if _, e := s1.Profile(ctx, creds[b], ""); e != nil {
			t.Fatal("lock leaked after rollback", e)
		}
		var audits int
		if e := observer.QueryRow(ctx, "SELECT count(*) FROM app.access_audit WHERE actor=$1 AND action='shared_test.ban'", root).Scan(&audits); e != nil || audits != 2 {
			t.Fatal("writer audits not atomic", e)
		}
	})
}
