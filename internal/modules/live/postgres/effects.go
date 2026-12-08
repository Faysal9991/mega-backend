package postgres

import (
	"context"
	accesspg "github.com/Faysal9991/mega-backend/internal/modules/access/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/live/postgres/livesql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
)

// ValidateEffect reuses current admission/lock authority; no new membership or power.
func (r *Repository) ValidateEffect(ctx context.Context, tx pgx.Tx, roomID, session, actor string, hostOnly bool) error {
	q := livesql.New(tx)
	v, e := q.Room(ctx, roomID)
	if e != nil {
		return safe(e)
	}
	if v.State != "open" || v.SessionID != session {
		return live.Fail(apperror.Conflict)
	}
	effective, e := accesspg.Resolve(ctx, tx, actor, roomID)
	if e != nil {
		return safe(e)
	}
	banned, e := q.LiveRestricted(ctx, actor)
	if e != nil {
		return safe(e)
	}
	m, e := q.DesiredParticipant(ctx, livesql.DesiredParticipantParams{RoomID: roomID, AccountID: actor})
	if e != nil {
		return safe(e)
	}
	if banned || !effective.Allows("room.enter") || !m.AccountActive || m.State != "active" || hostOnly && v.OwnerID != actor || m.SelfSeated && !effective.Allows("room.seat.self_join") {
		return live.Fail(apperror.Forbidden)
	}
	allowed, e := lockedEntry(ctx, tx, q, v, actor, m.Hidden, "")
	if e != nil {
		return safe(e)
	}
	if !allowed {
		return live.Fail(apperror.Forbidden)
	}
	return nil
}
