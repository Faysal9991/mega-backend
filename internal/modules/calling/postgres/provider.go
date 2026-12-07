package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/calling"
	"github.com/Faysal9991/mega-backend/internal/modules/calling/postgres/callingsql"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	identitypg "github.com/Faysal9991/mega-backend/internal/modules/identity/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/social/postgres/socialsql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"slices"
	"strings"
	"time"
)

func (s *Store) system(ctx context.Context, id string, fn func(context.Context, pgx.Tx, *callingsql.Queries, *callingsql.AppPrivateCall, time.Time) error) error {
	ctx, cancel := context.WithTimeout(ctx, s.limits.Database)
	defer cancel()
	initial, e := callingsql.New(s.pool).Call(ctx, id)
	if e != nil {
		return safe(e)
	}
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return safe(e)
	}
	defer func() {
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = tx.Rollback(clean)
	}()
	ids := []string{initial.CallerID, initial.CalleeID}
	slices.Sort(ids)
	for _, a := range ids {
		if _, e = identitypg.BindSecurity(tx).ReadAccount(ctx, a); e != nil {
			return safe(e)
		}
	}
	for _, a := range ids {
		if e = socialsql.New(tx).LockSocial(ctx, a); e != nil {
			return safe(e)
		}
	}
	q := callingsql.New(tx)
	v, e := q.Call(ctx, id)
	if e != nil {
		return safe(e)
	}
	now, e := q.Clock(ctx)
	if e != nil {
		return safe(e)
	}
	if e = fn(ctx, tx, q, &v, now.Time); e != nil {
		return safe(e)
	}
	return safe(tx.Commit(ctx))
}
func (s *Store) policy(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, v *callingsql.AppPrivateCall, now time.Time) error {
	if calling.Terminal(v.State) {
		return nil
	}
	if e := s.expire(ctx, tx, q, v, now); e != nil {
		return e
	}
	if calling.Terminal(v.State) {
		return nil
	}
	allowed, e := q.Allowed(ctx, callingsql.AllowedParams{Viewer: v.CallerID, Conversation: v.ConversationID})
	if e != nil {
		return e
	}
	reason := ""
	if !s.enabled {
		reason = "feature_disabled"
	} else if !allowed {
		reason = "policy_revoked"
	}
	ms, e := q.Members(ctx, v.ID)
	if e != nil {
		return e
	}
	if len(ms) != 2 {
		reason = "invalid_membership"
	}
	for _, m := range ms {
		if !m.SessionID.Valid && v.State == "ringing" && m.AccountID == v.CalleeID {
			continue
		}
		active, e := q.SessionActive(ctx, callingsql.SessionActiveParams{ID: m.SessionID.String, AccountID: m.AccountID, InstallationID: m.InstallationID.String})
		if e != nil {
			return e
		}
		if !active {
			reason = "session_revoked"
		}
	}
	if reason != "" {
		return s.finish(ctx, tx, q, v, "ended", reason, v.CallerID, "authorization", now)
	}
	return nil
}
func (s *Store) Token(ctx context.Context, c access.Credentials, id string) (out calling.Token, err error) {
	var grant calling.Grant
	authorize := func(capture bool) error {
		var denial error
		e := s.within(ctx, c, id, true, func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, p identity.Principal, v *callingsql.AppPrivateCall, now time.Time) error {
			if e := s.policy(ctx, tx, q, v, now); e != nil {
				return e
			}
			if calling.Terminal(v.State) || v.State == "ringing" {
				denial = calling.Fail(apperror.Conflict)
				return nil
			}
			ms, e := q.Members(ctx, id)
			if e != nil {
				return e
			}
			m, ok := memberFor(ms, p.Account.ID)
			if !ok || !selected(m, p, c) {
				return calling.Fail(apperror.Forbidden)
			}
			r, e := q.Room(ctx, callingsql.RoomParams{CallID: id, Epoch: v.Epoch})
			if e != nil {
				return e
			}
			if !r.Ready || r.Closed {
				return calling.Fail(apperror.ServiceUnavailable)
			}
			window, e := q.SessionWindow(ctx, callingsql.SessionWindowParams{ID: p.SessionID, AccountID: p.Account.ID, InstallationID: c.Installation})
			if e != nil {
				return e
			}
			if capture {
				expiry := now.Add(s.limits.TokenTTL)
				if window.Time.Before(expiry) {
					expiry = window.Time
				}
				grant = calling.Grant{Grant: live.Grant{Room: live.Room{ID: id, SessionID: r.RoomName, Kind: v.CallType, Capacity: 2, Visibility: "private"}, Member: live.Member{AccountID: p.Account.ID, State: "active", Role: "host"}, Identity: m.Identity}, Epoch: v.Epoch, Expires: expiry}
				return nil
			}
			if grant.Epoch != v.Epoch || grant.Identity != m.Identity || grant.Room.SessionID != r.RoomName || !now.Before(grant.Expires) {
				return calling.Fail(apperror.Conflict)
			}
			if !r.LastTokenExpiresAt.Valid || r.LastTokenExpiresAt.Time.Before(grant.Expires) {
				r.LastTokenExpiresAt = ts(grant.Expires)
			}
			if r.ReapUntil.Time.Before(now.Add(s.limits.Quarantine)) {
				r.ReapUntil = ts(now.Add(s.limits.Quarantine))
			}
			return saveRoom(ctx, q, r)
		})
		if e != nil {
			return e
		}
		return denial
	}
	if err = authorize(true); err != nil {
		return out, err
	}
	ttl := min(s.limits.TokenTTL, time.Until(grant.Expires))
	if ttl < time.Second {
		return out, calling.Fail(apperror.Unauthenticated)
	}
	// Signing is local in the official adapter; no transaction is held regardless
	// of provider implementation. A second authorization fences epoch/device changes.
	token, e := s.provider.Token(grant.Grant, ttl)
	if e != nil {
		return out, calling.Fail(apperror.ServiceUnavailable)
	}
	if err = authorize(false); err != nil {
		return out, err
	}
	out = calling.Token{Token: token, URL: s.endpoint, CallID: id, Room: grant.Room.SessionID, Identity: grant.Identity, Epoch: grant.Epoch, Expires: grant.Expires.UTC()}
	return
}
func (s *Store) connected(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, v *callingsql.AppPrivateCall, now time.Time, source string) error {
	if v.State == "connected" {
		v.LastObservedAt = ts(now)
		return save(ctx, q, *v)
	}
	v.State = "connected"
	v.Reason = ""
	v.Revision++
	v.Deadline = ts(v.CreatedAt.Time.Add(s.limits.MaxDuration))
	if !v.MediaConnectedAt.Valid {
		v.MediaConnectedAt = ts(now)
	}
	v.LastObservedAt = ts(now)
	v.SegmentStartedAt = ts(now)
	if e := q.AddSegment(ctx, callingsql.AddSegmentParams{CallID: v.ID, Segment: v.Revision, Epoch: v.Epoch, StartedAt: ts(now)}); e != nil {
		return e
	}
	if e := save(ctx, q, *v); e != nil {
		return e
	}
	return signal(ctx, tx, q, *v, v.CallerID, source, false)
}
func (s *Store) disconnected(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, v *callingsql.AppPrivateCall, at, now time.Time, reason, source string) error {
	if calling.Terminal(v.State) || v.State == "ringing" {
		return nil
	}
	closed, e := q.CloseSegment(ctx, callingsql.CloseSegmentParams{CallID: v.ID, EndedAt: ts(at)})
	if e != nil {
		return e
	}
	v.DurationMs += closed
	v.SegmentStartedAt = pgtype.Timestamptz{}
	if v.State == "reconnecting" {
		return save(ctx, q, *v)
	}
	v.State = "reconnecting"
	v.Reason = reason
	v.Revision++
	v.Deadline = ts(now.Add(s.limits.Reconnect))
	if e = save(ctx, q, *v); e != nil {
		return e
	}
	return signal(ctx, tx, q, *v, v.CallerID, source, false)
}
func room(v callingsql.AppPrivateCall, r callingsql.AppPrivateCallRoom) live.Room {
	return live.Room{ID: v.ID, SessionID: r.RoomName, Kind: v.CallType, Capacity: 2, Visibility: "private"}
}
func permitted(source, kind string) bool {
	return source == "microphone" || kind == "video" && source == "camera"
}
func (s *Store) Ingest(ctx context.Context, event live.Event) error {
	if !strings.HasPrefix(event.SessionID, "pc_") || len(event.SessionID) != 35 || !access.ValidID(strings.TrimPrefix(event.SessionID, "pc_")) || !live.Text(event.ID, 128) || event.ID == "" || event.RoomSID == "" || !live.Text(event.RoomSID, 128) || event.At.IsZero() {
		return calling.Fail(apperror.ValidationFailed)
	}
	r, e := callingsql.New(s.pool).RoomByName(ctx, event.SessionID)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return safe(e)
	}
	fingerprint, e := live.Fingerprint(event)
	if e != nil {
		return safe(e)
	}
	return s.system(ctx, r.CallID, func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, v *callingsql.AppPrivateCall, now time.Time) error {
		old, e := q.Evidence(ctx, event.ID)
		if e == nil {
			if old != fingerprint {
				return calling.Fail(apperror.Conflict)
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if event.At.After(now.Add(5*time.Second)) || event.At.Before(now.Add(-2*time.Minute)) {
			return calling.Fail(apperror.Conflict)
		}
		r, e = q.RoomByName(ctx, event.SessionID)
		if e != nil {
			return e
		}
		disposition := "applied"
		record := func() error {
			return q.AddEvidence(ctx, callingsql.AddEvidenceParams{EventID: event.ID, CallID: v.ID, Epoch: r.Epoch, Fingerprint: fingerprint, EventType: event.Type, RoomSid: event.RoomSID, Identity: event.AccountID, ParticipantSid: event.ParticipantSID, ProviderAt: ts(event.At), Disposition: disposition})
		}
		if e = s.policy(ctx, tx, q, v, now); e != nil {
			return e
		}
		if calling.Terminal(v.State) || r.Epoch != v.Epoch {
			disposition = "retired_or_terminal"
			if e = record(); e != nil {
				return e
			}
			return queue(ctx, tx, *v, r.Epoch, "late-"+event.ID)
		}
		v.EvidenceVersion++
		if e = save(ctx, q, *v); e != nil {
			return e
		}
		if r.ProviderSid != "" && r.ProviderSid != event.RoomSID {
			disposition = "room_recreated"
			if e = record(); e != nil {
				return e
			}
			return s.finish(ctx, tx, q, v, "failed", "room_recreated", v.CallerID, "provider", now)
		}
		r.ProviderSid = event.RoomSID
		if e = saveRoom(ctx, q, r); e != nil {
			return e
		}
		if event.Type == "room_finished" {
			if e = record(); e != nil {
				return e
			}
			return s.finish(ctx, tx, q, v, "ended", "room_finished", v.CallerID, "provider", now)
		}
		if event.Type == "room_started" {
			return record()
		}
		if !slices.Contains([]string{"participant_joined", "participant_left", "track_published", "track_unpublished", "track_muted", "track_unmuted"}, event.Type) {
			disposition = "ignored_type"
			return record()
		}
		ms, e := q.Members(ctx, v.ID)
		if e != nil {
			return e
		}
		index := -1
		for i, m := range ms {
			if m.Identity == event.AccountID {
				index = i
			}
		}
		if index < 0 || event.Hidden || event.ParticipantKind != "standard" || event.ParticipantSID == "" || !live.Text(event.ParticipantSID, 128) {
			disposition = "unauthorized_participant"
			if e = record(); e != nil {
				return e
			}
			return s.finish(ctx, tx, q, v, "failed", "unauthorized_participant", v.CallerID, "provider", now)
		}
		m := ms[index]
		if m.LastProviderAt.Valid && !event.At.After(m.LastProviderAt.Time) {
			disposition = "stale"
			return record()
		}
		if event.Type == "track_published" && !permitted(event.Track.Source, v.CallType) {
			disposition = "unauthorized_source"
			if e = record(); e != nil {
				return e
			}
			return s.finish(ctx, tx, q, v, "failed", "unauthorized_source", v.CallerID, "provider", now)
		}
		if m.ParticipantSid != "" && m.ParticipantSid != event.ParticipantSID {
			disposition = "duplicate_join"
			if e = record(); e != nil {
				return e
			}
			return s.finish(ctx, tx, q, v, "failed", "duplicate_join", v.CallerID, "provider", now)
		}
		m.LastProviderAt = ts(event.At)
		m.ParticipantSid = event.ParticipantSID
		if event.Type == "participant_joined" {
			if event.ConnectionState != "active" {
				disposition = "not_active"
				return record()
			}
			m.JoinedAt = ts(now)
			m.LeftAt = pgtype.Timestamptz{}
		}
		if event.Type == "participant_left" {
			m.LeftAt = ts(now)
		}
		if e = saveMember(ctx, q, m); e != nil {
			return e
		}
		ms[index] = m
		if e = record(); e != nil {
			return e
		}
		if event.Type == "participant_left" {
			end := event.At
			if end.After(now) {
				end = now
			}
			return s.disconnected(ctx, tx, q, v, end, now, "participant_disconnected", "provider")
		}
		all := r.Ready && len(ms) == 2
		for _, m := range ms {
			all = all && m.JoinedAt.Valid && !m.LeftAt.Valid
		}
		if all {
			return s.connected(ctx, tx, q, v, now, "verified_join")
		}
		return nil
	})
}
func (s *Store) applySnapshot(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, v *callingsql.AppPrivateCall, r *callingsql.AppPrivateCallRoom, snapshot live.Snapshot, now time.Time) error {
	if !snapshot.Exists {
		if r.Ready && !calling.Terminal(v.State) {
			return s.finish(ctx, tx, q, v, "failed", "provider_room_missing", v.CallerID, "snapshot", now)
		}
		return nil
	}
	if snapshot.RoomSID == "" || snapshot.Capacity != 2 || len(snapshot.Participants) > 2 || (r.ProviderSid != "" && r.ProviderSid != snapshot.RoomSID) {
		return s.finish(ctx, tx, q, v, "failed", "provider_room_policy", v.CallerID, "snapshot", now)
	}
	r.ProviderSid = snapshot.RoomSID
	r.Ready = true
	r.Closed = false
	if e := saveRoom(ctx, q, *r); e != nil {
		return e
	}
	ms, e := q.Members(ctx, v.ID)
	if e != nil {
		return e
	}
	seen := map[string]live.Participant{}
	for _, p := range snapshot.Participants {
		index := -1
		for i, m := range ms {
			if m.Identity == p.Identity {
				index = i
			}
		}
		if index < 0 || p.Hidden || p.Kind != "standard" || p.SID == "" {
			return s.finish(ctx, tx, q, v, "failed", "unauthorized_participant", v.CallerID, "snapshot", now)
		}
		if _, duplicate := seen[p.Identity]; duplicate {
			return s.finish(ctx, tx, q, v, "failed", "duplicate_join", v.CallerID, "snapshot", now)
		}
		for _, track := range p.Tracks {
			if !permitted(track.Source, v.CallType) {
				return s.finish(ctx, tx, q, v, "failed", "unauthorized_source", v.CallerID, "snapshot", now)
			}
		}
		m := ms[index]
		if m.ParticipantSid != "" && m.ParticipantSid != p.SID {
			return s.finish(ctx, tx, q, v, "failed", "duplicate_join", v.CallerID, "snapshot", now)
		}
		seen[p.Identity] = p
	}
	all := len(ms) == 2 && len(seen) == 2
	for i, m := range ms {
		p, ok := seen[m.Identity]
		if ok && p.ConnectionState == "active" {
			if !m.JoinedAt.Valid || m.LeftAt.Valid {
				m.JoinedAt = ts(now)
			}
			m.LeftAt = pgtype.Timestamptz{}
			m.ParticipantSid = p.SID
		} else {
			all = false
			if m.JoinedAt.Valid {
				m.LeftAt = ts(now)
			}
		}
		if e = saveMember(ctx, q, m); e != nil {
			return e
		}
		ms[i] = m
	}
	if v.State == "accepted" {
		v.State = "connecting"
		v.Revision++
		if e = save(ctx, q, *v); e != nil {
			return e
		}
		if e = signal(ctx, tx, q, *v, v.CallerID, "provider_ready", false); e != nil {
			return e
		}
	}
	if all {
		return s.connected(ctx, tx, q, v, now, "verified_snapshot")
	}
	if v.State == "connected" {
		end := now
		if v.LastObservedAt.Valid {
			end = v.LastObservedAt.Time
		}
		return s.disconnected(ctx, tx, q, v, end, now, "participant_disconnected", "snapshot")
	}
	return nil
}

