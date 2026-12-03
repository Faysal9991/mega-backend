package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	accesspg "github.com/Faysal9991/mega-backend/internal/modules/access/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/intents"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/live/postgres/commentread"
	"github.com/Faysal9991/mega-backend/internal/modules/live/postgres/livesql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"strconv"
)

func commentGate(ctx context.Context, tx pgx.Tx, u access.Unit, roomID, session, action string, posting bool) error {
	q := livesql.New(tx)
	r, e := q.Room(ctx, roomID)
	if e != nil {
		return e
	}
	if r.State != "open" || r.SessionID != session {
		return live.Fail(apperror.Conflict)
	}
	banned, e := q.LiveRestricted(ctx, u.Actor())
	if e != nil {
		return e
	}
	if banned {
		return live.Fail(apperror.Forbidden)
	}
	powers, e := accesspg.Resolve(ctx, tx, u.Actor(), roomID)
	if e != nil {
		return e
	}
	if !powers.Allows("room.enter") || action != "" && !powers.Allows(action) {
		return live.Fail(apperror.Forbidden)
	}
	if action == "" {
		m, e := q.Member(ctx, livesql.MemberParams{RoomID: roomID, AccountID: u.Actor()})
		if e != nil {
			return e
		}
		if m.State != "active" || m.Hidden {
			return live.Fail(apperror.Forbidden)
		}
		if posting {
			muted, e := q.CommentMuted(ctx, livesql.CommentMutedParams{RoomID: roomID, SessionID: session, AccountID: u.Actor()})
			if e != nil {
				return e
			}
			if muted {
				return live.Fail(apperror.Forbidden)
			}
		}
	}
	return nil
}
func (r *Repository) CommentCommand(ctx context.Context, c access.Credentials, in live.CommentCommand) (out live.CommentEvent, err error) {
	if e := in.Validate(); e != nil {
		return out, e
	}
	ctx, cancel := context.WithTimeout(ctx, r.limits.DatabaseTimeout)
	defer cancel()
	b, e := json.Marshal(in)
	if e != nil {
		return out, safe(e)
	}
	sum := sha256.Sum256(b)
	fp := hex.EncodeToString(sum[:])
	action := ""
	if in.Kind == "comment.deleted" {
		action = live.CommentDelete
	}
	if in.Kind == "comment.muted" || in.Kind == "comment.unmuted" {
		action = live.CommentMute
	}
	err = r.guard.Authorized(ctx, c, "", false, "", func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		q := livesql.New(tx)
		if e := q.CommentRoomLock(ctx, in.RoomID); e != nil {
			return e
		}
		if e := commentGate(ctx, tx, u, in.RoomID, in.SessionID, action, in.Kind == "comment.created"); e != nil {
			return e
		}
		target := in.Target
		if action != "" {
			if in.Kind == "comment.deleted" {
				v, e := q.Comment(ctx, livesql.CommentParams{ID: in.Target, RoomID: in.RoomID, SessionID: in.SessionID})
				if e != nil {
					return e
				}
				target = v.SenderID
			}
			m, e := q.Member(ctx, livesql.MemberParams{RoomID: in.RoomID, AccountID: target})
			if e != nil {
				return e
			}
			room, e := q.Room(ctx, in.RoomID)
			if e != nil {
				return e
			}
			if target != u.Actor() {
				if e = protect(ctx, tx, target, false); e != nil {
					return e
				}
				if u.Actor() != room.OwnerID && !u.Effective().Allows(action) && (target == room.OwnerID || m.Role == "co_host" || m.Role == "moderator") {
					return live.Fail(apperror.Forbidden)
				}
			}
		}
		prior, e := q.CommentExisting(ctx, livesql.CommentExistingParams{ActorID: u.Actor(), RoomID: in.RoomID, SessionID: in.SessionID, Key: in.Key})
		if e == nil {
			if prior.Fingerprint != fp {
				return live.Fail(apperror.Conflict)
			}
			var stored struct {
				ID string `json:"event_id"`
			}
			if e = json.Unmarshal(prior.Result, &stored); e != nil {
				return e
			}
			ev, e := q.CommentEventByID(ctx, stored.ID)
			if e != nil {
				return e
			}
			items, e := commentread.Events(ctx, tx, []livesql.AppLiveCommentEvent{ev})
			if e != nil {
				return e
			}
			if len(items) == 0 {
				current, e := q.Comment(ctx, livesql.CommentParams{ID: ev.CommentID.String, RoomID: in.RoomID, SessionID: in.SessionID})
				if e != nil {
					return e
				}
				tombstone, e := q.CommentEventByID(ctx, current.EventID)
				if e != nil {
					return e
				}
				latest, e := commentread.Events(ctx, tx, []livesql.AppLiveCommentEvent{tombstone})
				if e != nil {
					return e
				}
				if len(latest) != 1 {
					return live.Fail(apperror.Conflict)
				}
				out = latest[0]
			} else {
				out = items[0]
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if e = intents.PruneExpiredComments(ctx, tx, in.RoomID); e != nil {
			return e
		}
		if e = q.CommentPruneCommands(ctx, in.RoomID); e != nil {
			return e
		}
		if e = q.CommentPruneEvents(ctx, in.RoomID); e != nil {
			return e
		}
		if e = q.CommentPruneRows(ctx, in.RoomID); e != nil {
			return e
		}
		quota, e := q.CommentQuota(ctx, livesql.CommentQuotaParams{RoomID: in.RoomID, ActorID: u.Actor(), Body: in.Text})
		if e != nil {
			return e
		}
		limits := r.limits.Comments.Effective()
		if quota.RoomCount >= 10000 || in.Kind == "comment.created" && (quota.ActorCount >= int64(limits.PerMinute) || quota.BurstCount >= int64(limits.Burst) || quota.Duplicate) {
			return live.Fail(apperror.RateLimited)
		}
		if in.Kind == "comment.created" {
			n, e := q.CommentRoomCount(ctx, in.RoomID)
			if e != nil {
				return e
			}
			if n >= 1000 {
				return live.Fail(apperror.RateLimited)
			}
		}
		if in.Kind == "comment.muted" {
			n, e := q.CommentMuteCount(ctx, in.RoomID)
			if e != nil {
				return e
			}
			if n >= 1000 {
				already, e := q.CommentMuted(ctx, livesql.CommentMutedParams{RoomID: in.RoomID, SessionID: in.SessionID, AccountID: target})
				if e != nil {
					return e
				}
				if !already {
					return live.Fail(apperror.RateLimited)
				}
			}
		}
		seq, e := q.CommentSequence(ctx, livesql.CommentSequenceParams{RoomID: in.RoomID, SessionID: in.SessionID})
		if e != nil {
			return e
		}
		id := access.ID()
		commentID := pgtype.Text{}
		if in.Kind == "comment.created" {
			commentID = pgtype.Text{String: id, Valid: true}
			e = q.InsertComment(ctx, livesql.InsertCommentParams{ID: id, RoomID: in.RoomID, SessionID: in.SessionID, SenderID: u.Actor(), Body: in.Text, Visuals: "[]", EventID: id, Sequence: seq})
		} else if in.Kind == "comment.deleted" {
			commentID = pgtype.Text{String: in.Target, Valid: true}
			e = q.DeleteComment(ctx, livesql.DeleteCommentParams{ID: in.Target, EventID: id, Sequence: seq})
		} else if in.Kind == "comment.muted" {
			e = q.SetCommentMute(ctx, livesql.SetCommentMuteParams{RoomID: in.RoomID, SessionID: in.SessionID, AccountID: target})
		} else {
			e = q.ClearCommentMute(ctx, livesql.ClearCommentMuteParams{RoomID: in.RoomID, SessionID: in.SessionID, AccountID: target})
		}
		if e != nil {
			return e
		}
		sender := u.Actor()
		if action != "" {
			sender = target
			if e = audit(ctx, u, target, in.Kind, in.Reason, "room:"+in.RoomID, "session:"+in.SessionID, "comment:"+in.Target, "event:"+id); e != nil {
				return e
			}
		}
		if e = q.CommentEvent(ctx, livesql.CommentEventParams{ID: id, RoomID: in.RoomID, SessionID: in.SessionID, Sequence: seq, Kind: in.Kind, SenderID: sender, CommentID: commentID, TargetID: target}); e != nil {
			return e
		}
		ev, e := q.CommentEventByID(ctx, id)
		if e != nil {
			return e
		}
		items, e := commentread.Events(ctx, tx, []livesql.AppLiveCommentEvent{ev})
		if e != nil {
			return e
		}
		if len(items) != 1 {
			return live.Fail(apperror.Conflict)
		}
		out = items[0]
		if in.Kind == "comment.created" || in.Kind == "comment.deleted" {
			if e = intents.Enqueue(ctx, tx, id, "room_comment", id, map[string]string{"event_id": id}, ev.CreatedAt.Time); e != nil {
				return e
			}
		}
		result, _ := json.Marshal(map[string]string{"event_id": id})
		return q.SaveCommentCommand(ctx, livesql.SaveCommentCommandParams{ActorID: u.Actor(), RoomID: in.RoomID, SessionID: in.SessionID, Key: in.Key, Fingerprint: fp, Result: string(result)})
	})
	return out, safe(err)
}
func (r *Repository) CommentHistory(ctx context.Context, c access.Credentials, room, session, cursor string, limit int) (out live.CommentPage, err error) {
	after, e := live.CommentHistoryCursor(room, session, cursor, limit)
	if e != nil {
		return out, e
	}

	ctx, cancel := context.WithTimeout(ctx, r.limits.DatabaseTimeout)
	defer cancel()
	err = r.guard.Authorized(ctx, c, "", false, "", func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		if e := commentGate(ctx, tx, u, room, session, "", false); e != nil {
			return e
		}
		rows, e := livesql.New(tx).CommentHistory(ctx, livesql.CommentHistoryParams{RoomID: room, SessionID: session, Sequence: after, PageLimit: int32(limit + 1)})
		if e != nil {
			return e
		}
		out.More = len(rows) > limit
		if out.More {
			rows = rows[:limit]
			out.Next = strconv.FormatInt(rows[len(rows)-1].Sequence, 10)
		}
		out.Events, e = commentread.Events(ctx, tx, rows)
		return e
	})
	return out, safe(err)
}
