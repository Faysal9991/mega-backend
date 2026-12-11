package postgres

import (
	"context"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/events"
	"github.com/Faysal9991/mega-backend/internal/modules/events/postgres/eventssql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"time"
)

func (s *Store) booking(ctx context.Context, tx pgx.Tx, q *eventssql.Queries, u access.Unit, v eventssql.AppScheduledEvent, in events.Command, now time.Time, out *events.Result, staff bool) error {
	actor := u.Actor()
	var b eventssql.AppEventBooking
	var e error
	if in.Action == "request" {
		if v.State != "published" && v.State != "rescheduled" || !now.Before(v.StartsAt.Time) {
			return events.Fail(apperror.Conflict)
		}
		slot, e := q.Slot(ctx, eventssql.SlotParams{ID: in.Slot, EventID: v.ID})
		if e != nil {
			return e
		}
		n, e := q.BookingCount(ctx, v.ID)
		if e != nil {
			return e
		}
		if n >= events.MaxAudience || slot.State != "active" || !now.Before(slot.StartsAt.Time) {
			return events.Fail(apperror.Conflict)
		}
		if _, e = q.Attendee(ctx, eventssql.AttendeeParams{EventID: v.ID, AccountID: actor}); errors.Is(e, pgx.ErrNoRows) {
			if e = s.audience(ctx, q, v, actor, "none", false, false); e != nil {
				return e
			}
		} else if e != nil {
			return e
		}
		b, e = q.AddBooking(ctx, eventssql.AddBookingParams{ID: access.ID(), EventID: v.ID, SlotID: in.Slot, AccountID: actor})
		if e != nil {
			return e
		}
		out.Booking = &b.ID
		return nil
	}
	b, e = q.Booking(ctx, eventssql.BookingParams{ID: in.Booking, EventID: v.ID})
	if e != nil {
		return e
	}
	out.Booking = &b.ID
	if in.Action == "cancel_booking" {
		if actor != b.AccountID && actor != v.OwnerID && !staff {
			return events.Fail(apperror.Forbidden)
		}
		if b.State == "canceled" {
			return nil
		}
		if b.State != "approved" && b.State != "pending" {
			return events.Fail(apperror.Conflict)
		}
	} else {
		if actor != v.OwnerID && !staff {
			return events.Fail(apperror.Forbidden)
		}
	}
	state := map[string]string{"approve": "approved", "reject": "rejected", "cancel_booking": "canceled"}[in.Action]
	if b.State == state {
		return nil
	}
	if in.Action != "cancel_booking" && b.State != "pending" {
		return events.Fail(apperror.Conflict)
	}
	if in.Action == "approve" {
		if v.State != "published" && v.State != "rescheduled" || !now.Before(v.StartsAt.Time) {
			return events.Fail(apperror.Conflict)
		}
		if e = visible(ctx, q, b.AccountID, v.ID); e != nil {
			return e
		}
		if e = s.live.CheckEventParticipant(ctx, tx, b.AccountID); e != nil {
			return e
		}
		slot, e := q.Slot(ctx, eventssql.SlotParams{ID: b.SlotID, EventID: v.ID})
		if e != nil {
			return e
		}
		if slot.State != "active" || !now.Before(slot.StartsAt.Time) {
			return events.Fail(apperror.Conflict)
		}
		count, e := q.Approvals(ctx, slot.ID)
		if e != nil {
			return e
		}
		over, e := q.Conflict(ctx, eventssql.ConflictParams{AccountID: b.AccountID, Booking: b.ID, StartsAt: slot.StartsAt, EndsAt: slot.EndsAt})
		if e != nil {
			return e
		}
		if count >= slot.Capacity || over {
			return events.Fail(apperror.Conflict)
		}
		if e = s.audience(ctx, q, v, b.AccountID, "going", false, false); e != nil {
			return e
		}
	}
	if e = q.Decide(ctx, eventssql.DecideParams{ID: b.ID, State: state}); e != nil {
		return e
	}
	return s.notice(ctx, tx, q, v, "booking", b.AccountID, now)
}
