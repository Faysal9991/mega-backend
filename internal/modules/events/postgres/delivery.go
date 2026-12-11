package postgres

import (
	"context"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/access/postgres/accesssql"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/intents"
	"github.com/Faysal9991/mega-backend/internal/modules/events"
	"github.com/Faysal9991/mega-backend/internal/modules/events/postgres/eventssql"
	identitypg "github.com/Faysal9991/mega-backend/internal/modules/identity/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"strings"
	"time"
)

type noticePayload struct {
	Notice string `json:"notice_id"`
}

func (s *Store) notice(ctx context.Context, tx pgx.Tx, q *eventssql.Queries, v eventssql.AppScheduledEvent, kind, target string, at time.Time) error {
	id := access.ID()
	if e := q.Notice(ctx, eventssql.NoticeParams{ID: id, EventID: v.ID, ScheduleRevision: v.ScheduleRevision, Kind: kind, TargetID: target}); e != nil {
		return e
	}
	return intents.Enqueue(ctx, tx, id, "event_notice", id, noticePayload{id}, at)
}

// Deliver progresses at most50 recipients in one transaction. Every continuation
// uses the existing outbox lease/retry machinery; duplicate deliveries are fenced.
func (s *Store) Deliver(ctx context.Context, job, lease string, payload json.RawMessage) error {
	if len(payload) > 512 || !access.ValidID(job) || !access.ValidID(lease) {
		return events.Fail(apperror.ValidationFailed)
	}
	var p noticePayload
	if json.Unmarshal(payload, &p) != nil || !access.ValidID(p.Notice) {
		return events.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	txs, e := platform.NewTransactions(s.pool, time.Second)
	if e != nil {
		return safe(e)
	}
	return safe(txs.Within(ctx, pgx.TxOptions{}, func(ctx context.Context, tx pgx.Tx) error {
		if e := accesssql.New(tx).LockSecurityShared(ctx); e != nil {
			return e
		}
		q := eventssql.New(tx)
		// Read immutable notice/event ownership before locking in the same order as API writes.
		n, e := q.NoticeRead(ctx, p.Notice)
		if e != nil {
			return e
		}
		owner, e := q.Discover(ctx, n.EventID)
		if e != nil {
			return e
		}
		if _, e = identitypg.BindSecurity(tx).Account(ctx, owner); e != nil {
			return e
		}
		v, e := q.Lock(ctx, n.EventID)
		if e != nil {
			return e
		}
		n, e = q.NoticeLock(ctx, p.Notice)
		if e != nil {
			return e
		}
		ok, e := q.Lease(ctx, eventssql.LeaseParams{ID: job, LeaseID: lease})
		if e != nil {
			return e
		}
		if !ok {
			return nil
		}
		if strings.HasPrefix(n.Kind, "reminder_") {
			now, e := q.Clock(ctx)
			if e != nil {
				return e
			}
			if !now.Time.Before(v.StartsAt.Time) || (v.State != "published" && v.State != "rescheduled") {
				return q.NoticeProgress(ctx, eventssql.NoticeProgressParams{ID: n.ID, CursorAccount: n.CursorAccount, Done: true})
			}
		}
		if n.Done {
			return nil
		}
		if n.ScheduleRevision != v.ScheduleRevision {
			return q.NoticeProgress(ctx, eventssql.NoticeProgressParams{ID: n.ID, CursorAccount: n.CursorAccount, Done: true})
		}
		recipients, e := q.NoticeRecipients(ctx, eventssql.NoticeRecipientsParams{EventID: v.ID, AfterID: n.CursorAccount, Target: n.TargetID, Host: v.OwnerID, Reminder: strings.HasPrefix(n.Kind, "reminder_")})
		if e != nil {
			return e
		}
		b, e := json.Marshal(map[string]any{"event_id": v.ID, "actor_id": v.OwnerID, "schedule_revision": v.ScheduleRevision, "event_type": n.Kind, "event_idempotency_id": n.ID})
		if e != nil {
			return e
		}
		if e = q.Notifications(ctx, eventssql.NotificationsParams{Notice: n.ID, Payload: string(b), Recipients: recipients}); e != nil {
			return e
		}
		cursor := n.CursorAccount
		if len(recipients) > 0 {
			cursor = recipients[len(recipients)-1]
		}
		done := len(recipients) < 50
		if e = q.NoticeProgress(ctx, eventssql.NoticeProgressParams{ID: n.ID, CursorAccount: cursor, Done: done}); e != nil {
			return e
		}
		if !done {
			return intents.Enqueue(ctx, tx, access.ID(), "event_notice", n.ID+":"+cursor, p, time.Now().UTC())
		}
		return nil
	}))
}

// Maintain runs from Delivery's existing minute tick; no room/media operations.
func (s *Store) Maintain(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	rows, e := eventssql.New(s.pool).Due(ctx)
	if e != nil {
		return safe(e)
	}
	txs, e := platform.NewTransactions(s.pool, time.Second)
	if e != nil {
		return safe(e)
	}
	for _, row := range rows {
		e = txs.Within(ctx, pgx.TxOptions{}, func(ctx context.Context, tx pgx.Tx) error {
			if e := accesssql.New(tx).LockSecurityShared(ctx); e != nil {
				return e
			}
			if _, e := identitypg.BindSecurity(tx).Account(ctx, row.OwnerID); e != nil {
				return e
			}
			q := eventssql.New(tx)
			v, e := q.Lock(ctx, row.ID)
			if e != nil {
				return e
			}
			now, e := q.Clock(ctx)
			if e != nil {
				return e
			}
			if (v.State != "published" && v.State != "rescheduled" && v.State != "live") || now.Time.Before(v.EndsAt.Time) {
				return nil
			}
			v, e = q.Transition(ctx, eventssql.TransitionParams{ID: v.ID, State: "completed", ScheduleDelta: 1})
			if e != nil {
				return e
			}
			if e = q.CancelNotices(ctx, v.ID); e != nil {
				return e
			}
			if e = audit(ctx, q, "", v.ID, "complete", "scheduled_end", map[string]any{"revision": v.Revision}); e != nil {
				return e
			}
			return s.notice(ctx, tx, q, v, "completed", "", now.Time)
		})
		if e != nil {
			return safe(e)
		}
	}
	return nil
}
