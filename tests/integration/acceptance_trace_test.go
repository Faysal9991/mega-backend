//go:build integration

package integration_test

import (
	"context"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/platform/config"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"regexp"
	"testing"
	"time"
)

// Diagnostics are test-only: never log SQL text, arguments, errors containing values,
// connection strings or credentials. Existing runtime pool configuration is preserved.
type acceptanceTrace struct{ t *testing.T }
type acceptanceQuery struct {
	label string
	start time.Time
}
type acceptanceQueryKey struct{}

var acceptanceQueryName = regexp.MustCompile(`^-- name: ([A-Za-z0-9_]+)`)

func (a *acceptanceTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	label := "transaction"
	if m := acceptanceQueryName.FindStringSubmatch(d.SQL); len(m) == 2 {
		label = m[1]
	}
	return context.WithValue(ctx, acceptanceQueryKey{}, acceptanceQuery{label, time.Now()})
}
func (a *acceptanceTrace) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	if d.Err == nil || errors.Is(d.Err, pgx.ErrNoRows) {
		return
	}
	q, _ := ctx.Value(acceptanceQueryKey{}).(acceptanceQuery)
	class := "other"
	var pg *pgconn.PgError
	switch {
	case errors.As(d.Err, &pg):
		class = "sqlstate_" + pg.Code
	case errors.Is(d.Err, context.DeadlineExceeded):
		class = "deadline"
	case errors.Is(d.Err, context.Canceled):
		class = "canceled"
	}
	a.t.Logf("acceptance diagnostic query=%s class=%s elapsed_ms=%d", q.label, class, time.Since(q.start).Milliseconds())
}
func acceptancePool(t *testing.T, ctx context.Context, cfg config.DatabaseConfig) (*pgxpool.Pool, error) {
	t.Helper()
	if cfg.Name != "biho_live_test" || cfg.User != "biho_live_test_app" {
		t.Fatal("isolated acceptance pool required")
	}
	base, e := platform.Open(ctx, cfg)
	if e != nil {
		return nil, e
	}
	pc := base.Config()
	base.Close()
	pc.ConnConfig.Tracer = &acceptanceTrace{t: t}
	return pgxpool.NewWithConfig(ctx, pc)
}