// Deliver implements the existing Delivery dispatcher handler and its lease
// fence. No database transaction is held during provider RPCs.
func (s *Store) Deliver(ctx context.Context, job, lease string, payload json.RawMessage) error {
	var input struct {
		CallID string `json:"call_id"`
		Epoch  int64  `json:"epoch"`
	}
	if json.Unmarshal(payload, &input) != nil || !access.ValidID(input.CallID) || input.Epoch < 1 {
		return calling.Fail(apperror.ValidationFailed)
	}
	var v callingsql.AppPrivateCall
	var r callingsql.AppPrivateCallRoom
	create, closeRoom := false, false
	valid := false
	e := s.system(ctx, input.CallID, func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, current *callingsql.AppPrivateCall, now time.Time) error {
		active, e := q.JobLease(ctx, callingsql.JobLeaseParams{ID: job, LeaseID: lease})
		if e != nil {
			return e
		}
		if !active {
			return calling.Fail(apperror.Conflict)
		}
		if e = s.policy(ctx, tx, q, current, now); e != nil {
			return e
		}
		r, e = q.Room(ctx, callingsql.RoomParams{CallID: current.ID, Epoch: input.Epoch})
		if e != nil {
			return e
		}
		v = *current
		closeRoom = calling.Terminal(v.State) || r.Epoch != v.Epoch
		create = !closeRoom && !r.Ready && v.State != "ringing"
		valid = closeRoom || v.State != "ringing"
		return nil
	})
	if e != nil || !valid {
		return e
	}
	remote, cancel := context.WithTimeout(ctx, 2*s.limits.Provider)
	defer cancel()
	if closeRoom {
		e = s.provider.Close(remote, room(v, r))
	} else if create {
		e = s.provider.Create(remote, room(v, r))
	}
	if e != nil {
		return calling.Fail(apperror.ServiceUnavailable)
	}
	snapshot, e := s.provider.Snapshot(remote, room(v, r))
	if e != nil {
		return calling.Fail(apperror.ServiceUnavailable)
	}
	return s.system(ctx, input.CallID, func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, current *callingsql.AppPrivateCall, now time.Time) error {
		active, e := q.JobLease(ctx, callingsql.JobLeaseParams{ID: job, LeaseID: lease})
		if e != nil {
			return e
		}
		if !active {
			return calling.Fail(apperror.Conflict)
		}
		currentRoom, e := q.Room(ctx, callingsql.RoomParams{CallID: current.ID, Epoch: r.Epoch})
		if e != nil {
			return e
		}
		terminal := calling.Terminal(current.State) || current.Epoch != r.Epoch
		if terminal {
			if snapshot.Exists {
				currentRoom.Closed = false
				current.CleanupPending = true
				if e = saveRoom(ctx, q, currentRoom); e != nil {
					return e
				}
				if e = save(ctx, q, *current); e != nil {
					return e
				}
				if !closeRoom {
					return queue(ctx, tx, *current, r.Epoch, "late-create-"+job)
				}
				return calling.Fail(apperror.ServiceUnavailable)
			}
			currentRoom.Closed = true
			currentRoom.Ready = false
			if e = saveRoom(ctx, q, currentRoom); e != nil {
				return e
			}
			if !calling.Terminal(current.State) {
				rooms, e := q.Rooms(ctx, current.ID)
				if e != nil {
					return e
				}
				pending := false
				for _, item := range rooms {
					pending = pending || (item.Epoch != current.Epoch && !item.Closed)
				}
				current.CleanupPending = pending
				return save(ctx, q, *current)
			}
			if calling.Terminal(current.State) {
				rooms, e := q.Rooms(ctx, current.ID)
				if e != nil {
					return e
				}
				closed := true
				for _, item := range rooms {
					closed = closed && item.Closed
				}
				if closed {
					current.CleanupPending = false
					if e = q.ReleaseSlots(ctx, current.ID); e != nil {
						return e
					}
					return save(ctx, q, *current)
				}
			}
			return nil
		}
		if current.Revision != v.Revision || current.EvidenceVersion != v.EvidenceVersion {
			return nil
		}
		if e = s.policy(ctx, tx, q, current, now); e != nil {
			return e
		}
		if calling.Terminal(current.State) {
			return queue(ctx, tx, *current, r.Epoch, "close-after-rpc")
		}
		return s.applySnapshot(ctx, tx, q, current, &currentRoom, snapshot, now)
	})
}

