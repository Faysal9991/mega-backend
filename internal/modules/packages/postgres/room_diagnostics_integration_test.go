//go:build integration

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type reviewDBFailureTrace struct{ t *testing.T }
type reviewDBTraceKey struct{}
type reviewDBTraceSpan struct {
	at   time.Time
	name string
}

func (t reviewDBFailureTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	name := "statement"
	fields := strings.Fields(strings.SplitN(data.SQL, "\n", 2)[0])
	if len(fields) >= 3 && fields[0] == "--" && fields[1] == "name:" {
		name = fields[2]
	}
	return context.WithValue(ctx, reviewDBTraceKey{}, reviewDBTraceSpan{at: time.Now(), name: name})
}
func (t reviewDBFailureTrace) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	if data.Err == nil {
		return
	}
	span, _ := ctx.Value(reviewDBTraceKey{}).(reviewDBTraceSpan)
	var pg *pgconn.PgError
	code := ""
	if errors.As(data.Err, &pg) {
		code = pg.Code
	}
	t.t.Logf("guarded DB failure query=%s elapsed=%s error_type=%T sqlstate=%s deadline=%t canceled=%t", span.name, time.Since(span.at), data.Err, code, errors.Is(data.Err, context.DeadlineExceeded), errors.Is(data.Err, context.Canceled))
}
func (t reviewDBFailureTrace) TraceConnectStart(ctx context.Context, _ pgx.TraceConnectStartData) context.Context {
	return ctx
}
func (t reviewDBFailureTrace) TraceConnectEnd(_ context.Context, data pgx.TraceConnectEndData) {
	if data.Err != nil {
		t.t.Logf("guarded DB connection failure error_type=%T deadline=%t", data.Err, errors.Is(data.Err, context.DeadlineExceeded))
	}
}
