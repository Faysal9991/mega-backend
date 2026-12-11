package postgres

import (
	"context"
	accesspg "github.com/Faysal9991/mega-backend/internal/modules/access/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/live/postgres/livesql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
)

// CheckEventHost reuses Live authority inside the caller's existing Access-owned
// transaction/account locks. Scheduling never grants room membership or tokens.
func (r *Repository) CheckEventHost(ctx context.Context, tx pgx.Tx, actor, kind string, capacity int32) error {
	q := livesql.New(tx)
	l, e := r.effective(ctx, q)
	if e != nil {
		return e
	}
	effective, e := accesspg.Resolve(ctx, tx, actor, "")
	if e != nil {
		return e
	}
	if !effective.Allows("room.enter") || capacity > int32(l.Capacity) {
		return live.Fail(apperror.Forbidden)
	}
	if e = r.CheckEventParticipant(ctx, tx, actor); e != nil {
		return e
	}
	return hostingAllowed(ctx, q, tx, actor, kind, l)
}
func (r *Repository) CheckEventParticipant(ctx context.Context, tx pgx.Tx, actor string) error {
	q := livesql.New(tx)
	effective, e := accesspg.Resolve(ctx, tx, actor, "")
	if e != nil {
		return e
	}
	banned, e := q.LiveRestricted(ctx, actor)
	if e != nil {
		return e
	}
	if banned || !effective.Allows("room.enter") {
		return live.Fail(apperror.Forbidden)
	}
	return nil
}
