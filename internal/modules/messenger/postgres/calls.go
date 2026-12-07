package postgres

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/messenger/postgres/messengersql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// RecordCallEvent is a Messenger-owned transaction adapter. The calling owner
// supplies a safe immutable reference while holding the same authorized pair.
func RecordCallEvent(ctx context.Context, tx pgx.Tx, conversation, call, event, actor string) error {
	q := messengersql.New(tx)
	revision, e := q.Event(ctx, conversation)
	if e != nil {
		return e
	}
	if e = q.Activity(ctx, messengersql.ActivityParams{ConversationID: conversation, Activity: revision.Activity}); e != nil {
		return e
	}
	return q.SaveCallEvent(ctx, messengersql.SaveCallEventParams{ID: event, ConversationID: conversation, Revision: revision.Revision, ActorID: actor, CallID: pgtype.Text{String: call, Valid: true}})
}
