package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/access/postgres/accesssql"
	"github.com/Faysal9991/mega-backend/internal/modules/agency"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/live/postgres/livesql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func policyIdentity(ctx context.Context, q *livesql.Queries) (string, error) {
	p, e := q.LatestLivePolicy(ctx)
	if errors.Is(e, pgx.ErrNoRows) {
		return "builtin:room-media:v1", nil
	}
	return p.ID, e
}

// ObserveRoom reads media state only from the trusted server adapter, outside
// any SQL transaction. A failed/missing snapshot cannot extend activity.
func (r *Repository) ObserveRoom(ctx context.Context, id string, p live.Provider) error {
	q := livesql.New(r.pool)
	v, e := q.Room(ctx, id)
	if e != nil {
		return safe(e)
	}
	if v.State != "open" {
		return nil
	}
	version, e := policyIdentity(ctx, q)
	if e != nil {
		return safe(e)
	}
	start, e := q.Clock(ctx)
	if e != nil {
		return safe(e)
	}
	remote, cancel := context.WithTimeout(ctx, r.limits.ProviderTimeout)
	snapshot, e := p.Snapshot(remote, room(v))
	cancel()
	if e != nil {
		// Persist an unknown observation to break corroboration across even a
		// short outage. A provider failure never supplies absence or duration.
		if failure := r.observeSnapshot(ctx, id, live.Snapshot{}, start.Time, version); failure != nil {
			return failure
		}
		return live.Fail(apperror.ServiceUnavailable)
	}
	return r.observeSnapshot(ctx, id, snapshot, start.Time, version)
}

