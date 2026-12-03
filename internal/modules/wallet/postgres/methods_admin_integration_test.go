//go:build integration

package postgres

import (
	"context"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	accesspg "github.com/Faysal9991/mega-backend/internal/modules/access/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/wallet"

	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"strings"
	"testing"
	"time"
)

type methodTraceGuard struct {
	FinancialGuard
	t *testing.T
}

func (g methodTraceGuard) Financial(ctx context.Context, c access.Credentials, p string, o bool, target string, fn func(context.Context, pgx.Tx, access.Unit) error) error {
	return g.FinancialGuard.Financial(ctx, c, p, o, target, func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		e := fn(ctx, tx, u)
		if e != nil {
			var pg *pgconn.PgError
			if errors.As(e, &pg) {
				g.t.Logf("new-method callback SQLSTATE=%s constraint=%s stage=%s category=%s", pg.Code, pg.ConstraintName, strings.Split(e.Error(), ":")[0], strings.Split(pg.Message, ":")[0])
			} else {
				g.t.Logf("new-method callback error class=%T", e)
			}
		}
		return e
	})
}
func TestIntegrationMethodAdminUpdates(t *testing.T) {
	app, admin := financeConfig(t, "TEST_", "biho_live_test_app"), financeConfig(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	ctx, done := context.WithTimeout(context.Background(), 90*time.Second)
	defer done()
	cc, e := platform.ConnectionConfig(admin)
	if e != nil {
		t.Fatal(e)
	}
	op, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("isolated operator")
	}
	defer op.Close(context.Background())
	var db, role string
	if op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != admin.Name || role != admin.User {
		t.Fatal("actual isolated guard")
	}
	pool, e := platform.Open(ctx, app)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	ids := []string{access.ID(), access.ID()}
	logo := access.ID()
	var roleID string
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 25*time.Second)
		defer done()
		tx, e := op.Begin(clean)
		if e != nil {
			t.Error("cleanup")
			return
		}
		defer tx.Rollback(clean)
		var methods []string
		if e = tx.QueryRow(clean, "SELECT coalesce(array_agg(DISTINCT method_id),'{}') FROM app.withdrawal_method_versions WHERE actor_id=ANY($1::text[])", ids).Scan(&methods); e != nil {
			t.Error("tracked methods")
			return
		}
		for _, q := range []string{"UPDATE app.withdrawal_methods SET current_version_id=NULL WHERE id=ANY($2::text[])", "DELETE FROM app.withdrawal_method_versions WHERE method_id=ANY($2::text[])", "DELETE FROM app.withdrawal_methods WHERE id=ANY($2::text[])", "DELETE FROM app.economy_commands WHERE actor_id=ANY($1::text[])", "DELETE FROM app.access_audit WHERE actor=ANY($1::text[])", "DELETE FROM app.access_assignments WHERE account_id=ANY($1::text[])", "DELETE FROM app.access_role_permissions WHERE role_id=$4", "DELETE FROM app.access_roles WHERE id=$4", "DELETE FROM app.access_owners WHERE account_id=ANY($1::text[])", "DELETE FROM app.delivery_assets WHERE id=$3", "DELETE FROM app.wallet_accounts WHERE owner_id=ANY($1::text[]) AND balance=0", "DELETE FROM app.identity_sessions WHERE account_id=ANY($1::text[])", "DELETE FROM app.profiles WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_google WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])", "DELETE FROM app.identity_installations WHERE id=ANY($1::text[])"} {
			if _, e = tx.Exec(clean, "WITH fixture AS(SELECT $1::text[],$2::text[],$3::text,$4::text) "+q, ids, methods, logo, roleID); e != nil {
				t.Error("tracked admin cleanup", e)
				return
			}
		}
		for _, id := range ids {
			if _, e = tx.Exec(clean, "DELETE FROM app.identity_rate_limits WHERE scope_hash=$1", identity.Digest("profiles-access:"+id)); e != nil {
				t.Error(e)
				return
			}
		}
		if e = tx.Commit(clean); e != nil {
			t.Error(e)
		}
	}()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := op.Exec(ctx, q, args...); e != nil {
			t.Fatal("synthetic admin setup", e)
		}
	}
	for _, id := range ids {
		exec("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		exec("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic method admin','')", id)
		exec("INSERT INTO app.identity_google(subject,account_id) VALUES($1,$1)", id)
		exec("INSERT INTO app.identity_installations(id) VALUES($1)", id)
		exec("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$1,$1,$2,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", id, identity.Digest(strings.Repeat("z", 11)+id))
	}
	tx, e := op.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range ids[:1] {
		if e = accesspg.Bootstrap(ctx, tx, id, "Synthetic method test owner", "methods-bootstrap"); e != nil {
			tx.Rollback(ctx)
			t.Fatal(e)
		}
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	exec("INSERT INTO app.delivery_assets(id,owner_id,target_id,purpose,object_key,declared_type,declared_size,checksum,state,approved_key,public_url,processing_profile,width,height) VALUES($1,$2,$2,'withdrawal_method_logo',$1,'image/png',1,'synthetic metadata','ready','synthetic-approved/'||$1,'https://media.example.invalid/'||$1||'.png','package-raster-v1',8,8)", logo, ids[0])
	repo, e := New(pool, nil)
	if e != nil {
		t.Fatal(e)
	}
	repo.guard = methodTraceGuard{repo.guard, t}
	service := wallet.New(repo)
	definition := wallet.WithdrawalMethod{Name: "Cross-admin method", Slug: "test_" + ids[0][:12], Logo: logo, Minimum: 1, Maximum: 10, Enabled: true, Fields: []wallet.ReceiverField{{Key: "account", Label: "Account", Type: "digits", Required: true, Min: 1, Max: 10}}}
	c := wallet.Command{Kind: "withdrawal_method", Key: access.ID(), Correlation: "method-create", Reason: "Synthetic cross-admin test", Method: &definition}
	a := access.Credentials{Access: strings.Repeat("z", 11) + ids[0], Installation: ids[0]}
	ar, e := accesspg.New(pool)
	if e != nil {
		t.Fatal(e)
	}
	staff, e := access.New(ar)
	if e != nil {
		t.Fatal(e)
	}
	r, e := staff.PutRole(ctx, a, "", "Method editor", []string{wallet.MethodsManage}, true, "Synthetic role", "method-role")
	if e != nil {
		t.Fatal(e)
	}
	roleID = r.ID
	if e = staff.Assign(ctx, a, ids[1], []string{roleID}, "Synthetic assignment", "method-assign"); e != nil {
		t.Fatal(e)
	}
	result, e := service.Execute(ctx, a, c)
	if e != nil {
		t.Fatal("new method creation", e)
	}
	m := decodeFinance[wallet.WithdrawalMethod](t, result)
	c.ID = m.ID
	c.Key = access.ID()
	c.MethodPrevious = m.Version
	definition.Enabled = false
	c.Method = &definition
	b := access.Credentials{Access: strings.Repeat("z", 11) + ids[1], Installation: ids[1]}
	result, e = service.Execute(ctx, b, c)
	if e != nil {
		t.Fatal("cross-admin retaining previously approved logo", e)
	}
	next := decodeFinance[wallet.WithdrawalMethod](t, result)
	if next.Enabled || next.Version == m.Version || next.Logo != logo {
		t.Fatal("immutable cross-admin disable")
	}
	var referenced bool
	if e = pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app.withdrawal_method_versions WHERE logo_asset_id=$1)", logo).Scan(&referenced); e != nil || !referenced {
		t.Fatal("logo retention")
	}

	t.Log("PASS protected admins create/disable immutable method retaining previously approved logo across uploaders")
}
