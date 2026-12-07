//go:build integration

package integration_test

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/social"
	socialpg "github.com/Faysal9991/mega-backend/internal/modules/social/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"os"
	"strings"
	"testing"
	"time"
)

func TestIntegrationSocialDirections(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("isolated acknowledgement")
	}
	load := func(prefix, role string) config.DatabaseConfig {
		c, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv(prefix + k) }, config.Test)
		if e != nil || c.Name != "biho_live_test" || c.User != role {
			t.Fatal("isolated configuration")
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
	if op.QueryRow(ctx, "SELECT current_database(),current_user").Scan(&db, &role) != nil || db != "biho_live_test" || role != "biho_live_test_migrator" {
		t.Fatal("actual target guard")
	}
	pool, e := platform.Open(ctx, load("TEST_", "biho_live_test_app"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	s, e := socialpg.New(pool, 30*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	ids := []string{access.ID(), access.ID()}
	creds := []access.Credentials{{Access: strings.Repeat("a", 11) + access.ID(), Installation: access.ID()}, {Access: strings.Repeat("b", 11) + access.ID(), Installation: access.ID()}}
	inst := []string{creds[0].Installation, creds[1].Installation}
	hashes := []string{identity.Digest("social:" + ids[0]), identity.Digest("social:" + ids[1])}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 20*time.Second)
		defer done()
		for _, sql := range []string{"DELETE FROM app.social_edges WHERE owner_id=ANY($1::text[]) OR peer_id=ANY($1::text[])", "DELETE FROM app.social_block_history WHERE actor_id=ANY($1::text[]) OR target_id=ANY($1::text[])", "DELETE FROM app.identity_sessions WHERE account_id=ANY($1::text[])", "DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])", "DELETE FROM app.identity_installations WHERE id=ANY($2::text[])", "DELETE FROM app.identity_rate_limits WHERE scope_hash=ANY($3::text[])"} {
			if _, e = op.Exec(clean, "WITH fixture AS(SELECT $1::text[],$2::text[],$3::text[]) "+sql, ids, inst, hashes); e != nil {
				t.Error("exact directional fixture cleanup", e)
			}
		}
	}()
	batch := &pgx.Batch{}
	for i := range ids {
		batch.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", ids[i])
		batch.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic directions','')", ids[i])
		batch.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", inst[i])
		batch.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", access.ID(), ids[i], inst[i], identity.Digest(creds[i].Access))
	}
	batch.Queue("INSERT INTO app.social_pairs(low_id,high_id,request_id,requester,state) VALUES(least($1::text,$2::text),greatest($1::text,$2::text),$3,$1,'accepted')", ids[0], ids[1], access.ID())
	for i := range ids {
		for _, kind := range []string{"friend", "following", "follower"} {
			batch.Queue("INSERT INTO app.social_edges(owner_id,kind,peer_id) VALUES($1,$2,$3)", ids[i], kind, ids[1-i])
		}
	}
	if e = op.SendBatch(ctx, batch).Close(); e != nil {
		t.Fatal("direction fixture", e)
	}
	mutate := func(a, b int, key, action string) social.Relationship {
		t.Helper()
		v, e := s.Mutate(ctx, creds[a], ids[b], key, social.Request{Action: action})
		if e != nil {
			t.Fatal(action, e)
		}
		return v
	}
	for i := 0; i < 2; i++ {
		v := mutate(0, 1, "unfollow", "unfollow")
		if v.Friendship != "friends" || v.Following || !v.FollowedBy {
			t.Fatal("unfollow changed friendship/reverse follow")
		}
	}
	c, e := s.Counts(ctx, creds[0])
	if e != nil || c.Followers != 1 || c.Following != 0 {
		t.Fatal("directional counts", e, c)
	}
	mutate(0, 1, "block-a", "block")
	mutate(1, 0, "block-b", "block")
	for i := range ids {
		p, e := s.List(ctx, creds[i], "blocks", "", 10)
		if e != nil || len(p.Items) != 1 || p.Items[0].AccountID != ids[1-i] {
			t.Fatal("own block list isolation", e)
		}
	}
	mutate(0, 1, "unblock-a", "unblock")
	_, e = s.Mutate(ctx, creds[0], ids[1], "still-blocked", social.Request{Action: "follow"})
	if e == nil || apperror.Public(e).Code() != apperror.Forbidden {
		t.Fatal("reverse block ignored", e)
	}
	mutate(1, 0, "unblock-b", "unblock")
	v, e := s.Relationship(ctx, creds[0], ids[1])
	if e != nil || v.Friendship != "none" || v.Following || v.FollowedBy {
		t.Fatal("bilateral unblock restored state", e)
	}
	t.Log("PASS explicit unfollow/retry preserves friendship and reverse follow; own block lists, bilateral block precedence and no restoration")
}