// Recover advances at most one due aggregate; replicas coordinate through the
// existing pair locks and next_recovery_at. Critical effects use the same outbox.
func (s *Store) Recover(ctx context.Context) error {
	id, e := callingsql.New(s.pool).Due(ctx)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return safe(e)
	}
	var v callingsql.AppPrivateCall
	var rooms []callingsql.AppPrivateCallRoom
	run := false
	e = s.system(ctx, id, func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, current *callingsql.AppPrivateCall, now time.Time) error {
		if current.NextRecoveryAt.Time.After(now) {
			return nil
		}
		if e := s.policy(ctx, tx, q, current, now); e != nil {
			return e
		}
		current.NextRecoveryAt = ts(now.Add(5 * time.Second))
		if e := save(ctx, q, *current); e != nil {
			return e
		}
		var e error
		rooms, e = q.Rooms(ctx, id)
		if e != nil {
			return e
		}
		if calling.Terminal(current.State) && !current.CleanupPending {
			done := true
			for _, r := range rooms {
				done = done && r.Closed && !r.ReapUntil.Time.After(now)
			}
			if done {
				current.NextRecoveryAt = pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true}
				return save(ctx, q, *current)
			}
		}
		v = *current
		run = true
		return nil
	})
	if e != nil || !run {
		return e
	}
	for _, r := range rooms {
		if r.Epoch != v.Epoch || calling.Terminal(v.State) {
			if !r.Closed || r.ReapUntil.Time.After(time.Now()) {
				remote, done := context.WithTimeout(ctx, s.limits.Provider)
				snapshot, readErr := s.provider.Snapshot(remote, room(v, r))
				done()
				if readErr != nil {
					return calling.Fail(apperror.ServiceUnavailable)
				}
				if snapshot.Exists || !r.Closed {
					if e = s.system(ctx, id, func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, current *callingsql.AppPrivateCall, now time.Time) error {
						current.CleanupPending = true
						if e := save(ctx, q, *current); e != nil {
							return e
						}
						return queue(ctx, tx, *current, r.Epoch, "reap-"+stringInt(now.Unix()/5))
					}); e != nil {
						return e
					}
				}
			}
			continue
		}
		if v.State == "ringing" {
			continue
		}
		if !r.Ready {
			e = s.system(ctx, id, func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, current *callingsql.AppPrivateCall, _ time.Time) error {
				return queue(ctx, tx, *current, r.Epoch, "create")
			})
			if e != nil {
				return e
			}
			continue
		}
		remote, done := context.WithTimeout(ctx, s.limits.Provider)
		snapshot, readErr := s.provider.Snapshot(remote, room(v, r))
		done()
		e = s.system(ctx, id, func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, current *callingsql.AppPrivateCall, now time.Time) error {
			if e := s.policy(ctx, tx, q, current, now); e != nil {
				return e
			}
			if calling.Terminal(current.State) || current.Epoch != v.Epoch || current.Revision != v.Revision || current.EvidenceVersion != v.EvidenceVersion {
				return nil
			}
			if readErr != nil {
				end := now
				if current.LastObservedAt.Valid {
					end = current.LastObservedAt.Time
				}
				return s.disconnected(ctx, tx, q, current, end, now, "provider_unknown", "snapshot")
			}
			return s.applySnapshot(ctx, tx, q, current, &r, snapshot, now)
		})
		if e != nil {
			return e
		}
	}
	return nil
}

var _ calling.API = (*Store)(nil)
