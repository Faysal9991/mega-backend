package postgres

import (
	"context"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	accesspg "github.com/Faysal9991/mega-backend/internal/modules/access/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/live/postgres/livesql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) authorizeLock(ctx context.Context, tx pgx.Tx, q *livesql.Queries, u access.Unit, in live.Command) error {
	v, e := q.Room(ctx, in.ID)
	if e != nil {
		return e
	}
	l, e := r.effective(ctx, q)
	if e != nil {
		return e
	}
	// Resolve with room scope for explicit deny, but require global authority for
	// cross-room operations. Neither a room role nor a package creates that power.
	scoped, e := accesspg.Resolve(ctx, tx, u.Actor(), in.ID)
	if e != nil {
		return e
	}
	action := in.Kind
	for _, deny := range scoped.Denied {
		if deny == action {
			return live.Fail(apperror.Forbidden)
		}
	}
	_, e = q.Association(ctx, u.Actor())
	agency := e == nil
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if !l.Safety.Effective().Lock.CanChange(v.OwnerID == u.Actor(), agency, u.Effective().Allows(action)) {
		return live.Fail(apperror.Forbidden)
	}
	return nil
}

// Existing connected SIDs survive a lock. A new ordinary SID is never admitted
// because it shares an account/member row with an old connection.
func lockedEntry(ctx context.Context, tx pgx.Tx, q *livesql.Queries, v livesql.AppLiveRoom, actor string, hidden bool, sid string) (bool, error) {
	if !v.Locked {
		return true, nil
	}
	if hidden {
		global, e := accesspg.Resolve(ctx, tx, actor, "")
		if e != nil {
			return false, e
		}
		scoped, e := accesspg.Resolve(ctx, tx, actor, v.ID)
		if e != nil {
			return false, e
		}
		if global.Allows("room.join.hidden") && scoped.Allows("room.join.hidden") && scoped.Allows("room.enter") {
			return true, nil
		}
	}
	if sid != "" {
		return q.AdmittedSID(ctx, livesql.AdmittedSIDParams{RoomID: v.ID, Revision: v.LockRevision, ParticipantSid: sid})
	}
	return q.MemberConnected(ctx, livesql.MemberConnectedParams{RoomID: v.ID, AccountID: actor, Revision: v.LockRevision})
}
