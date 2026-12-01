//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/packages/postgres/packagessql"
	"github.com/Faysal9991/mega-backend/internal/modules/packages/postgres/projection"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
)

// Read-model regression for the final account-first query and revision cursor.
// Upload/grant authorization and settlement are exercised by the cohesive suite;
// these explicitly seeded metadata fixtures make no upload/playback claim.
func TestIntegrationPackageVisualProjection(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	app, admin := setting(t, "TEST_", "biho_live_test_app"), setting(t, "TEST_MIGRATION_", "biho_live_test_migrator")
	cc, e := platform.ConnectionConfig(admin)
	if e != nil {
		t.Fatal(e)
	}
	operator, e := pgx.ConnectConfig(ctx, cc)
	if e != nil {
		t.Fatal("isolated operator unavailable")
	}
	defer operator.Close(context.Background())
	var db, role string
	if e = operator.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role); e != nil || db != admin.Name || role != admin.User {
		t.Fatal("authenticated target guard")
	}
	pool, e := platform.Open(ctx, app)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	account := access.ID()
	pkgs := []string{access.ID(), access.ID()}
	versions := []string{access.ID(), access.ID()}
	visuals := []string{access.ID(), access.ID(), access.ID()}
	assets := []string{access.ID(), access.ID()}
	terms := []string{access.ID(), access.ID(), access.ID()}
	ops := []string{access.ID(), access.ID(), access.ID()}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		tx, e := operator.Begin(clean)
		if e != nil {
			t.Error(e)
			return
		}
		defer tx.Rollback(context.Background())
		batch := &pgx.Batch{}
		batch.Queue("DELETE FROM app.package_visual_heads WHERE package_id=ANY($1::text[])", pkgs)
		batch.Queue("DELETE FROM app.package_visual_versions WHERE package_id=ANY($1::text[])", pkgs)
		batch.Queue("DELETE FROM app.package_revocations WHERE entitlement_id=ANY($1::text[])", terms)
		batch.Queue("DELETE FROM app.package_entitlements WHERE id=ANY($1::text[])", terms)
		batch.Queue("UPDATE app.package_catalog SET current_version=NULL WHERE id=ANY($1::text[])", pkgs)
		batch.Queue("DELETE FROM app.package_versions WHERE package_id=ANY($1::text[])", pkgs)
		batch.Queue("DELETE FROM app.delivery_assets WHERE id=ANY($1::text[])", assets)
		batch.Queue("DELETE FROM app.package_catalog WHERE id=ANY($1::text[])", pkgs)
		batch.Queue("DELETE FROM app.identity_accounts WHERE id=$1", account)
		result := tx.SendBatch(clean, batch)
		for range batch.Len() {
			if _, e = result.Exec(); e != nil {
				result.Close()
				t.Error("projection fixture cleanup", e)
				return
			}
		}
		if e = result.Close(); e != nil {
			t.Error(e)
			return
		}
		if e = tx.Commit(clean); e != nil {
			t.Error(e)
		}
	}()
	batch := &pgx.Batch{}
	batch.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", account)
	for i, p := range pkgs {
		batch.Queue("INSERT INTO app.package_catalog(id,code) VALUES($1,$2)", p, "projection_"+p[:8])
		batch.Queue("INSERT INTO app.package_versions(id,package_id,name,description,price,duration_seconds,powers,listing_priority,active) VALUES($1,$2,'Synthetic projection','',1,3600,'{}',0,true)", versions[i], p)
		batch.Queue("UPDATE app.package_catalog SET current_version=$2 WHERE id=$1", p, versions[i])
		batch.Queue("INSERT INTO app.package_visual_versions(id,package_id,priority,bubble_color,actor_id,reason) VALUES($1,$2,$3,$4,$5,'Synthetic projection')", visuals[i], p, []int32{1, 10}[i], []string{"#AABBCC", ""}[i], account)
		batch.Queue("INSERT INTO app.package_visual_heads(package_id,version_id) VALUES($1,$2)", p, visuals[i])
		purpose, format, category := "profile_frame", "png", "profile_frame"
		frames, duration := int32(1), int32(0)
		if i == 1 {
			purpose, format, category = "package_logo", "gif", "logo"
			frames, duration = 2, 100
		}
		approved := "query-fixture/approved/" + assets[i] + "/image." + format
		thumb := "query-fixture/approved/" + assets[i] + "/thumbnail.png"
		batch.Queue("INSERT INTO app.delivery_assets(id,owner_id,purpose,target_id,package_id,object_key,declared_type,declared_size,checksum,state,approved_key,thumbnail_key,public_url,width,height,format,frame_count,duration_ms,transparent) VALUES($1,$2,$3,$2,$4,$5,$6,1,'synthetic metadata','ready',$5,$7,$8,8,8,$9,$10,$11,true)", assets[i], account, purpose, p, approved, "image/"+format, thumb, "https://media.example.invalid/"+approved, format, frames, duration)
		batch.Queue("INSERT INTO app.package_visual_assets(version_id,category,asset_id) VALUES($1,$2,$3)", visuals[i], category, assets[i])
		batch.Queue("INSERT INTO app.package_entitlements(id,account_id,package_id,starts_at,expires_at,source) VALUES($1,$2,$3,statement_timestamp()-interval '1 hour',statement_timestamp()+interval '1 hour',$4)", terms[i], account, p, []string{"admin_grant", "direct"}[i])
	}
	batch.Queue("INSERT INTO app.package_entitlements(id,account_id,package_id,starts_at,expires_at,source) VALUES($1,$2,$3,statement_timestamp()+interval '1 hour',statement_timestamp()+interval '2 hours','admin_grant')", terms[2], account, pkgs[0])
	batch.Queue("INSERT INTO app.package_admin_grants(id,version_id,actor_id,reason) VALUES($1,$2,$3,'Synthetic projection')", terms[0], versions[0], account)
	for i := 0; i < 2; i++ {
		batch.Queue("INSERT INTO app.package_grant_operations(id,grant_id,revision,kind,entitlement_id,actor_id,reason,starts_at,expires_at) SELECT $1,$2,$3,$4,id,$5,'Synthetic projection',starts_at,expires_at FROM app.package_entitlements WHERE id=$6", ops[i], terms[0], int64(i+1), []string{"grant", "extend"}[i], account, []string{terms[0], terms[2]}[i])
	}
	result := operator.SendBatch(ctx, batch)
	for range batch.Len() {
		if _, e = result.Exec(); e != nil {
			result.Close()
			t.Fatal("projection metadata fixture", e)
		}
	}
	if e = result.Close(); e != nil {
		t.Fatal(e)
	}
	read := func() []map[string]any {
		t.Helper()
		rows, e := projection.Visuals(ctx, pool, account)
		if e != nil {
			t.Fatal(e)
		}
		values := []map[string]any{}
		for _, row := range rows {
			v := map[string]any{}
			if e = json.Unmarshal(row, &v); e != nil {
				t.Fatal(e)
			}
			values = append(values, v)
		}
		return values
	}
	values := read()
	if len(values) != 3 {
		t.Fatal("per-category fallback", len(values))
	}
	for _, v := range values {
		if v["category"] == "profile_frame" && v["package_id"] != pkgs[0] {
			t.Fatal("wrong lower-priority frame")
		}
		if v["category"] != "bubble_color" && !strings.HasSuffix(v["thumbnail_url"].(string), "/thumbnail.png") {
			t.Fatal("approved static preview missing")
		}
		if v["valid_until"] == nil || !strings.HasSuffix(v["valid_until"].(string), "Z") {
			t.Fatal("expiry metadata missing")
		}
	}
	q := packagessql.New(pool)
	first, e := q.GrantHistory(ctx, packagessql.GrantHistoryParams{GrantID: terms[0], PageLimit: 1})
	if e != nil || len(first) != 1 || first[0].Revision != 1 {
		t.Fatal("first revision", e)
	}
	next, e := q.GrantHistory(ctx, packagessql.GrantHistoryParams{GrantID: terms[0], Cursor: first[0].ID, PageLimit: 1})
	if e != nil || len(next) != 1 || next[0].Revision != 2 {
		t.Fatal("revision cursor", e)
	}
	own, e := q.MyGrants(ctx, packagessql.MyGrantsParams{AccountID: account, PageLimit: 2})
	if e != nil || len(own) != 1 || own[0].RevokedAt.Valid {
		t.Fatal("own scheduled/active grant projection", e)
	}
	if _, e = operator.Exec(ctx, "INSERT INTO app.package_revocations(entitlement_id,actor_id) SELECT id,$2 FROM app.package_entitlements WHERE id=ANY($1::text[])", []string{terms[0], terms[2]}, account); e != nil {
		t.Fatal(e)
	}
	values = read()
	if len(values) != 1 || values[0]["category"] != "logo" {
		t.Fatal("revoked grant retained visuals")
	}
	if _, e = operator.Exec(ctx, "UPDATE app.package_entitlements SET expires_at=clock_timestamp() WHERE id=$1", terms[1]); e != nil {
		t.Fatal(e)
	}
	if len(read()) != 0 {
		t.Fatal("expiration requires a cleanup job")
	}
}
