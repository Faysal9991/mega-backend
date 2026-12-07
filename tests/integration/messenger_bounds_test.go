//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/messenger"
	messengerhttp "github.com/Faysal9991/mega-backend/internal/modules/messenger/httpapi"
	messengerpg "github.com/Faysal9991/mega-backend/internal/modules/messenger/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	"github.com/Faysal9991/mega-backend/internal/platform/httpserver"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// A fixed synthetic reader dataset exercises actual HTTP serialization, not an
// estimate-only test: maximal valid text expands sixfold under JSON HTML escaping.
func TestIntegrationMessengerBoundedHistory(t *testing.T) {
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
		t.Fatal("actual guard")
	}
	ids := []string{access.ID(), access.ID()}
	conversation, installation, session := access.ID(), access.ID(), access.ID()
	creds := access.Credentials{Access: strings.Repeat("b", 11) + access.ID(), Installation: installation}
	messages := make([]string, 35)
	for i := range messages {
		messages[i] = access.ID()
	}
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 20*time.Second)
		defer done()
		batch := &pgx.Batch{}
		for _, sql := range []string{"DELETE FROM app.messenger_hidden WHERE conversation_id=$1", "DELETE FROM app.messenger_pending WHERE conversation_id=$1", "DELETE FROM app.messenger_messages WHERE conversation_id=$1", "DELETE FROM app.messenger_members WHERE conversation_id=$1", "DELETE FROM app.messenger_conversations WHERE id=$1", "DELETE FROM app.social_edges WHERE owner_id=ANY($2::text[]) OR peer_id=ANY($2::text[])", "DELETE FROM app.identity_sessions WHERE id=$3", "DELETE FROM app.identity_accounts WHERE id=ANY($2::text[])", "DELETE FROM app.identity_installations WHERE id=$4", "DELETE FROM app.identity_rate_limits WHERE scope_hash=$5"} {
			batch.Queue("WITH fixture AS(SELECT $1::text,$2::text[],$3::text,$4::text,$5::text) "+sql, conversation, ids, session, installation, identity.Digest("social:"+ids[0]))
		}
		if e = op.SendBatch(clean, batch).Close(); e != nil {
			t.Error("exact bounds fixture cleanup", e)
		}
	}()
	batch := &pgx.Batch{}
	for _, id := range ids {
		batch.Queue("INSERT INTO app.identity_accounts(id) VALUES($1)", id)
		batch.Queue("INSERT INTO app.profiles(account_id,display_name,avatar_url) VALUES($1,'Synthetic bounds','')", id)
	}
	for i := range ids {
		batch.Queue("INSERT INTO app.social_edges(owner_id,kind,peer_id) VALUES($1,'friend',$2)", ids[i], ids[1-i])
	}
	batch.Queue("INSERT INTO app.identity_installations(id) VALUES($1)", installation)
	batch.Queue("INSERT INTO app.identity_sessions(id,account_id,installation_id,access_hash,access_expires_at,expires_at) VALUES($1,$2,$3,$4,clock_timestamp()+interval '1 hour',clock_timestamp()+interval '1 day')", session, ids[0], installation, identity.Digest(creds.Access))
	batch.Queue("INSERT INTO app.messenger_conversations(id,low_id,high_id,next_seq) VALUES($1,least($2::text,$3::text),greatest($2::text,$3::text),35)", conversation, ids[0], ids[1])
	for _, id := range ids {
		batch.Queue("INSERT INTO app.messenger_members(conversation_id,account_id,activity) VALUES($1,$2,1)", conversation, id)
	}
	for i, id := range messages {
		batch.Queue("INSERT INTO app.messenger_messages(id,conversation_id,seq,sender_id,body) VALUES($1,$2,$3,$4,$5)", id, conversation, int64(i+1), ids[0], strings.Repeat("<", 4096))
		batch.Queue("INSERT INTO app.messenger_pending(conversation_id,recipient,seq) VALUES($1,$2,$3)", conversation, ids[1], int64(i+1))
	}
	batch.Queue("UPDATE app.messenger_members SET unread=35 WHERE conversation_id=$1 AND account_id=$2", conversation, ids[1])
	batch.Queue("INSERT INTO app.messenger_hidden(conversation_id,message_id,account_id) VALUES($1,$2,$3)", conversation, messages[2], ids[0])
	if e = op.SendBatch(ctx, batch).Close(); e != nil {
		t.Fatal("bounded reader fixture", e)
	}
	pool, e := platform.Open(ctx, load("TEST_", "biho_live_test_app"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	store, e := messengerpg.New(pool, 30*time.Second, messenger.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, e := messengerhttp.New(store, nil, logger)
	if e != nil {
		t.Fatal(e)
	}
	cfg, e := config.Load(func(string) (string, bool) { return "", false })
	if e != nil {
		t.Fatal(e)
	}
	router, e := httpserver.NewRouter(cfg.HTTP, logger, httpserver.NewLifecycle(nil), h.Mount)
	if e != nil {
		t.Fatal(e)
	}
	found := map[string]bool{}
	cursor := ""
	for page := 0; page < 5; page++ {
		r := httptest.NewRequest("GET", "/api/v1/messenger/conversations/"+conversation+"/messages?limit=100"+cursor, nil)
		r.Header.Set("Authorization", "Bearer "+creds.Access)
		r.Header.Set("X-Installation-ID", installation)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != 200 || w.Body.Len() > 1<<20 {
			t.Fatal("legitimate text exceeded response bound", w.Code, w.Body.Len())
		}
		var body struct {
			Data struct {
				Items []messenger.Message `json:"items"`
			} `json:"data"`
			Meta struct {
				Pagination struct {
					More bool    `json:"has_more"`
					Next *string `json:"next_cursor"`
				} `json:"pagination"`
			} `json:"meta"`
		}
		if e = json.Unmarshal(w.Body.Bytes(), &body); e != nil {
			t.Fatal(e)
		}
		for _, m := range body.Data.Items {
			if found[m.ID] || m.ID == messages[2] || m.Text != strings.Repeat("<", 4096) {
				t.Fatal("cursor/text/hide integrity")
			}
			found[m.ID] = true
		}
		if page == 0 && !body.Meta.Pagination.More {
			t.Fatal("byte-budget continuation missing")
		}
		if !body.Meta.Pagination.More {
			break
		}
		if body.Meta.Pagination.Next == nil {
			t.Fatal("missing continuation")
		}
		cursor = "&cursor=" + *body.Meta.Pagination.Next
	}
	if len(found) != 34 {
		t.Fatal("lost bounded history items", len(found))
	}
	t.Log("PASS maximal escaped text returns bounded HTTP pages with complete keyset continuation and private-hide filtering")
}
