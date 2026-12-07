//go:build integration

package integration_test

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Recovery is explicitly opt-in and limited to a private synthetic fixture
// manifest. It handles push intents whose expired inbox row was already pruned.
func TestIntegrationSocialFixtureRecovery(t *testing.T) {
	name := os.Getenv("SOCIAL_RECOVERY_MANIFEST")
	if name == "" {
		t.Skip("no tracked failed fixture selected")
	}
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" || filepath.Dir(name) != filepath.Clean(os.TempDir()) || !strings.HasPrefix(filepath.Base(name), "biho-social-fixture-") || !strings.HasSuffix(name, ".txt") {
		t.Fatal("private fixture manifest guard")
	}
	data, e := os.ReadFile(name)
	if e != nil {
		t.Fatal("manifest read")
	}
	parts := strings.Fields(string(data))
	if len(parts) != 9 {
		t.Fatal("exact manifest shape")
	}
	ids, inst, hashes := []string{}, []string{}, []string{}
	for i := 0; i < 9; i += 3 {
		for _, id := range parts[i : i+3] {
			if !access.ValidID(id) {
				t.Fatal("synthetic ID guard")
			}
		}
		ids = append(ids, parts[i])
		inst = append(inst, parts[i+1])
		hashes = append(hashes, identity.Digest("social:"+parts[i]))
	}
	cfg, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv("TEST_MIGRATION_" + k) }, config.Test)
	if e != nil || cfg.Name != "biho_live_test" || cfg.User != "biho_live_test_migrator" {
		t.Fatal("isolated configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cc, e := platform.ConnectionConfig(cfg)
	if e != nil {
		t.Fatal(e)
	}
	op, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("isolated connection")
	}
	defer op.Close(context.Background())
	var db, role string
	if op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != cfg.Name || role != cfg.User {
		t.Fatal("actual isolated guard")
	}
	tx, e := op.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	for _, sql := range []string{
		"DELETE FROM app.delivery_outbox WHERE topic='push' AND payload->>'installation_id'=ANY($2::text[])",
		"DELETE FROM app.notifications WHERE account_id=ANY($1::text[])",
		"DELETE FROM app.push_devices WHERE account_id=ANY($1::text[])",
		"DELETE FROM app.notification_preferences WHERE account_id=ANY($1::text[])",
		"DELETE FROM app.ws_connections WHERE account_id=ANY($1::text[])",
		"DELETE FROM app.social_edges WHERE owner_id=ANY($1::text[]) OR peer_id=ANY($1::text[])",
		"DELETE FROM app.social_block_history WHERE actor_id=ANY($1::text[]) OR target_id=ANY($1::text[])",
		"DELETE FROM app.identity_sessions WHERE account_id=ANY($1::text[])",
		"DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])",
		"DELETE FROM app.identity_installations WHERE id=ANY($2::text[])",
		"DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($3::text[])",
	} {
		if _, e = tx.Exec(ctx, "WITH fixture AS(SELECT $1::text[],$2::text[],$3::text[]) "+sql, ids, inst, hashes); e != nil {
			t.Fatal("scoped fixture recovery", e)
		}
	}
	var residue int
	if e = tx.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM app.social_commands WHERE actor_id=ANY($1::text[]))+
 (SELECT count(*) FROM app.social_pairs WHERE low_id=ANY($1::text[]) OR high_id=ANY($1::text[]))+
 (SELECT count(*) FROM app.social_edges WHERE owner_id=ANY($1::text[]) OR peer_id=ANY($1::text[]))+
 (SELECT count(*) FROM app.social_block_history WHERE actor_id=ANY($1::text[]) OR target_id=ANY($1::text[]))+
 (SELECT count(*) FROM app.identity_accounts WHERE id=ANY($1::text[]))+
 (SELECT count(*) FROM app.notifications WHERE account_id=ANY($1::text[]))+
 (SELECT count(*) FROM app.delivery_outbox WHERE topic='push' AND payload->>'installation_id'=ANY($2::text[]))`, ids, inst).Scan(&residue); e != nil || residue != 0 {
		t.Fatal("recovery residue", e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal("recovery commit", e)
	}
	if e = os.Remove(name); e != nil {
		t.Fatal("manifest removal", e)
	}
	t.Log("PASS exact synthetic fixture recovery, including orphaned push intents; zero tracked residue")
}
