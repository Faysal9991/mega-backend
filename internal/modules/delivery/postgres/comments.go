package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/deliverysql"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/live/postgres/commentread"
	"github.com/Faysal9991/mega-backend/internal/modules/live/postgres/livesql"
	"github.com/jackc/pgx/v5"
	"time"
)

func (d *Dispatcher) deliverComment(ctx context.Context, job deliverysql.ClaimRow) (string, string, error) {
	var ref struct {
		ID string `json:"event_id"`
	}
	if json.Unmarshal(job.Payload, &ref) != nil || !access.ValidID(ref.ID) || ref.ID != job.AggregateID {
		return "failed", "INVALID_INTENT", delivery.ErrPermanent
	}
	tx, e := d.Repo.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return "", "", e
	}
	defer func() {
		clean, done := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer done()
		_ = tx.Rollback(clean)
	}()
	event, e := livesql.New(tx).CommentEventByID(ctx, ref.ID)
	if errors.Is(e, pgx.ErrNoRows) {
		return "skipped", "EVENT_EXPIRED", nil
	}
	if e != nil {
		return "", "", e
	}
	if event.Kind != "comment.created" && event.Kind != "comment.deleted" {
		return "failed", "INVALID_INTENT", delivery.ErrPermanent
	}
	if time.Since(event.CreatedAt.Time) > 24*time.Hour {
		return "skipped", "EVENT_EXPIRED", nil
	}
	gate, e := deliverysql.New(tx).LiveSession(ctx, deliverysql.LiveSessionParams{ID: event.RoomID, SessionID: event.SessionID})
	if errors.Is(e, pgx.ErrNoRows) || e == nil && (!gate.Active.Valid || !gate.Active.Bool) {
		return "skipped", "ROOM_CLOSED", nil
	}
	if e != nil {
		return "", "", e
	}
	if gate.Synchronizing {
		return "", "", errors.New("room synchronizing")
	}
	items, e := commentread.Events(ctx, tx, []livesql.AppLiveCommentEvent{event})
	if e != nil {
		return "", "", e
	}
	if len(items) == 0 {
		return "skipped", "COMMENT_DELETED", nil
	}
	data, e := live.EncodeCommentEvent(items[0])
	if e != nil {
		return "failed", "INVALID_INTENT", delivery.ErrPermanent
	}
	if e = tx.Commit(ctx); e != nil {
		return "", "", e
	}
	provider, ok := d.Rooms.(delivery.CommentProvider)
	if !ok {
		return "", "", errors.New("comment provider unavailable")
	}
	remote, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	e = provider.SendComment(remote, event.SessionID, data)
	return "delivered", "", e
}