func (r *Repository) observeSnapshot(ctx context.Context, id string, snapshot live.Snapshot, start time.Time, version string) error {
	if len(snapshot.Participants) > 500 {
		return live.Fail(apperror.ServiceUnavailable)
	}
	return safe(r.tx.Within(ctx, pgx.TxOptions{}, func(ctx context.Context, tx pgx.Tx) error {
		if e := accesssql.New(tx).LockSecurity(ctx); e != nil {
			return e
		}
		q := livesql.New(tx)
		current, e := policyIdentity(ctx, q)
		if e != nil {
			return e
		}
		if current != version {
			return nil
		} // Never apply an old sample to a new policy.
		l, e := r.effective(ctx, q)
		if e != nil {
			return e
		}
		v, e := q.Room(ctx, id)
		if e != nil {
			return e
		}
		if v.State != "open" {
			return nil
		}
		now, e := q.Clock(ctx)
		if e != nil {
			return e
		}
		if start.After(now.Time) || now.Time.Sub(start) > live.MediaEvidenceWindow {
			return nil
		}
		// Read room state in bounded sets, not one SQL round trip per attendee.
		members, e := q.Members(ctx, id)
		if e != nil {
			return e
		}
		if len(members) > 500 {
			return live.Fail(apperror.ServiceUnavailable)
		}
		memberByAccount := map[string]livesql.AppLiveMember{}
		for _, m := range members {
			memberByAccount[m.AccountID] = m
		}
		frozen, e := q.FrozenSIDs(ctx, livesql.FrozenSIDsParams{RoomID: id, Revision: v.LockRevision})
		if e != nil {
			return e
		}
		admittedSIDs := map[string]bool{}
		for _, sid := range frozen {
			admittedSIDs[sid] = true
		}
		corrections := []livesql.EnqueueMembersParams{}
		seen := map[string]live.Participant{}
		for _, p := range snapshot.Participants {
			if !live.Text(p.Identity, 128) || !live.Text(p.SID, 128) || len(p.Tracks) > 64 {
				return live.Fail(apperror.ServiceUnavailable)
			}
			if _, ok := seen[p.SID]; ok {
				return live.Fail(apperror.ServiceUnavailable)
			}
			seen[p.SID] = p
			m, admitted := memberByAccount[p.Identity]
			if admitted && v.Locked {
				admitted = admittedSIDs[p.SID]
				if !admitted && m.Hidden && p.Hidden {
					// Privileged hidden admission still needs fresh unified
					// global/resource capability resolution for this actor.
					admitted, e = lockedEntry(ctx, tx, q, v, p.Identity, true, p.SID)
					if e != nil {
						return e
					}
				}
			}
			if !admitted {
				corrections = append(corrections, livesql.EnqueueMembersParams{ID: access.ID(), RoomID: id, Kind: "remove", Target: p.Identity})
			}
		}
		if snapshot.Exists {
			// A complete trusted snapshot can abandon a missing connection,
			// but cannot invent its disconnect time. Closed media intervals
			// already corroborated for that SID remain historical evidence.
			open, e := q.OpenPresence(ctx, id)
			if e != nil {
				return e
			}
			if len(open) > 500 {
				return live.Fail(apperror.ServiceUnavailable)
			}
			missing := []string{}
			for _, connection := range open {
				p, found := seen[connection.ParticipantSid]
				if !found || p.Identity != connection.AccountID {
					missing = append(missing, connection.ParticipantSid)
				}
			}
			if len(missing) > 0 {
				if e := q.AbandonPresences(ctx, missing); e != nil {
					return e
				}
			}
		}
		if len(corrections) > 0 {
			if _, e := q.EnqueueMembers(ctx, corrections); e != nil {
				return e
			}
		}
		open, e := q.MediaCandidates(ctx, id)
		if e != nil {
			return e
		}
		if len(open) > 500 {
			return live.Fail(apperror.ServiceUnavailable)
		}
		observations, e := q.RoomMediaObservations(ctx, id)
		if e != nil {
			return e
		}
		priorBySID := map[string]livesql.AppLiveMediaObservation{}
		for _, observation := range observations {
			priorBySID[observation.ParticipantSid] = observation
		}
		newObservations := []livesql.ObserveMediaBatchParams{}
		intervals := []livesql.RecordMediaIntervalsParams{}
		for _, connection := range open {
			if !l.Compatibility.Allows(connection.Classification, v.Kind) {
				continue
			}
			m := memberByAccount[connection.AccountID]
			if !live.CanPublish(room(v), member(m)) {
				continue
			}
			a := struct{ ID, Classification string }{connection.AssociationID.String, connection.Classification}
			req := l.Safety.Effective().Requirement(a.Classification)
			signature := ""
			p, exists := seen[connection.ParticipantSid]
			if exists && p.Identity == connection.AccountID {
				signature = live.MediaSignature(req.Required, a.Classification, p.Tracks)
				if req.Required && signature != "" {
					if snapshot.MediaContinuityVerified {
						signature = "attested|" + signature
					} else {
						signature = "observed|" + signature
					}
				}
			}
			prior, found := priorBySID[connection.ParticipantSid]
			same := found && prior.PolicyID == version && prior.AssociationID == a.ID
			if same && !start.After(prior.ObservedAt.Time) {
				continue
			} // Concurrent/stale samples.
			if same && live.QualifyingMediaWindow(req.Required, snapshot.MediaContinuityVerified, prior.ObservedAt.Time, start, prior.Signature, signature) {
				intervals = append(intervals, livesql.RecordMediaIntervalsParams{ID: access.ID(), ParticipantSid: connection.ParticipantSid, AssociationID: a.ID, PolicyID: version, StartedAt: prior.ObservedAt, EndedAt: ts(start)})
			}
			since := pgtype.Timestamptz{}
			enforced := false
			if signature == "" && snapshot.Exists {
				since = now
				if same && prior.ViolationSince.Valid {
					since = prior.ViolationSince
					enforced = prior.Enforced
				}
				if !enforced && live.GraceExpired(since.Time, now.Time, req) {
					enforced = true
					if req.Action == "remove_participant" {
						if _, e := q.UpdateMember(ctx, livesql.UpdateMemberParams{RoomID: id, AccountID: connection.AccountID, Role: m.Role, State: "left", Muted: m.Muted}); e != nil {
							return e
						}
						if e := q.InvalidatePresence(ctx, livesql.InvalidatePresenceParams{RoomID: id, AccountID: connection.AccountID}); e != nil {
							return e
						}
						if e := q.Enqueue(ctx, livesql.EnqueueParams{ID: access.ID(), RoomID: id, Kind: "participant", Target: connection.AccountID}); e != nil {
							return e
						}
					}
					// The account is the audited subject; origin explicitly identifies the
					// server-authored provider enforcement rather than a client command.
					correlation := access.ID()
					if e := accesssql.New(tx).Audit(ctx, accesssql.AuditParams{ID: access.ID(), Actor: connection.AccountID, Target: id, Action: "live.media." + req.Action, Fields: []string{"origin:trusted_provider", "policy:" + version, "participant:" + connection.ParticipantSid, "grace_seconds:" + fmt.Sprint(req.GraceSeconds)}, Reason: "Verified media requirement unavailable or noncompliant after grace", Correlation: correlation}); e != nil {
						return e
					}
				}
			}
			newObservations = append(newObservations, livesql.ObserveMediaBatchParams{ID: access.ID(), ParticipantSid: connection.ParticipantSid, AssociationID: a.ID, PolicyID: version, ObservedAt: now, Signature: signature, ViolationSince: since, Enforced: enforced})
		}
		if len(intervals) > 0 {
			if _, e := q.RecordMediaIntervals(ctx, intervals); e != nil {
				return e
			}
		}
		if len(newObservations) > 0 {
			if _, e := q.ObserveMediaBatch(ctx, newObservations); e != nil {
				return e
			}
		}
		return nil
	}))
}

