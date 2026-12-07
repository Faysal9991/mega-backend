// Package postgres owns private call transactions; provider I/O is elsewhere.
package postgres

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	accesspg "github.com/Faysal9991/mega-backend/internal/modules/access/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/calling"
	"github.com/Faysal9991/mega-backend/internal/modules/calling/postgres/callingsql"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/intents"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	identitypg "github.com/Faysal9991/mega-backend/internal/modules/identity/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/identity/postgres/identitysql"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	messengerpg "github.com/Faysal9991/mega-backend/internal/modules/messenger/postgres"
	socialpg "github.com/Faysal9991/mega-backend/internal/modules/social/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/social/postgres/socialsql"
	"github.com/Faysal9991/mega-backend/internal/modules/wallet"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/requestmeta"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Store struct {
	pool     *pgxpool.Pool
	guard    *socialpg.Store
	staff    *accesspg.Repository
	identity *identitypg.Repository
	enabled  bool
	limits   calling.Limits
	provider live.Provider
	endpoint string
	payments wallet.PrivateCallPayments
}

func New(pool *pgxpool.Pool, enabled bool, l calling.Limits, p live.Provider, endpoint string) (*Store, error) {
	if pool == nil || !l.Valid() || p == nil {
		return nil, calling.Fail(apperror.ServiceUnavailable)
	}
	if enabled && (pool.Config().ConnConfig.Database != "biho_live_test" || pool.Config().ConnConfig.User != "biho_live_test_app") {
		return nil, calling.Fail(apperror.Forbidden)
	}
	g, e := socialpg.New(pool, l.Database)
	if e != nil {
		return nil, e
	}
	a, e := accesspg.New(pool)
	if e != nil {
		return nil, e
	}
	i, e := identitypg.New(pool)
	if e != nil {
		return nil, e
	}
	return &Store{pool: pool, guard: g, staff: a, identity: i, enabled: enabled, limits: l, provider: p, endpoint: strings.Replace(endpoint, "https://", "wss://", 1), payments: wallet.DisabledPrivateCalls{}}, nil
}
func safe(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return calling.Fail(apperror.NotFound)
	}
	return access.Safe(e)
}
func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t.UTC(), Valid: true} }
func ptr(v pgtype.Timestamptz) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time.UTC()
	return &t
}
func dto(v callingsql.AppPrivateCall, now time.Time) calling.Call {
	duration := v.DurationMs
	if v.State == "connected" && v.SegmentStartedAt.Valid {
		duration += max(0, now.Sub(v.SegmentStartedAt.Time).Milliseconds())
	}
	reason := v.Reason
	if !calling.Terminal(v.State) {
		reason = ""
	}
	return calling.Call{ID: v.ID, Conversation: v.ConversationID, Caller: v.CallerID, Callee: v.CalleeID, Type: v.CallType, State: v.State, Revision: v.Revision, Epoch: v.Epoch, Created: v.CreatedAt.Time.UTC(), Accepted: ptr(v.AcceptedAt), Connected: ptr(v.MediaConnectedAt), Ended: ptr(v.EndedAt), DurationMS: duration, Reason: reason, StateReason: v.Reason, Cleanup: v.CleanupPending, MediaActive: v.State == "connected", Billing: "disabled", Pricing: nil}
}
func (s *Store) Ready(ctx context.Context) error {
	ok, e := callingsql.New(s.pool).Ready(ctx)
	if e != nil || !ok {
		return calling.Fail(apperror.ServiceUnavailable)
	}
	ok, e = qPricingReady(ctx, s.pool)
	if e != nil || !ok {
		return calling.Fail(apperror.ServiceUnavailable)
	}
	return nil
}
func (s *Store) admit() error {
	if !s.enabled {
		return calling.Fail(apperror.Forbidden)
	}
	return nil
}
func (s *Store) principal(ctx context.Context, c access.Credentials) (identity.Principal, error) {
	if len(c.Access) != 43 || !identity.ValidInstallation(c.Installation) {
		return identity.Principal{}, calling.Fail(apperror.Unauthenticated)
	}
	p, e := s.identity.Access(ctx, identity.Digest(c.Access), c.Installation)
	if errors.Is(e, identity.ErrMissing) {
		return p, calling.Fail(apperror.Unauthenticated)
	}
	return p, safe(e)
}
func save(ctx context.Context, q *callingsql.Queries, v callingsql.AppPrivateCall) error {
	return q.SaveCall(ctx, callingsql.SaveCallParams{ID: v.ID, State: v.State, Revision: v.Revision, Epoch: v.Epoch, EvidenceVersion: v.EvidenceVersion, AcceptedAt: v.AcceptedAt, MediaConnectedAt: v.MediaConnectedAt, EndedAt: v.EndedAt, Reason: v.Reason, Deadline: v.Deadline, NextRecoveryAt: v.NextRecoveryAt, DurationMs: v.DurationMs, CleanupPending: v.CleanupPending, LastObservedAt: v.LastObservedAt, SegmentStartedAt: v.SegmentStartedAt})
}
func saveMember(ctx context.Context, q *callingsql.Queries, m callingsql.AppPrivateCallMember) error {
	return q.SaveMember(ctx, callingsql.SaveMemberParams{CallID: m.CallID, AccountID: m.AccountID, InstallationID: m.InstallationID, SessionID: m.SessionID, Identity: m.Identity, ParticipantSid: m.ParticipantSid, JoinedAt: m.JoinedAt, LeftAt: m.LeftAt, LastProviderAt: m.LastProviderAt})
}
func saveRoom(ctx context.Context, q *callingsql.Queries, r callingsql.AppPrivateCallRoom) error {
	return q.SaveRoom(ctx, callingsql.SaveRoomParams{CallID: r.CallID, Epoch: r.Epoch, ProviderSid: r.ProviderSid, Ready: r.Ready, Closed: r.Closed, ReapUntil: r.ReapUntil, LastTokenExpiresAt: r.LastTokenExpiresAt})
}
func signal(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, v callingsql.AppPrivateCall, actor, source string, callerOnly bool) error {
	if actor != v.CallerID && actor != v.CalleeID {
		actor = v.CallerID
	}
	id := access.ID()
	if e := syncBilling(ctx, q, v, callerOnly); e != nil {
		return e
	}
	if e := q.AddEvent(ctx, callingsql.AddEventParams{ID: id, CallID: v.ID, Revision: v.Revision, State: v.State, Reason: v.Reason, Source: source}); e != nil {
		return e
	}
	if e := messengerpg.RecordCallEvent(ctx, tx, v.ConversationID, v.ID, id, actor); e != nil {
		return e
	}
	recipients := []string{v.CallerID, v.CalleeID}
	if callerOnly {
		recipients = []string{v.CallerID}
	}
	slices.Sort(recipients)
	for _, a := range recipients {
		if e := q.Notify(ctx, callingsql.NotifyParams{ID: access.ID(), AccountID: a, Reference: id, CallID: v.ID, Actor: actor, State: v.State, Revision: v.Revision}); e != nil {
			return e
		}
	}
	return nil
}
func queue(ctx context.Context, tx pgx.Tx, v callingsql.AppPrivateCall, epoch int64, operation string) error {
	return intents.Enqueue(ctx, tx, access.ID(), "private_call", v.ID+":"+stringInt(epoch)+":"+operation+":"+stringInt(v.Revision), map[string]any{"call_id": v.ID, "epoch": epoch}, time.Now().UTC())
}
func (s *Store) finish(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, v *callingsql.AppPrivateCall, state, reason, actor, source string, at time.Time) error {
	if calling.Terminal(v.State) {
		return nil
	}
	duration, e := q.CloseSegment(ctx, callingsql.CloseSegmentParams{CallID: v.ID, EndedAt: ts(at)})
	if e != nil {
		return e
	}
	duration += v.DurationMs
	v.SegmentStartedAt = pgtype.Timestamptz{}
	v.State = state
	v.Reason = reason
	v.EndedAt = ts(at)
	v.DurationMs = duration
	v.Revision++
	v.CleanupPending = true
	v.NextRecoveryAt = ts(at)
	if e = save(ctx, q, *v); e != nil {
		return e
	}
	if e = signal(ctx, tx, q, *v, actor, source, false); e != nil {
		return e
	}
	rooms, e := q.Rooms(ctx, v.ID)
	if e != nil {
		return e
	}
	for _, r := range rooms {
		if r.ReapUntil.Time.Before(at.Add(s.limits.Quarantine)) {
			r.ReapUntil = ts(at.Add(s.limits.Quarantine))
			if e = saveRoom(ctx, q, r); e != nil {
				return e
			}
		}
		if e = queue(ctx, tx, *v, r.Epoch, "close"); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) expire(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, v *callingsql.AppPrivateCall, now time.Time) error {
	if !calling.Terminal(v.State) && (!now.Before(v.Deadline.Time) || !now.Before(v.CreatedAt.Time.Add(s.limits.MaxDuration))) {
		state, reason := "failed", "connection_timeout"
		switch v.State {
		case "ringing":
			state, reason = "missed", "unanswered"
		case "connected":
			state, reason = "ended", "maximum_duration"
		case "reconnecting":
			state, reason = "failed", "reconnect_timeout"
		}
		if state == "failed" {
			r, e := q.Room(ctx, callingsql.RoomParams{CallID: v.ID, Epoch: v.Epoch})
			if e != nil {
				return e
			}
			if !r.Ready {
				reason = "provider_failure"
			}
		}
		return s.finish(ctx, tx, q, v, state, reason, v.CallerID, "timeout", now)
	}
	return nil
}
func (s *Store) within(ctx context.Context, c access.Credentials, id string, friends bool, fn func(context.Context, pgx.Tx, *callingsql.Queries, identity.Principal, *callingsql.AppPrivateCall, time.Time) error) error {
	if e := s.admit(); e != nil {
		return e
	}
	if !access.ValidID(id) {
		return calling.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.limits.Database)
	defer cancel()
	p, e := s.principal(ctx, c)
	if e != nil {
		return e
	}
	peer, e := callingsql.New(s.pool).Discover(ctx, callingsql.DiscoverParams{ID: id, Actor: p.Account.ID})
	if e != nil {
		return safe(e)
	}
	authorize := s.guard.Authorized
	if !friends {
		authorize = s.guard.AuthorizedSafety
	}
	return safe(authorize(ctx, c, peer, func(ctx context.Context, tx pgx.Tx, a string) error {
		q := callingsql.New(tx)
		v, e := q.Call(ctx, id)
		if e != nil {
			return e
		}
		if a != p.Account.ID || a != v.CallerID && a != v.CalleeID {
			return calling.Fail(apperror.NotFound)
		}
		if friends {
			ok, e := q.Allowed(ctx, callingsql.AllowedParams{Viewer: a, Conversation: v.ConversationID})
			if e != nil {
				return e
			}
			if !ok {
				return calling.Fail(apperror.Forbidden)
			}
		}
		now, e := q.Clock(ctx)
		if e != nil {
			return e
		}
		return fn(ctx, tx, q, p, &v, now.Time)
	}))
}
func (s *Store) Start(ctx context.Context, c access.Credentials, conversation, kind, key string) (calling.Call, error) {
	return s.StartQuoted(ctx, c, conversation, kind, "", key)
}
func (s *Store) StartQuoted(ctx context.Context, c access.Credentials, conversation, kind, quoteID, key string) (out calling.Call, err error) {
	if e := s.admit(); e != nil {
		return out, e
	}
	if !access.ValidID(conversation) || quoteID != "" && !access.ValidID(quoteID) || (kind != "audio" && kind != "video") || !access.ValidCorrelation(key) || len(key) > 64 {
		return out, calling.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.limits.Database)
	defer cancel()
	p, e := s.principal(ctx, c)
	if e != nil {
		return out, e
	}
	peer, e := callingsql.New(s.pool).Conversation(ctx, callingsql.ConversationParams{ID: conversation, Actor: p.Account.ID})
	if e != nil {
		return out, safe(e)
	}
	binding := conversation + ":" + kind + ":" + p.SessionID
	if quoteID != "" {
		binding += ":quote:" + quoteID
	}
	fingerprint := identity.Digest(binding)
	err = safe(s.guard.Authorized(ctx, c, peer, func(ctx context.Context, tx pgx.Tx, a string) error {
		q := callingsql.New(tx)
		ok, e := q.Allowed(ctx, callingsql.AllowedParams{Viewer: a, Conversation: conversation})
		if e != nil {
			return e
		}
		if !ok {
			return calling.Fail(apperror.Forbidden)
		}
		now, e := q.Clock(ctx)
		if e != nil {
			return e
		}
		prior, e := q.Command(ctx, callingsql.CommandParams{ActorID: a, Key: key})
		if e == nil {
			if prior.Fingerprint != fingerprint {
				return calling.Fail(apperror.Conflict)
			}
			if e = json.Unmarshal(prior.Result, &out); e != nil {
				return e
			}
			current, e := q.Call(ctx, out.ID)
			if e != nil {
				return e
			}
			out = dto(current, now.Time)
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		version, e := s.resolvePrice(ctx, q, a, p.SessionID, conversation, kind, quoteID, now.Time)
		if e != nil {
			return e
		}
		n, e := identitysql.New(tx).Rate(ctx, identity.Digest("private-call-start:"+a))
		if e != nil {
			return e
		}
		if n > s.limits.StartsPerMinute {
			return calling.Fail(apperror.RateLimited)
		}
		if _, e = q.Slot(ctx, a); e == nil {
			return calling.Fail(apperror.Conflict)
		} else if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		state, reason := "ringing", ""
		end := pgtype.Timestamptz{}
		if _, e = q.Slot(ctx, peer); e == nil {
			state, reason, end = "busy", "callee_busy", now
		} else if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		v, e := q.AddCall(ctx, callingsql.AddCallParams{ID: access.ID(), ConversationID: conversation, CallerID: a, CalleeID: peer, CallType: kind, State: state, Deadline: ts(now.Time.Add(s.limits.Ring)), Reason: reason, EndedAt: end, CreatedAt: now})
		if e != nil {
			return e
		}
		for _, account := range []string{a, peer} {
			installation, session := "", ""
			if account == a {
				installation, session = c.Installation, p.SessionID
			}
			if e = q.AddMember(ctx, callingsql.AddMemberParams{CallID: v.ID, AccountID: account, Installation: installation, Session: session, Identity: access.ID()}); e != nil {
				return e
			}
			if e = q.AddHistory(ctx, callingsql.AddHistoryParams{AccountID: account, CallID: v.ID, CreatedAt: v.CreatedAt}); e != nil {
				return e
			}
			if state == "ringing" {
				if e = q.AddSlot(ctx, callingsql.AddSlotParams{AccountID: account, CallID: v.ID}); e != nil {
					return e
				}
			}
		}
		if e = q.AddRoom(ctx, callingsql.AddRoomParams{CallID: v.ID, Epoch: 1, RoomName: "pc_" + access.ID(), ReapUntil: ts(func() time.Time {
			if state == "busy" {
				return now.Time
			}
			return now.Time.Add(s.limits.Quarantine)
		}())}); e != nil {
			return e
		}
		if e = q.SaveBillingSnapshot(ctx, callingsql.SaveBillingSnapshotParams{CallID: v.ID, VersionID: version, QuoteID: pgtype.Text{String: quoteID, Valid: quoteID != ""}}); e != nil {
			return e
		}
		if e = signal(ctx, tx, q, v, a, "initiation", state == "busy"); e != nil {
			return e
		}
		out = dto(v, now.Time)
		b, e := json.Marshal(out)
		if e != nil {
			return e
		}
		return q.SaveCommand(ctx, callingsql.SaveCommandParams{ActorID: a, Key: key, Fingerprint: fingerprint, Result: string(b)})
	}))
	return
}
func memberFor(ms []callingsql.AppPrivateCallMember, actor string) (callingsql.AppPrivateCallMember, bool) {
	for _, m := range ms {
		if m.AccountID == actor {
			return m, true
		}
	}
	return callingsql.AppPrivateCallMember{}, false
}
func selected(m callingsql.AppPrivateCallMember, p identity.Principal, c access.Credentials) bool {
	return m.SessionID.Valid && m.SessionID.String == p.SessionID && m.InstallationID.String == c.Installation
}
func (s *Store) Command(ctx context.Context, c access.Credentials, id, action, key string) (out calling.Call, err error) {
	if !access.ValidCorrelation(key) || len(key) > 64 || !slices.Contains([]string{"accept", "reject", "cancel", "busy", "hangup", "reconnect"}, action) {
		return out, calling.Fail(apperror.ValidationFailed)
	}
	err = s.within(ctx, c, id, action == "accept" || action == "reconnect", func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, p identity.Principal, v *callingsql.AppPrivateCall, now time.Time) error {
		// Command receipts/terminal snapshots are reads: current friendship/block
		// policy must still authorize replay. Safety reports remain a separate API.
		visible := func() error {
			ok, e := q.Allowed(ctx, callingsql.AllowedParams{Viewer: p.Account.ID, Conversation: v.ConversationID})
			if e != nil {
				return e
			}
			if !ok {
				return calling.Fail(apperror.Forbidden)
			}
			return nil
		}
		fingerprint := identity.Digest(id + ":" + action + ":" + p.SessionID)
		prior, e := q.Command(ctx, callingsql.CommandParams{ActorID: p.Account.ID, Key: key})
		if e == nil {
			if prior.Fingerprint != fingerprint {
				return calling.Fail(apperror.Conflict)
			}
			if e = visible(); e != nil {
				return e
			}
			if e = json.Unmarshal(prior.Result, &out); e != nil {
				return e
			}
			current, e := q.Call(ctx, out.ID)
			if e != nil {
				return e
			}
			out = dto(current, now)
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		// Expiry commits independently of a stale requested transition; return the
		// terminal snapshot rather than rolling a timeout back with an error.
		if e = s.expire(ctx, tx, q, v, now); e != nil {
			return e
		}
		if calling.Terminal(v.State) {
			if e = visible(); e != nil {
				return e
			}
			out = dto(*v, now)
			b, e := json.Marshal(out)
			if e != nil {
				return e
			}
			return q.SaveCommand(ctx, callingsql.SaveCommandParams{ActorID: p.Account.ID, Key: key, Fingerprint: fingerprint, Result: string(b)})
		}
		ms, e := q.Members(ctx, id)
		if e != nil {
			return e
		}
		m, ok := memberFor(ms, p.Account.ID)
		if !ok {
			return calling.Fail(apperror.NotFound)
		}
		if action == "cancel" || action == "hangup" || action == "reconnect" {
			if !selected(m, p, c) {
				return calling.Fail(apperror.Forbidden)
			}
		}
		next, e := calling.Next(v.State, action, p.Account.ID == v.CallerID)
		if e != nil {
			return e
		}
		switch action {
		case "accept":
			m.InstallationID = pgtype.Text{String: c.Installation, Valid: true}
			m.SessionID = pgtype.Text{String: p.SessionID, Valid: true}
			if e = saveMember(ctx, q, m); e != nil {
				return e
			}
			v.AcceptedAt = ts(now)
			v.State = next
			v.Deadline = ts(now.Add(s.limits.Connect))
			v.Revision++
			v.NextRecoveryAt = ts(now)
			if e = save(ctx, q, *v); e != nil {
				return e
			}
			if e = signal(ctx, tx, q, *v, p.Account.ID, "acceptance", false); e != nil {
				return e
			}
			if e = queue(ctx, tx, *v, v.Epoch, "create"); e != nil {
				return e
			}
		case "reconnect":
			if v.Epoch >= 16 {
				if e = s.finish(ctx, tx, q, v, "failed", "reconnect_limit", p.Account.ID, "participant", now); e != nil {
					return e
				}
				break
			}
			end := now
			if v.LastObservedAt.Valid {
				end = v.LastObservedAt.Time
			}
			closed, e := q.CloseSegment(ctx, callingsql.CloseSegmentParams{CallID: id, EndedAt: ts(end)})
			if e != nil {
				return e
			}
			v.DurationMs += closed
			v.SegmentStartedAt = pgtype.Timestamptz{}
			oldRoom, e := q.Room(ctx, callingsql.RoomParams{CallID: id, Epoch: v.Epoch})
			if e != nil {
				return e
			}
			if oldRoom.ReapUntil.Time.Before(now.Add(s.limits.Quarantine)) {
				oldRoom.ReapUntil = ts(now.Add(s.limits.Quarantine))
				if e = saveRoom(ctx, q, oldRoom); e != nil {
					return e
				}
			}
			if e = queue(ctx, tx, *v, v.Epoch, "retire"); e != nil {
				return e
			}
			v.Epoch++
			v.Revision++
			v.State = "reconnecting"
			v.Reason = ""
			v.Deadline = ts(now.Add(s.limits.Reconnect))
			v.NextRecoveryAt = ts(now)
			for _, m := range ms {
				m.Identity = access.ID()
				m.ParticipantSid = ""
				m.JoinedAt = pgtype.Timestamptz{}
				m.LeftAt = pgtype.Timestamptz{}
				m.LastProviderAt = pgtype.Timestamptz{}
				if e = saveMember(ctx, q, m); e != nil {
					return e
				}
			}
			if e = q.AddRoom(ctx, callingsql.AddRoomParams{CallID: id, Epoch: v.Epoch, RoomName: "pc_" + access.ID(), ReapUntil: ts(now.Add(s.limits.Quarantine))}); e != nil {
				return e
			}
			if e = save(ctx, q, *v); e != nil {
				return e
			}
			if e = signal(ctx, tx, q, *v, p.Account.ID, "reconnect", false); e != nil {
				return e
			}
			if e = queue(ctx, tx, *v, v.Epoch, "create"); e != nil {
				return e
			}
		default:
			reason := map[string]string{"reject": "declined", "cancel": "caller_cancelled", "busy": "callee_busy", "hangup": "hangup"}[action]
			if e = s.finish(ctx, tx, q, v, next, reason, p.Account.ID, "participant", now); e != nil {
				return e
			}
		}
		out = dto(*v, now)
		b, e := json.Marshal(out)
		if e != nil {
			return e
		}
		return q.SaveCommand(ctx, callingsql.SaveCommandParams{ActorID: p.Account.ID, Key: key, Fingerprint: fingerprint, Result: string(b)})
	})
	return
}
func (s *Store) Read(ctx context.Context, c access.Credentials, id string) (out calling.Call, err error) {
	err = s.within(ctx, c, id, true, func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, _ identity.Principal, v *callingsql.AppPrivateCall, now time.Time) error {
		if e := s.expire(ctx, tx, q, v, now); e != nil {
			return e
		}
		out = dto(*v, now)
		return nil
	})
	return
}
func (s *Store) History(ctx context.Context, c access.Credentials, cursor string, limit int) (out calling.Page, err error) {
	out.Items = []calling.Call{}
	if e := s.admit(); e != nil {
		return out, e
	}
	if limit < 1 || limit > 50 {
		return out, calling.Fail(apperror.ValidationFailed)
	}
	before := time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
	beforeID := strings.Repeat("f", 32)
	if cursor != "" {
		b, e := base64.RawURLEncoding.DecodeString(cursor)
		if e != nil || len(b) > 96 {
			return out, calling.Fail(apperror.ValidationFailed)
		}
		parts := strings.Split(string(b), "|")
		if len(parts) != 2 || !access.ValidID(parts[1]) {
			return out, calling.Fail(apperror.ValidationFailed)
		}
		before, e = time.Parse(time.RFC3339Nano, parts[0])
		if e != nil {
			return out, calling.Fail(apperror.ValidationFailed)
		}
		beforeID = parts[1]
	}
	ctx, cancel := context.WithTimeout(ctx, s.limits.Database)
	defer cancel()
	err = safe(s.guard.Authorized(ctx, c, "", func(ctx context.Context, tx pgx.Tx, a string) error {
		now, e := callingsql.New(tx).Clock(ctx)
		if e != nil {
			return e
		}
		rows, e := callingsql.New(tx).History(ctx, callingsql.HistoryParams{Actor: a, BeforeTime: ts(before), BeforeID: beforeID, PageLimit: int32(limit + 1)})
		if e != nil {
			return e
		}
		if len(rows) > limit {
			rows = rows[:limit]
			out.More = true
			last := rows[len(rows)-1]
			n := base64.RawURLEncoding.EncodeToString([]byte(last.CreatedAt.Time.UTC().Format(time.RFC3339Nano) + "|" + last.ID))
			out.Next = &n
		}
		for _, v := range rows {
			out.Items = append(out.Items, dto(v, now.Time))
		}
		return nil
	}))
	return
}
func (s *Store) Report(ctx context.Context, c access.Credentials, id, key, reason string) error {
	if !access.ValidCorrelation(key) || len(key) > 64 || !slices.Contains([]string{"spam", "abuse", "other"}, reason) {
		return calling.Fail(apperror.ValidationFailed)
	}
	return s.within(ctx, c, id, false, func(ctx context.Context, _ pgx.Tx, q *callingsql.Queries, p identity.Principal, v *callingsql.AppPrivateCall, _ time.Time) error {
		fp := identity.Digest(id + ":report:" + reason)
		old, e := q.Command(ctx, callingsql.CommandParams{ActorID: p.Account.ID, Key: key})
		if e == nil {
			if old.Fingerprint != fp {
				return calling.Fail(apperror.Conflict)
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if e = q.Report(ctx, callingsql.ReportParams{ID: access.ID(), CallID: id, ActorID: p.Account.ID, Reason: reason}); e != nil {
			return e
		}
		return q.SaveCommand(ctx, callingsql.SaveCommandParams{ActorID: p.Account.ID, Key: key, Fingerprint: fp, Result: "{}"})
	})
}
func (s *Store) Terminate(ctx context.Context, c access.Credentials, id, key, reason string) error {
	if e := s.admit(); e != nil {
		return e
	}
	if !access.ValidID(id) || !access.ValidCorrelation(key) || len(key) > 64 || !access.ValidReason(reason) {
		return calling.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.limits.Database)
	defer cancel()
	if e := s.staff.WithinRead(ctx, c, "calls.terminate", false, "", func(access.ReadUnit) error { return nil }); e != nil {
		return safe(e)
	}
	v, e := callingsql.New(s.pool).Call(ctx, id)
	if e != nil {
		return safe(e)
	}
	return safe(s.staff.AuthorizedParticipants(ctx, c, "calls.terminate", []string{v.CallerID, v.CalleeID}, func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		ids := []string{v.CallerID, v.CalleeID}
		slices.Sort(ids)
		for _, a := range ids {
			if e := socialsql.New(tx).LockSocial(ctx, a); e != nil {
				return e
			}
		}
		q := callingsql.New(tx)
		current, e := q.Call(ctx, id)
		if e != nil {
			return e
		}
		fp := identity.Digest(id + ":terminate:" + reason)
		old, e := q.Command(ctx, callingsql.CommandParams{ActorID: u.Actor(), Key: key})
		if e == nil {
			if old.Fingerprint != fp {
				return calling.Fail(apperror.Conflict)
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		now, e := q.Clock(ctx)
		if e != nil {
			return e
		}
		if e = s.finish(ctx, tx, q, &current, "ended", "moderated", u.Actor(), "staff", now.Time); e != nil {
			return e
		}
		correlation := requestmeta.ID(ctx)
		if correlation == "" {
			correlation = access.ID()
		}
		if e = u.Audit(ctx, access.Audit{Actor: u.Actor(), Target: id, Action: "calls.terminate", Reason: reason, Correlation: correlation, Fields: []string{"state"}}); e != nil {
			return e
		}
		return q.SaveCommand(ctx, callingsql.SaveCommandParams{ActorID: u.Actor(), Key: key, Fingerprint: fp, Result: "{}"})
	}))
}

func stringInt(v int64) string { return strconv.FormatInt(v, 10) }

// Invalidate is invoked by Social after a block/friend removal, inside its
// existing pair transaction. Calling remains the sole call-state write owner.
func (s *Store) Invalidate(ctx context.Context, tx pgx.Tx, actor, target string) error {
	q := callingsql.New(tx)
	id, e := q.Slot(ctx, actor)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	v, e := q.Call(ctx, id)
	if e != nil {
		return e
	}
	if !((v.CallerID == actor && v.CalleeID == target) || (v.CallerID == target && v.CalleeID == actor)) {
		return nil
	}
	now, e := q.Clock(ctx)
	if e != nil {
		return e
	}
	return s.finish(ctx, tx, q, &v, "ended", "policy_revoked", actor, "social", now.Time)
}
