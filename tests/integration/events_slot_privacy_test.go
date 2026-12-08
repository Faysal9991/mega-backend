//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/events/postgres/eventssql"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"os"
	"testing"
	"time"
)

// This focused projection regression does not retry the unavailable lifecycle fixture.
func TestIntegrationEventsSlotPrivacy(t *testing.T) {
	if os.Getenv("BIHO_INTEGRATION_ACK") != "biho_live_test" {
		t.Fatal("isolated acknowledgement")
	}
	load := func(prefix, role string) config.DatabaseConfig {
		c, e := config.LoadDatabase(func(k string) (string, bool) { return os.LookupEnv(prefix + k) }, config.Test)
		if e != nil || c.Name != "biho_live_test" || c.User != role || c.SSLMode != "require" && c.SSLMode != "verify-full" {
			t.Fatal("isolated settings")
		}
		c.MaxConns = 2
		return c
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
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
	host, viewer, id, active, canceled := access.ID(), access.ID(), access.ID(), access.ID(), access.ID()
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 20*time.Second)
		defer done()
		b := &pgx.Batch{}
		b.Queue("DELETE FROM app.event_slots WHERE event_id=$1", id)
		b.Queue("DELETE FROM app.scheduled_events WHERE id=$1 AND owner_id=$2", id, host)
		b.Queue("DELETE FROM app.identity_accounts WHERE id=ANY($1::text[])", []string{host, viewer})
		if e := op.SendBatch(clean, b).Close(); e != nil {
			t.Error("exact projection fixture cleanup", e)
		}
	}()
	b := &pgx.Batch{}
	b.Queue("INSERT INTO app.identity_accounts(id) VALUES($1),($2)", host, viewer)
	b.Queue("INSERT INTO app.scheduled_events(id,owner_id,category,title,description,starts_at,ends_at,room_type,visibility,capacity,state) VALUES($1,$2,'music','Synthetic public schedule','',clock_timestamp()+interval '1 hour',clock_timestamp()+interval '2 hours','audio','public',4,'rescheduled')", id, host)
	b.Queue("INSERT INTO app.event_slots(id,event_id,title,starts_at,ends_at,capacity,state) VALUES($1,$3,'Current public slot',clock_timestamp()+interval '1 hour',clock_timestamp()+interval '70 minutes',1,'active'),($2,$3,'Prior private slot title',clock_timestamp()+interval '1 hour',clock_timestamp()+interval '70 minutes',1,'canceled')", active, canceled, id)
	if e = op.SendBatch(ctx, b).Close(); e != nil {
		t.Fatal(e)
	}
	p, e := platform.Open(ctx, load("TEST_", "biho_live_test_app"))
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	q := eventssql.New(p)
	for _, tc := range []struct {
		actor string
		count int
	}{{viewer, 1}, {host, 2}} {
		raw, e := q.Slots(ctx, eventssql.SlotsParams{Actor: tc.actor, Event: id})
		if e != nil {
			t.Fatal(e)
		}
		var rows []struct {
			ID string `json:"slot_id"`
		}
		if json.Unmarshal(raw, &rows) != nil || len(rows) != tc.count {
			t.Fatal("canceled private slot history leaked")
		}
		if tc.actor == viewer && rows[0].ID != active {
			t.Fatal("private history exposed")
		}
	}
	t.Log("PASS canceled private slot history is host-only after event becomes public; active slots remain visible")
}