// RecoverMedia pages room IDs, never the full platform. Multiple workers may
// sample concurrently; the exclusive gate and observation times deduplicate
// windows. Cursor is scheduling progress only. Missed scans earn zero time.
func (r *Repository) RecoverMedia(ctx context.Context, cursor string, p live.Provider) (string, error) {
	ids, e := livesql.New(r.pool).MediaRoomPage(ctx, cursor)
	if e != nil {
		return "", safe(e)
	}
	next := ""
	var failure error
	for _, id := range ids {
		if e := r.ObserveRoom(ctx, id, p); e != nil {
			failure = e
		}
		next = id
	}
	return next, failure
}

func (r *Repository) ActivityRevision(ctx context.Context, id string) (int64, error) {
	return livesql.New(r.pool).ActivityRevision(ctx, id)
}

// DailyActivity unions exact ranges in PostgreSQL before summing each calendar
// window. Output is bounded by 32 days, independent of observation frequency.
func (r *Repository) DailyActivity(ctx context.Context, id string, windows []agency.ActivityWindow) ([]agency.DailyDuration, error) {
	if !access.ValidID(id) || len(windows) == 0 || len(windows) > 32 {
		return nil, agency.ErrInvalidActivity
	}
	dates := []string{}
	starts := []pgtype.Timestamptz{}
	ends := []pgtype.Timestamptz{}
	for _, w := range windows {
		if !w.End.After(w.Start) || w.End.Sub(w.Start) > 48*time.Hour {
			return nil, agency.ErrInvalidActivity
		}
		dates = append(dates, w.Date)
		starts = append(starts, ts(w.Start))
		ends = append(ends, ts(w.End))
	}
	ctx, cancel := context.WithTimeout(ctx, r.limits.DatabaseTimeout)
	defer cancel()
	rows, e := livesql.New(r.pool).DailyActivity(ctx, livesql.DailyActivityParams{AccountID: id, PeriodStart: ts(windows[0].Start), PeriodEnd: ts(windows[len(windows)-1].End), Dates: dates, Starts: starts, Ends: ends})
	if e != nil {
		return nil, e
	}
	out := make([]agency.DailyDuration, 0, len(rows))
	for _, row := range rows {
		if row.Microseconds < 0 || row.Microseconds > int64(48*time.Hour/time.Microsecond) {
			return nil, agency.ErrInvalidActivity
		}
		out = append(out, agency.DailyDuration{AccountID: id, Date: row.Date, Duration: time.Duration(row.Microseconds) * time.Microsecond})
	}
	return out, nil
}
