package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/access"
	accesspg "github.com/Faysal9991/mega-backend/internal/modules/access/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/access/postgres/accesssql"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/modules/live/postgres/livesql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// Flush claims just one ordered intent. A bounded provider call runs with no
// PostgreSQL transaction/connection held. Failed/ambiguous calls stay retryable.
// The bounded overall budget includes configured database work and an independent
// provider budget. An earlier caller deadline always wins.
func (r *Repository) Flush(ctx context.Context, id string, p live.Provider) error {
	ctx, cancel := context.WithTimeout(ctx, r.limits.DatabaseTimeout+r.limits.ProviderTimeout+2*time.Second)
	defer cancel()
	q := livesql.New(r.pool)
	op, e := q.Claim(ctx, livesql.ClaimParams{RoomID: id, LeaseToken: access.ID()})
	if errors.Is(e, pgx.ErrNoRows) {
		pending, err := q.Pending(ctx, id)
		if err != nil {
			return safe(err)
		}
		if pending {
			return live.Fail(apperror.ServiceUnavailable)
		}
		return nil
	}
	if e != nil {
		return safe(e)
	}
	limits, e := r.effective(ctx, q)
	if e != nil {
		return safe(e)
	}
	v, e := q.Room(ctx, id)
	if e != nil {
		return safe(e)
	}
	// Start the provider clock only after local reads have finished. Database
	// latency must not consume the remote call's independent timeout.
	call := func(fn func(context.Context) error) error {
		remote, done := context.WithTimeout(ctx, r.limits.ProviderTimeout)
		defer done()
		return fn(remote)
	}
	switch op.Kind {
	case "create":
		if v.State == "opening" {
			e = call(func(remote context.Context) error { return p.Create(remote, room(v)) })
		}
	case "close":
		e = call(func(remote context.Context) error { return p.Close(remote, room(v)) })
	case "remove":
		e = call(func(remote context.Context) error {
			return p.Participant(remote, room(v), live.Member{AccountID: op.Target, State: "left"})
		})
	case "participant":
		m := livesql.AppLiveMember{AccountID: op.Target, State: "left"}
		state, readErr := q.DesiredParticipant(ctx, livesql.DesiredParticipantParams{RoomID: id, AccountID: op.Target})
		if readErr != nil && !errors.Is(readErr, pgx.ErrNoRows) {
			e = readErr
		} else {
			if readErr == nil {
				m = livesql.AppLiveMember{RoomID: state.RoomID, AccountID: state.AccountID, Role: state.Role, State: state.State, Muted: state.Muted, Seat: state.Seat, InvitedSeat: state.InvitedSeat, UpdatedAt: state.UpdatedAt, Hidden: state.Hidden, SelfSeated: state.SelfSeated, PrivateEntry: state.PrivateEntry}
				if !state.AccountActive || live.CanPublish(room(v), member(m)) && !m.SelfSeated && (state.Classification != "" && (!state.AgencyActive || !limits.Compatibility.Allows(state.Classification, v.Kind))) {
					m.State = "left"
				}
			}
			if readErr == nil {
				authErr := r.tx.Within(ctx, pgx.TxOptions{}, func(ctx context.Context, tx pgx.Tx) error {
					if e := accesssql.New(tx).LockSecurity(ctx); e != nil {
						return e
					}
					current, e := livesql.New(tx).Room(ctx, id)
					if e != nil {
						return e
					}
					v = current
					effective, e := accesspg.Resolve(ctx, tx, m.AccountID, id)
					if e != nil {
						return e
					}
					banned, e := livesql.New(tx).LiveRestricted(ctx, m.AccountID)
					if e != nil {
						return e
					}
					if banned || !effective.Allows("room.enter") || m.Hidden && !effective.Allows("room.join.hidden") {
						m.State = "left"
					}
					if v.Locked && m.State == "active" {
						allowed, e := lockedEntry(ctx, tx, livesql.New(tx), v, m.AccountID, m.Hidden, "")
						if e != nil {
							return e
						}
						if !allowed {
							m.State = "left"
						}
					}
					if m.SelfSeated && !effective.Allows("room.seat.self_join") {
						m.Seat = pgtype.Int4{}
						m.SelfSeated = false
					}
					return nil
				})
				if authErr != nil {
					e = authErr
					break
				}
			}
			e = call(func(remote context.Context) error { return p.Participant(remote, room(v), member(m)) })
		}
	}
	if e != nil {
		cleanup, done := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer done()
		if retryErr := q.Retry(cleanup, livesql.RetryParams{ID: op.ID, LeaseToken: op.LeaseToken}); retryErr != nil {
			return safe(retryErr)
		}
		return live.Fail(apperror.ServiceUnavailable)
	}
	// If provider succeeded and commit fails the lease expires and an idempotent
	// retry converges. Closing/closed rooms can never be reopened by create retry.
	e = r.tx.Within(ctx, pgx.TxOptions{}, func(ctx context.Context, tx pgx.Tx) error {
		if e := accesssql.New(tx).LockSecurity(ctx); e != nil {
			return e
		}
		q := livesql.New(tx)
		current, e := q.Room(ctx, id)
		if e != nil {
			return e
		}
		if op.Kind == "create" && current.State == "opening" {
			if e := q.RoomState(ctx, livesql.RoomStateParams{ID: id, State: "open"}); e != nil {
				return e
			}
		}
		if op.Kind == "close" {
			if e := q.RoomState(ctx, livesql.RoomStateParams{ID: id, State: "closed"}); e != nil {
				return e
			}
		}
		_, e = q.Complete(ctx, livesql.CompleteParams{ID: op.ID, LeaseToken: op.LeaseToken})
		if errors.Is(e, pgx.ErrNoRows) {
			return live.Fail(apperror.ServiceUnavailable)
		}
		return e
	})
	if e != nil {
		return safe(e)
	}
	pending, e := q.Pending(ctx, id)
	if e != nil {
		return safe(e)
	}
	if pending {
		return live.Fail(apperror.ServiceUnavailable)
	}
	return nil
}
func (r *Repository) Reconcile(ctx context.Context, c access.Credentials, id string, p live.Provider) error {
	ctx, cancel := context.WithTimeout(ctx, 3*r.limits.DatabaseTimeout+2*r.limits.ProviderTimeout+2*time.Second)
	defer cancel()
	var v live.Room
	// Reconciliation is a privileged mutation, authorized/audited before calls.
	e := r.guard.Authorized(ctx, c, live.RoomModerate, false, "", func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		q := livesql.New(tx)
		row, e := q.Room(ctx, id)
		if e != nil {
			return e
		}
		v = room(row)
		if e := q.ResetExhausted(ctx, id); e != nil {
			return e
		}
		return audit(ctx, u, id, "room.reconcile", "Reconcile durable provider state")
	})
	if e != nil {
		return safe(e)
	}
	if e := r.Flush(ctx, id, p); e != nil {
		return e
	}
	sampleStart, e := livesql.New(r.pool).Clock(ctx)
	if e != nil {
		return safe(e)
	}
	version, e := policyIdentity(ctx, livesql.New(r.pool))
	if e != nil {
		return safe(e)
	}
	remote, done := context.WithTimeout(ctx, r.limits.ProviderTimeout)
	snapshot, e := p.Snapshot(remote, v)
	done()
	if e != nil {
		if failure := r.observeSnapshot(ctx, id, live.Snapshot{}, sampleStart.Time, version); failure != nil {
			return failure
		}
		return live.Fail(apperror.ServiceUnavailable)
	}
	participants := snapshot.Participants
	if len(participants) > 500 {
		return live.Fail(apperror.ServiceUnavailable)
	}
	e = r.guard.Authorized(ctx, c, live.RoomModerate, false, "", func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		q := livesql.New(tx)
		current, e := q.Room(ctx, id)
		if e != nil {
			return e
		}
		if !snapshot.Exists {
			if e := closeVerifiedRoom(ctx, q, id); e != nil {
				return e
			}
			return audit(ctx, u, id, "room.reconciled", "Verified provider room absence; no duration inferred")
		}
		if current.State == "closed" {
			if e := q.Enqueue(ctx, livesql.EnqueueParams{ID: access.ID(), RoomID: id, Kind: "close"}); e != nil {
				return e
			}
		}
		open, e := q.OpenPresence(ctx, id)
		if e != nil {
			return e
		}
		seen := map[string]string{}
		for _, p := range participants {
			seen[p.SID] = p.Identity
		}
		missing := []string{}
		for _, v := range open {
			if seen[v.ParticipantSid] != v.AccountID {
				missing = append(missing, v.ParticipantSid)
			}
		}
		if e := q.AbandonPresences(ctx, missing); e != nil {
			return e
		}

		// Provider snapshots never establish past duration. New join evidence is
		// required to restart qualifying activity after an abandoned connection.
		// observeSnapshot owns snapshot admission corrections, avoiding a
		// second intent for the same unknown connection.

		return audit(ctx, u, id, "room.reconciled", "Verified provider snapshot; unverifiable gaps abandoned")
	})
	if e != nil {
		return safe(e)
	}
	if snapshot.Exists {
		return r.observeSnapshot(ctx, id, snapshot, sampleStart.Time, version)
	}
	return nil
}

func (r *Repository) FlushSession(ctx context.Context, session string, p live.Provider) error {
	v, e := livesql.New(r.pool).SessionRoom(ctx, session)
	if e != nil {
		return safe(e)
	}
	if e := r.Flush(ctx, v.ID, p); e != nil {
		return e
	}
	return r.ObserveRoom(ctx, v.ID, p)
}
