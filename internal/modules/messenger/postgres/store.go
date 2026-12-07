// Package postgres composes Messenger in Social's existing security/pair locks.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/intents"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	identitypg "github.com/Faysal9991/mega-backend/internal/modules/identity/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity/postgres/identitysql"
	"github.com/Faysal9991/mega-backend/internal/modules/messenger"
	"github.com/Faysal9991/mega-backend/internal/modules/messenger/postgres/messengersql"
	projection "github.com/Faysal9991/mega-backend/internal/modules/packages/postgres/projection"
	socialpg "github.com/Faysal9991/mega-backend/internal/modules/social/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/social/postgres/socialsql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"math"
	"strconv"
	"strings"
	"time"
)

type Store struct {
	pool     *pgxpool.Pool
	guard    *socialpg.Store
	identity *identitypg.Repository
	limits   messenger.Limits
	budget   time.Duration
}

func New(pool *pgxpool.Pool, budget time.Duration, limits messenger.Limits) (*Store, error) {
	if !limits.Valid() {
		return nil, messenger.Fail(apperror.ServiceUnavailable)
	}
	g, e := socialpg.New(pool, budget)
	if e != nil {
		return nil, e
	}
	i, e := identitypg.New(pool)
	if e != nil {
		return nil, e
	}
	return &Store{pool, g, i, limits, budget}, nil
}
func safe(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return messenger.Fail(apperror.NotFound)
	}
	return access.Safe(e)
}
func (s *Store) Ready(ctx context.Context) error {
	ok, e := messengersql.New(s.pool).Ready(ctx)
	if e != nil || !ok.Bool {
		return messenger.Fail(apperror.ServiceUnavailable)
	}
	return nil
}
func (s *Store) within(ctx context.Context, c access.Credentials, id string, friends bool, fn func(context.Context, pgx.Tx, *messengersql.Queries, string, messengersql.ConversationRow) error) error {
	if id != "" && !access.ValidID(id) {
		return messenger.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	target := ""
	if id != "" {
		if len(c.Access) != 43 || !identity.ValidInstallation(c.Installation) {
			return messenger.Fail(apperror.Unauthenticated)
		}
		p, e := s.identity.Access(ctx, identity.Digest(c.Access), c.Installation)
		if errors.Is(e, identity.ErrMissing) {
			return messenger.Fail(apperror.Unauthenticated)
		}
		if e != nil {
			return safe(e)
		}
		target, e = messengersql.New(s.pool).Discover(ctx, messengersql.DiscoverParams{Actor: p.Account.ID, ID: id})
		if e != nil {
			return safe(e)
		}
	}
	authorize := s.guard.Authorized
	if !friends {
		authorize = s.guard.AuthorizedSafety
	}
	return safe(authorize(ctx, c, target, func(ctx context.Context, tx pgx.Tx, a string) error {
		q := messengersql.New(tx)
		var conv messengersql.ConversationRow
		if id != "" {
			var e error
			conv, e = q.Conversation(ctx, messengersql.ConversationParams{ID: id, Column2: a})
			if e != nil {
				return e
			}
			if friends {
				ok, e := q.Allowed(ctx, messengersql.AllowedParams{Viewer: a, Conversation: id})
				if e != nil {
					return e
				}
				if !ok {
					return messenger.Fail(apperror.Forbidden)
				}
			}
		}
		return fn(ctx, tx, q, a, conv)
	}))
}
func (s *Store) Open(ctx context.Context, c access.Credentials, peer string) (out messenger.Result, err error) {
	if !access.ValidID(peer) {
		return out, messenger.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	err = safe(s.guard.Authorized(ctx, c, peer, func(ctx context.Context, tx pgx.Tx, a string) error {
		if a == peer {
			return messenger.Fail(apperror.ValidationFailed)
		}
		q := messengersql.New(tx)
		v, e := q.Open(ctx, messengersql.OpenParams{ID: access.ID(), Actor: a, Peer: peer})
		if e != nil {
			return e
		}
		ok, e := q.Allowed(ctx, messengersql.AllowedParams{Viewer: a, Conversation: v.ID})
		if e != nil {
			return e
		}
		if !ok {
			return messenger.Fail(apperror.Forbidden)
		}
		if e = q.AddMembers(ctx, v.ID); e != nil {
			return e
		}
		out.ConversationID = v.ID
		return nil
	}))
	return
}
func peer(v messengersql.ConversationRow, a string) string {
	if v.LowID == a {
		return v.HighID
	}
	return v.LowID
}
func (s *Store) Command(ctx context.Context, c access.Credentials, id, key string, in messenger.Command) (out messenger.Result, err error) {
	if !in.Validate(s.limits) || !access.ValidCorrelation(key) || len(key) > 64 {
		return out, messenger.Fail(apperror.ValidationFailed)
	}
	b, e := json.Marshal(in)
	if e != nil {
		return out, safe(e)
	}
	fingerprint := identity.Digest(id + ":" + string(b))
	err = s.within(ctx, c, id, in.Action != "report" && in.Action != "delete_self", func(ctx context.Context, tx pgx.Tx, q *messengersql.Queries, a string, v messengersql.ConversationRow) error {
		prior, e := q.Command(ctx, messengersql.CommandParams{ActorID: a, Key: key})
		if e == nil {
			if prior.Fingerprint != fingerprint {
				return messenger.Fail(apperror.Conflict)
			}
			return json.Unmarshal(prior.Result, &out)
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		out.ConversationID = id
		p := peer(v, a)
		kind := ""
		message := ""
		var m messengersql.AppMessengerMessage
		if in.MessageID != "" {
			m, e = q.Message(ctx, messengersql.MessageParams{ConversationID: id, ID: in.MessageID, Actor: a, ShowHidden: in.Action == "delete_self" || in.Action == "delete_everyone" || in.Action == "report"})
			if e != nil {
				return e
			}
			out.MessageID = m.ID
			out.Sequence = m.Seq
			out.Revision = m.Revision
		}
		switch in.Action {
		case "send":
			n, e := identitysql.New(tx).Rate(ctx, identity.Digest("messenger-send:"+a))
			if e != nil {
				return e
			}
			if n > s.limits.SendsPerMinute {
				return messenger.Fail(apperror.RateLimited)
			}
			member, e := q.Member(ctx, messengersql.MemberParams{ConversationID: id, AccountID: p})
			if e != nil {
				return e
			}
			if member.Unread >= int64(s.limits.Unread) {
				return messenger.Fail(apperror.RateLimited)
			}
			if in.ReplyID != "" {
				reply, e := q.Message(ctx, messengersql.MessageParams{ConversationID: id, ID: in.ReplyID, Actor: a})
				if e != nil {
					return e
				}
				if reply.Deleted {
					return messenger.Fail(apperror.Conflict)
				}
			}
			if in.AssetID != "" {
				if _, e = q.Attachment(ctx, messengersql.AttachmentParams{ID: in.AssetID, OwnerID: a}); e != nil {
					return messenger.Fail(apperror.Forbidden)
				}
			}
			seq, e := q.AllocateMessage(ctx, id)
			if e != nil {
				return e
			}
			message = access.ID()
			sent, e := q.AddMessage(ctx, messengersql.AddMessageParams{ID: message, ConversationID: id, Seq: seq, SenderID: a, Body: in.Text, Asset: in.AssetID, Reply: in.ReplyID})
			if e != nil {
				return e
			}
			out.SentAt = stamp(sent.CreatedAt)

			if e = q.Pending(ctx, messengersql.PendingParams{ConversationID: id, Recipient: p, Seq: seq}); e != nil {
				return e
			}
			if e = q.IncrementUnread(ctx, messengersql.IncrementUnreadParams{ConversationID: id, AccountID: p}); e != nil {
				return e
			}
			out.MessageID = message
			out.Sequence = seq
			out.Revision = 1
			kind = "message_sent"
		case "delivered", "seen":
			if in.ThroughSeq > v.NextSeq {
				return messenger.Fail(apperror.ValidationFailed)
			}
			seen := in.Action == "seen"
			member, e := q.Member(ctx, messengersql.MemberParams{ConversationID: id, AccountID: a})
			if e != nil {
				return e
			}
			if e = q.DeviceMarker(ctx, messengersql.DeviceMarkerParams{ConversationID: id, AccountID: a, InstallationID: c.Installation, ThroughSeq: in.ThroughSeq, Seen: seen}); e != nil {
				return e
			}
			if e = q.ReceiptMessages(ctx, messengersql.ReceiptMessagesParams{ConversationID: id, Seen: seen, Actor: a, ThroughSeq: in.ThroughSeq}); e != nil {
				return e
			}
			if e = q.ReceiptMarker(ctx, messengersql.ReceiptMarkerParams{ConversationID: id, AccountID: a, ThroughSeq: in.ThroughSeq, Seen: seen}); e != nil {
				return e
			}
			if seen {
				if e = q.ClearPending(ctx, messengersql.ClearPendingParams{ConversationID: id, AccountID: a, ThroughSeq: in.ThroughSeq}); e != nil {
					return e
				}
			}
			out.Sequence = in.ThroughSeq
			if in.ThroughSeq > member.DeliveredSeq || seen && in.ThroughSeq > member.SeenSeq {
				kind = "messages_" + in.Action
			}
		case "edit", "delete_everyone":
			if m.SenderID != a {
				return messenger.Fail(apperror.Forbidden)
			}
			if m.Deleted || m.Revision != in.Revision {
				return messenger.Fail(apperror.Conflict)
			}
			if in.Action == "edit" {
				if e = q.SaveEdit(ctx, m.ID); e != nil {
					return e
				}
				if e = q.Edit(ctx, messengersql.EditParams{ID: m.ID, Body: in.Text}); e != nil {
					return e
				}
				kind = "message_edited"
			} else {
				if e = q.DeleteEveryone(ctx, m.ID); e != nil {
					return e
				}
				if e = q.RedactEdits(ctx, m.ID); e != nil {
					return e
				}
				if e = q.RemovePending(ctx, messengersql.RemovePendingParams{ConversationID: id, Seq: m.Seq, Actor: a, Everyone: true}); e != nil {
					return e
				}
				if m.AssetID.Valid {
					if e = intents.Enqueue(ctx, tx, access.ID(), "media_gc", m.AssetID.String+":"+m.ID, map[string]string{"asset_id": m.AssetID.String}, time.Now().Add(24*time.Hour)); e != nil {
						return e
					}
				}
				kind = "message_deleted"
			}
			out.Revision = m.Revision + 1
			message = m.ID
		case "delete_self":
			if e = q.Hide(ctx, messengersql.HideParams{ConversationID: id, MessageID: m.ID, AccountID: a}); e != nil {
				return e
			}
			if e = q.RemovePending(ctx, messengersql.RemovePendingParams{ConversationID: id, Seq: m.Seq, Actor: a}); e != nil {
				return e
			}
			kind = "message_hidden"
			message = m.ID
		case "react":
			if m.Deleted {
				return messenger.Fail(apperror.Conflict)
			}
			if in.Emoji == "" {
				e = q.RemoveReaction(ctx, messengersql.RemoveReactionParams{MessageID: m.ID, ActorID: a})
			} else {
				e = q.Reaction(ctx, messengersql.ReactionParams{ConversationID: id, MessageID: m.ID, ActorID: a, Emoji: in.Emoji})
			}
			if e != nil {
				return e
			}
			kind = "reaction_updated"
			message = m.ID
		case "report":
			out.ReportID, e = q.Report(ctx, messengersql.ReportParams{ID: access.ID(), ConversationID: id, ActorID: a, Reason: in.Reason, Message: in.MessageID})
			if e != nil {
				return e
			}
		}
		if kind != "" {
			ev, e := q.Event(ctx, id)
			if e != nil {
				return e
			}
			out.EventID = access.ID()
			if e = q.SaveEvent(ctx, messengersql.SaveEventParams{ID: out.EventID, ConversationID: id, Revision: ev.Revision, EventType: kind, ActorID: a, Message: message}); e != nil {
				return e
			}
			if e = q.Activity(ctx, messengersql.ActivityParams{ConversationID: id, Activity: ev.Activity}); e != nil {
				return e
			}
			recipients := []string{v.LowID, v.HighID}
			if kind == "message_hidden" {
				recipients = []string{a}
			}
			for _, recipient := range recipients {
				if e = q.Notify(ctx, messengersql.NotifyParams{ID: access.ID(), AccountID: recipient, Reference: out.EventID, Actor: a, Conversation: id, EventType: kind}); e != nil {
					return e
				}
			}
		}
		result, e := json.Marshal(out)
		if e != nil {
			return e
		}
		return q.SaveCommand(ctx, messengersql.SaveCommandParams{ActorID: a, Key: key, Fingerprint: fingerprint, Result: string(result)})
	})
	return
}
func stamp(v pgtype.Timestamptz) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time.UTC()
	return &t
}
func cursorInt(raw string, empty int64) (int64, error) {
	if raw == "" {
		return empty, nil
	}
	if len(raw) > 19 || strings.Trim(raw, "0123456789") != "" {
		return 0, messenger.Fail(apperror.ValidationFailed)
	}
	v, e := strconv.ParseInt(raw, 10, 64)
	if e != nil || v < 1 {
		return 0, messenger.Fail(apperror.ValidationFailed)
	}
	return v, nil
}
func (s *Store) List(ctx context.Context, c access.Credentials, resource, cursor string, limit int) (out messenger.Page, err error) {
	if limit < 1 || limit > s.limits.Page {
		return out, messenger.Fail(apperror.ValidationFailed)
	}
	parts := strings.Split(resource, "/")
	id := ""
	kind := "conversations"
	if len(parts) == 2 {
		id = parts[0]
		kind = parts[1]
		if kind != "messages" && kind != "events" {
			return out, messenger.Fail(apperror.ValidationFailed)
		}
	} else if resource != "conversations" {
		return out, messenger.Fail(apperror.ValidationFailed)
	}
	before := int64(math.MaxInt64)
	afterID := strings.Repeat("f", 32)
	var e error
	if kind == "conversations" && cursor != "" {
		v := strings.Split(cursor, ":")
		if len(v) != 2 || !access.ValidID(v[1]) {
			return out, messenger.Fail(apperror.ValidationFailed)
		}
		before, e = cursorInt(v[0], 0)
		afterID = v[1]
	} else {
		initial := int64(math.MaxInt64)
		if kind == "events" {
			initial = 0
		}
		before, e = cursorInt(cursor, initial)
	}
	if e != nil {
		return out, e
	}
	err = s.within(ctx, c, id, true, func(ctx context.Context, tx pgx.Tx, q *messengersql.Queries, a string, conv messengersql.ConversationRow) error {
		if id != "" {
			v := conv.Revision
			out.Revision = &v
		}
		if kind == "conversations" {
			rows, e := q.Conversations(ctx, messengersql.ConversationsParams{Actor: a, BeforeActivity: before, BeforeID: afterID, PageLimit: int32(limit + 1)})
			if e != nil {
				return e
			}
			items := []map[string]any{}
			if len(rows) > limit {
				rows = rows[:limit]
				out.More = true
				v := rows[len(rows)-1]
				n := strconv.FormatInt(v.Activity, 10) + ":" + v.ID
				out.Next = &n
			}
			for _, v := range rows {
				items = append(items, map[string]any{"conversation_id": v.ID, "peer_id": v.PeerID, "unread_count": v.Unread, "delivered_sequence": v.DeliveredSeq, "seen_sequence": v.SeenSeq, "preview": v.Preview, "last_message_sequence": v.LastSeq, "deleted": v.Deleted})
			}
			out.Items = items
			return nil
		}
		if kind == "events" {
			rows, e := q.Events(ctx, messengersql.EventsParams{ConversationID: id, Actor: a, AfterRevision: before, PageLimit: int32(limit + 1)})
			if e != nil {
				return e
			}
			items := []map[string]any{}
			if len(rows) > limit {
				rows = rows[:limit]
				out.More = true
				n := strconv.FormatInt(rows[len(rows)-1].Revision, 10)
				out.Next = &n
			}
			for _, v := range rows {
				item := map[string]any{"event_id": v.ID, "revision": v.Revision, "type": v.EventType, "message_id": v.MessageID, "actor_id": v.ActorID, "created_at": v.CreatedAt.Time.UTC()}
				if v.CallID != "" {
					item["call_id"] = v.CallID
				}
				items = append(items, item)
			}
			out.Items = items
			return nil
		}
		rows, e := q.History(ctx, messengersql.HistoryParams{Conversation: id, BeforeSeq: before, Actor: a, PageLimit: int32(limit + 1)})
		if e != nil {
			return e
		}
		items := []messenger.Message{}
		if len(rows) > limit {
			rows = rows[:limit]
			out.More = true
			n := strconv.FormatInt(rows[len(rows)-1].Seq, 10)
			out.Next = &n
		}
		// JSON HTML/control escaping can expand text sixfold. Reserve256KiB
		// for metadata/visuals so legitimate maximal text never exceeds the
		// central1MiB envelope budget; continuation resumes before the last item.
		bytesUsed := 0
		for i, v := range rows {
			cost := 6*len(v.Body) + 1024
			if bytesUsed+cost > 768<<10 && len(items) > 0 {
				out.More = true
				n := strconv.FormatInt(rows[i-1].Seq, 10)
				out.Next = &n
				break
			}
			bytesUsed += cost
			items = append(items, messenger.Message{ID: v.ID, Seq: v.Seq, Sender: v.SenderID, Text: v.Body, Asset: v.AssetID, Reply: v.ReplyID, Revision: v.Revision, Deleted: v.Deleted, Created: v.CreatedAt.Time.UTC(), Edited: stamp(v.EditedAt), DeletedAt: stamp(v.DeletedAt), Delivered: stamp(v.DeliveredAt), Seen: stamp(v.SeenAt), Reactions: json.RawMessage(v.Reactions)})
		}
		out.Items = items
		out.Visuals = map[string][]json.RawMessage{}
		for _, account := range []string{conv.LowID, conv.HighID} {
			visuals, e := projection.Visuals(ctx, tx, account)
			if e != nil {
				return e
			}
			chosen := []json.RawMessage{}
			for _, raw := range visuals {
				var v struct {
					Category string `json:"category"`
				}
				if e = json.Unmarshal(raw, &v); e != nil {
					return e
				}
				if v.Category == "badge" || v.Category == "profile_frame" || v.Category == "chat_bubble_frame" || v.Category == "bubble_color" {
					chosen = append(chosen, raw)
				}
			}
			out.Visuals[account] = chosen
		}
		return nil
	})
	return
}
func (s *Store) Typing(ctx context.Context, c access.Credentials, id string, active bool) error {
	return s.within(ctx, c, id, true, func(ctx context.Context, _ pgx.Tx, q *messengersql.Queries, a string, _ messengersql.ConversationRow) error {
		if active {
			return q.Typing(ctx, messengersql.TypingParams{ConversationID: id, ActorID: a, Ttl: int32(s.limits.TypingTTL / time.Second)})
		}
		return q.StopTyping(ctx, messengersql.StopTypingParams{ConversationID: id, ActorID: a})
	})
}
func (s *Store) Presence(ctx context.Context, c access.Credentials, id string) (out messenger.Presence, err error) {
	err = s.within(ctx, c, id, true, func(ctx context.Context, tx pgx.Tx, q *messengersql.Queries, a string, v messengersql.ConversationRow) error {
		p := peer(v, a)
		privacy, e := socialsql.New(tx).Privacy(ctx, p)
		if e != nil {
			return e
		}
		if privacy.Presence != "friends" {
			return nil
		}
		status, e := q.Presence(ctx, p)
		out.Online = status.Online
		out.LastSeen = stamp(status.LastSeenAt)
		return e
	})
	return
}
func (s *Store) Attachment(ctx context.Context, c access.Credentials, id, message string) (asset string, err error) {
	if !access.ValidID(message) {
		return "", messenger.Fail(apperror.ValidationFailed)
	}
	err = s.within(ctx, c, id, true, func(ctx context.Context, _ pgx.Tx, q *messengersql.Queries, a string, _ messengersql.ConversationRow) error {
		m, e := q.Message(ctx, messengersql.MessageParams{ConversationID: id, ID: message, Actor: a})
		if e != nil {
			return e
		}
		if m.Deleted || !m.AssetID.Valid {
			return messenger.Fail(apperror.NotFound)
		}
		asset = m.AssetID.String
		return nil
	})
	return
}

// TypingSnapshot runs only in Realtime's already authenticated short transaction.
func (s *Store) TypingSnapshot(ctx context.Context, tx pgx.Tx, actor string) ([]json.RawMessage, error) {
	rows, e := messengersql.New(tx).TypingSnapshot(ctx, actor)
	if e != nil {
		return nil, e
	}
	out := []json.RawMessage{}
	for _, v := range rows {
		raw, e := json.Marshal(map[string]any{"conversation_id": v.ConversationID, "actor_id": v.ActorID, "expires_at": v.ExpiresAt.Time.UTC()})
		if e != nil {
			return nil, e
		}
		out = append(out, raw)
	}
	return out, nil
}

var _ messenger.Store = (*Store)(nil)
