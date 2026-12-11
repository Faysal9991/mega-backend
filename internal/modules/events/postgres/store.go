// Package postgres owns event state and uses existing Access transaction authority.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	accesspg "github.com/Faysal9991/mega-backend/internal/modules/access/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/events"
	"github.com/Faysal9991/mega-backend/internal/modules/events/postgres/eventssql"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	identitypg "github.com/Faysal9991/mega-backend/internal/modules/identity/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity/postgres/identitysql"
	socialpg "github.com/Faysal9991/mega-backend/internal/modules/social/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/requestmeta"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type Live interface {
	CheckEventHost(context.Context, pgx.Tx, string, string, int32) error
	CheckEventParticipant(context.Context, pgx.Tx, string) error
}
type Store struct {
	pool     *pgxpool.Pool
	guard    *accesspg.Repository
	read     *socialpg.Store
	identity *identitypg.Repository
	live     Live
	budget   time.Duration
}

func New(p *pgxpool.Pool, l Live, b time.Duration) (*Store, error) {
	if p == nil || l == nil || b < time.Second || b > 30*time.Second {
		return nil, errors.New("events: bounded dependencies required")
	}
	a, e := accesspg.New(p)
	if e != nil {
		return nil, e
	}
	g, e := socialpg.New(p, b)
	if e != nil {
		return nil, e
	}
	i, e := identitypg.New(p)
	if e != nil {
		return nil, e
	}
	return &Store{p, a, g, i, l, b}, nil
}
func safe(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return events.Fail(apperror.NotFound)
	}
	return access.Safe(e)
}
func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t.UTC(), Valid: true} }
func (s *Store) Ready(ctx context.Context) error {
	ok, e := eventssql.New(s.pool).Ready(ctx)
	if e != nil || !ok.Valid || !ok.Bool {
		return events.Fail(apperror.ServiceUnavailable)
	}
	return nil
}
func visible(ctx context.Context, q *eventssql.Queries, a, id string) error {
	ok, e := q.Visible(ctx, eventssql.VisibleParams{Viewer: a, Event: id})
	if e != nil {
		return e
	}
	if !ok {
		return events.Fail(apperror.NotFound)
	}
	return nil
}
func (s *Store) auth(ctx context.Context, c access.Credentials) error {
	if len(c.Access) != 43 || !identity.ValidInstallation(c.Installation) {
		return events.Fail(apperror.Unauthenticated)
	}
	_, e := s.identity.Access(ctx, identity.Digest(c.Access), c.Installation)
	if errors.Is(e, identity.ErrMissing) {
		return events.Fail(apperror.Unauthenticated)
	}
	return safe(e)
}
func audit(ctx context.Context, q *eventssql.Queries, a, id, action, reason string, details any) error {
	b, e := json.Marshal(details)
	if e != nil {
		return e
	}
	return q.Audit(ctx, eventssql.AuditParams{ID: access.ID(), Event: id, Actor: a, Action: action, Reason: reason, Details: string(b)})
}
func (s *Store) Command(ctx context.Context, c access.Credentials, id, key string, in events.Command, staff bool) (out events.Result, err error) {
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	if !in.Valid(id) || !access.ValidCorrelation(key) || len(key) > 64 {
		return out, events.Fail(apperror.ValidationFailed)
	}
	if e := s.auth(ctx, c); e != nil {
		return out, e
	}
	permission := ""
	if staff {
		permission = events.Manage
		if in.Action == "approve" || in.Action == "reject" || in.Action == "cancel_booking" {
			permission = events.BookingManage
		}
		if !access.ValidReason(in.Reason) || id == "" || in.Action == "start" || in.Action == "request" || in.Action == "rsvp" || in.Action == "invite" || in.Action == "uninvite" {
			return out, events.Fail(apperror.ValidationFailed)
		}
		if e := s.guard.WithinRead(ctx, c, permission, false, "", func(access.ReadUnit) error { return nil }); e != nil {
			return out, safe(e)
		}
	}
	q := eventssql.New(s.pool)
	targets := []string{}
	if id != "" {
		owner, e := q.Discover(ctx, id)
		if e != nil {
			return out, safe(e)
		}
		targets = append(targets, owner)
	}
	if in.Target != "" {
		targets = append(targets, in.Target)
	} else if in.Booking != "" {
		owner, e := q.BookingOwner(ctx, eventssql.BookingOwnerParams{ID: in.Booking, EventID: id})
		if e != nil {
			return out, safe(e)
		}
		targets = append(targets, owner)
	}
	canonical, e := json.Marshal(struct {
		ID      string
		Staff   bool
		Command events.Command
	}{id, staff, in})
	if e != nil {
		return out, safe(e)
	}
	fp := identity.Digest(string(canonical))
	err = safe(s.guard.AuthorizedParticipants(ctx, c, permission, targets, func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		q := eventssql.New(tx)
		actor := u.Actor()
		if e := s.live.CheckEventParticipant(ctx, tx, actor); e != nil {
			return e
		}
		var v eventssql.AppScheduledEvent
		var e error
		if id != "" {
			v, e = q.Lock(ctx, id)
			if e != nil {
				return e
			}
			if !staff {
				if e = visible(ctx, q, actor, id); e != nil {
					return e
				}
			}
		}
		old, e := q.Command(ctx, eventssql.CommandParams{ActorID: actor, Key: key})
		if e == nil {
			if old.Fingerprint != fp {
				return events.Fail(apperror.Conflict)
			}
			return json.Unmarshal(old.Result, &out)
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		n, e := identitysql.New(tx).Rate(ctx, identity.Digest("events-write:"+actor))
		if e != nil {
			return e
		}
		if n > 40 {
			return events.Fail(apperror.RateLimited)
		}
		now, e := q.Clock(ctx)
		if e != nil {
			return e
		}
		hostAction := in.Action == "edit" || in.Action == "reschedule" || in.Action == "publish" || in.Action == "cancel" || in.Action == "start" || in.Action == "complete" || in.Action == "slot" || in.Action == "cancel_slot" || in.Action == "invite" || in.Action == "uninvite" || in.Action == "approve" || in.Action == "reject"
		if hostAction && v.OwnerID != actor && !staff {
			return events.Fail(apperror.Forbidden)
		}
		if in.Revision > 0 && v.Revision != in.Revision {
			return events.Fail(apperror.Conflict)
		}
		next := v.State
		delta := int64(0)
		changedSchedule := false
		if in.Action == "create" || in.Action == "edit" || in.Action == "reschedule" {
			d := *in.Details
			if !d.Valid(now.Time) {
				return events.Fail(apperror.ValidationFailed)
			}
			if in.Action != "create" {
				next, e = events.Next(v.State, in.Action)
				if e != nil {
					return e
				}
				if in.Action == "edit" && v.State != "draft" && (!d.Start.Equal(v.StartsAt.Time) || !d.End.Equal(v.EndsAt.Time) || d.RoomType != v.RoomType || d.Visibility != v.Visibility || d.Capacity != v.Capacity) {
					return events.Fail(apperror.Conflict)
				}
			}
			enabled, e := q.CategoryEnabled(ctx, d.Category)
			if e != nil {
				return e
			}
			if !enabled {
				return events.Fail(apperror.Conflict)
			}
			owner := actor
			if id != "" {
				owner = v.OwnerID
			}
			if e = s.live.CheckEventHost(ctx, tx, owner, d.RoomType, d.Capacity); e != nil {
				return e
			}
			if d.Poster != "" {
				if _, e = q.Asset(ctx, eventssql.AssetParams{ID: d.Poster, OwnerID: owner}); e != nil {
					return events.Fail(apperror.ValidationFailed)
				}
			} else if id != "" && v.State != "draft" {
				return events.Fail(apperror.ValidationFailed)
			}
			b, e := json.Marshal(d)
			if e != nil {
				return e
			}
			if in.Action == "create" {
				v, e = q.Add(ctx, eventssql.AddParams{ID: access.ID(), Owner: actor, Details: string(b)})
				if e != nil {
					return e
				}
				id = v.ID
				next = v.State
				if e = s.audience(ctx, q, v, actor, "going", true, true); e != nil {
					return e
				}
			} else {
				if e = q.Edit(ctx, eventssql.EditParams{ID: id, Details: string(b)}); e != nil {
					return e
				}
				if in.Action == "reschedule" {
					changedSchedule = true
					delta = 1
					if e = q.CancelSlots(ctx, eventssql.CancelSlotsParams{EventID: id}); e != nil {
						return e
					}
					if e = q.CancelBookings(ctx, eventssql.CancelBookingsParams{EventID: id}); e != nil {
						return e
					}
					if e = q.CancelAudience(ctx, eventssql.CancelAudienceParams{EventID: id, AccountID: v.OwnerID}); e != nil {
						return e
					}
				}
			}
		} else {
			switch in.Action {
			case "publish", "cancel", "start", "complete":
				next, e = events.Next(v.State, in.Action)
				if e != nil {
					return e
				}
				if in.Action == "publish" || in.Action == "start" {
					enabled, e := q.CategoryEnabled(ctx, v.Category)
					if e != nil {
						return e
					}
					if !enabled {
						return events.Fail(apperror.Conflict)
					}
					if e = s.live.CheckEventHost(ctx, tx, v.OwnerID, v.RoomType, v.Capacity); e != nil {
						return e
					}
					if !v.PosterAssetID.Valid {
						return events.Fail(apperror.Conflict)
					}
					if _, e = q.Asset(ctx, eventssql.AssetParams{ID: v.PosterAssetID.String, OwnerID: v.OwnerID}); e != nil {
						return events.Fail(apperror.Conflict)
					}
				}
				if in.Action == "publish" {
					if !now.Time.Before(v.StartsAt.Time) {
						return events.Fail(apperror.Conflict)
					}
					changedSchedule = true
				}
				if in.Action == "start" {
					used, e := q.RoomUsed(ctx, eventssql.RoomUsedParams{Room: in.Room, Event: id})
					if e != nil {
						return e
					}
					if used {
						return events.Fail(apperror.Conflict)
					}
					room, e := q.Room(ctx, in.Room)
					if e != nil {
						return e
					}
					if now.Time.Before(v.StartsAt.Time) || !now.Time.Before(v.EndsAt.Time) || room.OwnerID != v.OwnerID || room.Kind != v.RoomType || room.State != "open" || room.Capacity < v.Capacity || v.Visibility == "invite_only" && room.Visibility == "public" {
						return events.Fail(apperror.Conflict)
					}
				}
				if in.Action == "cancel" || in.Action == "complete" {
					changedSchedule = true
					delta = 1
					if in.Action == "cancel" {
						if e = q.CancelSlots(ctx, eventssql.CancelSlotsParams{EventID: id}); e != nil {
							return e
						}
						if e = q.CancelBookings(ctx, eventssql.CancelBookingsParams{EventID: id}); e != nil {
							return e
						}
					}
				}
			case "slot", "cancel_slot":
				if v.State != "draft" && v.State != "published" && v.State != "rescheduled" || !now.Time.Before(v.StartsAt.Time) {
					return events.Fail(apperror.Conflict)
				}
				if in.Action == "slot" {
					end := in.SlotStart.Add(time.Duration(in.Duration) * time.Minute)
					if in.SlotStart.Before(v.StartsAt.Time) || end.After(v.EndsAt.Time) {
						return events.Fail(apperror.ValidationFailed)
					}
					count, e := q.SlotCount(ctx, id)
					if e != nil {
						return e
					}
					over, e := q.SlotOverlap(ctx, eventssql.SlotOverlapParams{EventID: id, StartsAt: ts(in.SlotStart), EndsAt: ts(end)})
					if e != nil {
						return e
					}
					if count >= events.MaxSlots || over {
						return events.Fail(apperror.Conflict)
					}
					sid := access.ID()
					if e = q.AddSlot(ctx, eventssql.AddSlotParams{ID: sid, EventID: id, Title: in.SlotTitle, StartsAt: ts(in.SlotStart), EndsAt: ts(end), Capacity: in.SlotCapacity}); e != nil {
						return e
					}
					out.Slot = &sid
				} else {
					if _, e = q.Slot(ctx, eventssql.SlotParams{ID: in.Slot, EventID: id}); e != nil {
						return e
					}
					if e = q.CancelSlots(ctx, eventssql.CancelSlotsParams{EventID: id, Slot: in.Slot}); e != nil {
						return e
					}
					if e = q.CancelBookings(ctx, eventssql.CancelBookingsParams{EventID: id, Slot: in.Slot}); e != nil {
						return e
					}
					if e = s.notice(ctx, tx, q, v, "schedule_changed", "", now.Time); e != nil {
						return e
					}
				}
			case "request", "approve", "reject", "cancel_booking":
				if e = s.booking(ctx, tx, q, u, v, in, now.Time, &out, staff); e != nil {
					return e
				}
			case "invite", "uninvite":
				if v.State != "published" && v.State != "rescheduled" || !now.Time.Before(v.StartsAt.Time) || in.Target == actor {
					return events.Fail(apperror.Conflict)
				}
				if in.Action == "invite" {
					ok, e := q.Pair(ctx, eventssql.PairParams{Viewer: actor, Peer: in.Target})
					if e != nil {
						return e
					}
					if !ok {
						return events.Fail(apperror.Forbidden)
					}
					if e = s.live.CheckEventParticipant(ctx, tx, in.Target); e != nil {
						return e
					}
					if e = s.audience(ctx, q, v, in.Target, "none", true, true); e != nil {
						return e
					}
					if e = s.notice(ctx, tx, q, v, "invitation", in.Target, now.Time); e != nil {
						return e
					}
				} else {
					if e = s.audience(ctx, q, v, in.Target, "none", false, true); e != nil {
						return e
					}
				}
			case "rsvp":
				if v.State != "published" && v.State != "rescheduled" || !now.Time.Before(v.StartsAt.Time) {
					return events.Fail(apperror.Conflict)
				}
				if in.RSVP != "going" {
					approved, e := q.HasApproval(ctx, eventssql.HasApprovalParams{EventID: id, AccountID: actor})
					if e != nil {
						return e
					}
					if approved {
						return events.Fail(apperror.Conflict)
					}
				}
				if actor == v.OwnerID && in.RSVP != "going" {
					return events.Fail(apperror.Conflict)
				}
				if e = s.audience(ctx, q, v, actor, in.RSVP, false, false); e != nil {
					return e
				}
			}
		}
		if in.Action != "create" {
			v, e = q.Transition(ctx, eventssql.TransitionParams{ID: id, State: next, ScheduleDelta: delta, Room: in.Room})
			if e != nil {
				return e
			}
		}
		if changedSchedule {
			if e = q.CancelNotices(ctx, id); e != nil {
				return e
			}
			if v.State == "published" || v.State == "rescheduled" {
				for _, m := range []int{15, 1} {
					at := v.StartsAt.Time.Add(-time.Duration(m) * time.Minute)
					if at.After(now.Time) {
						kind := "reminder_1m"
						if m == 15 {
							kind = "reminder_15m"
						}
						if e = s.notice(ctx, tx, q, v, kind, "", at); e != nil {
							return e
						}
					}
				}
			}
		}
		if in.Action == "reschedule" || in.Action == "edit" || in.Action == "cancel" || in.Action == "start" || in.Action == "complete" {
			kind := "schedule_changed"
			switch in.Action {
			case "cancel":
				kind = "canceled"
			case "start":
				kind = "live"
			case "complete":
				kind = "completed"
			}
			if e = s.notice(ctx, tx, q, v, kind, "", now.Time); e != nil {
				return e
			}
		}
		out.Event = v.ID
		out.State = v.State
		out.Revision = v.Revision
		if e = audit(ctx, q, actor, id, in.Action, in.Reason, map[string]any{"command": in, "result": out}); e != nil {
			return e
		}
		if staff {
			correlation := requestmeta.ID(ctx)
			if correlation == "" {
				correlation = access.ID()
			}
			if e = u.Audit(ctx, access.Audit{Actor: actor, Target: id, Action: permission, Reason: in.Reason, Correlation: correlation, Fields: []string{"event_state"}}); e != nil {
				return e
			}
		}
		b, e := json.Marshal(out)
		if e != nil {
			return e
		}
		return q.SaveCommand(ctx, eventssql.SaveCommandParams{ActorID: actor, Key: key, Fingerprint: fp, Result: string(b)})
	}))
	return
}
func (s *Store) audience(ctx context.Context, q *eventssql.Queries, v eventssql.AppScheduledEvent, a, rsvp string, invite, setInvite bool) error {
	old, e := q.Attendee(ctx, eventssql.AttendeeParams{EventID: v.ID, AccountID: a})
	exists := e == nil
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	n, e := q.Audience(ctx, v.ID)
	if e != nil {
		return e
	}
	if !exists && n.Total >= events.MaxAudience || rsvp == "going" && old.Rsvp != "going" && n.Going >= v.Capacity {
		return events.Fail(apperror.Conflict)
	}
	if setInvite && invite && exists {
		rsvp = old.Rsvp
	}
	return q.SetAudience(ctx, eventssql.SetAudienceParams{EventID: v.ID, AccountID: a, Rsvp: rsvp, Invited: invite, SetInvite: setInvite})
}
