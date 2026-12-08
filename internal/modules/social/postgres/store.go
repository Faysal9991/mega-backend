// Package postgres implements Social with current Identity authorization and
// sorted per-account transaction locks, shared by every backend instance.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	identitypg "github.com/Faysal9991/mega-backend/internal/modules/identity/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/realtime/postgres/realtimesql"
	"github.com/Faysal9991/mega-backend/internal/modules/social"
	"github.com/Faysal9991/mega-backend/internal/modules/social/postgres/socialsql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"slices"
	"time"
)

type Store struct {
	pool     *pgxpool.Pool
	identity *identitypg.Repository
	budget   time.Duration
	safety   func(context.Context, pgx.Tx, string, string) error
}

func New(p *pgxpool.Pool, budget time.Duration) (*Store, error) {
	if budget < 100*time.Millisecond || budget > 30*time.Second {
		return nil, social.Fail(apperror.ServiceUnavailable)
	}
	r, e := identitypg.New(p)
	if e != nil {
		return nil, e
	}
	return &Store{pool: p, identity: r, budget: budget}, nil
}
func safe(e error) error {
	if errors.Is(e, identity.ErrMissing) || errors.Is(e, pgx.ErrNoRows) {
		return social.Fail(apperror.NotFound)
	}
	return access.Safe(e)
}
func (s *Store) authorized(ctx context.Context, c access.Credentials, target string, targetActive bool, fn func(context.Context, pgx.Tx, string) error) error {
	targets := []string{}
	if target != "" {
		targets = append(targets, target)
	}
	return s.authorizedTargets(ctx, c, targets, targetActive, fn)
}

// AuthorizedTargets composes bounded current-account/pair locks for Feed authors and mentions.
func (s *Store) AuthorizedTargets(ctx context.Context, c access.Credentials, targets []string, fn func(context.Context, pgx.Tx, string) error) error {
	if len(targets) > 12 {
		return social.Fail(apperror.ValidationFailed)
	}
	for _, id := range targets {
		if !access.ValidID(id) {
			return social.Fail(apperror.ValidationFailed)
		}
	}
	return s.authorizedTargets(ctx, c, targets, false, fn)
}
func (s *Store) authorizedTargets(ctx context.Context, c access.Credentials, targets []string, targetActive bool, fn func(context.Context, pgx.Tx, string) error) error {
	if len(c.Access) != 43 || !identity.ValidInstallation(c.Installation) {
		return social.Fail(apperror.Unauthenticated)
	}
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	p, e := s.identity.Access(ctx, identity.Digest(c.Access), c.Installation)
	if errors.Is(e, identity.ErrMissing) {
		return social.Fail(apperror.Unauthenticated)
	}
	if e != nil {
		return safe(e)
	}
	n, e := s.identity.Rate(ctx, identity.Digest("social:"+p.Account.ID))
	if e != nil {
		return safe(e)
	}
	if n > 120 {
		return social.Fail(apperror.RateLimited)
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
	sec := identitypg.BindSecurity(tx)
	if e = sec.ReadInstallation(ctx, c.Installation); e != nil {
		return safe(e)
	}
	ids := []string{p.Account.ID}
	ids = append(ids, targets...)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	for _, id := range ids {
		a, e := sec.ReadAccount(ctx, id)
		if e != nil {
			return safe(e)
		}
		if a.Status != "active" && (id == p.Account.ID || targetActive) {
			return social.Fail(apperror.Forbidden)
		}
	}
	if _, e = realtimesql.New(tx).LockSession(ctx, realtimesql.LockSessionParams{ID: p.SessionID, AccessHash: identity.Digest(c.Access), InstallationID: c.Installation}); errors.Is(e, pgx.ErrNoRows) {
		return social.Fail(apperror.Unauthenticated)
	} else if e != nil {
		return safe(e)
	}
	if _, e = sec.Access(ctx, identity.Digest(c.Access), c.Installation); e != nil {
		if errors.Is(e, identity.ErrMissing) {
			return social.Fail(apperror.Unauthenticated)
		}
		return safe(e)
	}
	q := socialsql.New(tx)
	// These locks serialize all edges/counters and privacy changes involving an
	// account. SHARE account locks never upgrade; financial/Identity writers keep
	// their existing lock order. No remote I/O occurs inside this transaction.
	for _, id := range ids {
		if e = q.LockSocial(ctx, id); e != nil {
			return safe(e)
		}
	}
	if e = fn(ctx, tx, p.Account.ID); e != nil {
		return safe(e)
	}
	return safe(tx.Commit(ctx))
}
func validTarget(id string) bool { return access.ValidID(id) }
func pair(a, b string) (string, string) {
	if a < b {
		return a, b
	}
	return b, a
}
func relation(ctx context.Context, q *socialsql.Queries, actor, target string) (out social.Relationship, err error) {
	out.Friendship = "none"
	blocked, e := q.Blocked(ctx, socialsql.BlockedParams{OwnerID: actor, PeerID: target})
	if e != nil {
		return out, e
	}
	if blocked.Bool {
		out.Blocked, e = q.Edge(ctx, socialsql.EdgeParams{OwnerID: actor, Kind: "block", PeerID: target})
		return out, e
	}
	low, high := pair(actor, target)
	p, e := q.Pair(ctx, socialsql.PairParams{LowID: low, HighID: high})
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e == nil {
		if p.State == "accepted" {
			out.Friendship = "friends"
		} else if p.State == "pending" {
			out.RequestID = p.RequestID
			if p.Requester == actor {
				out.Friendship = "outgoing"
			} else {
				out.Friendship = "incoming"
			}
		}
	}
	out.Following, e = q.Edge(ctx, socialsql.EdgeParams{OwnerID: actor, Kind: "following", PeerID: target})
	if e != nil {
		return out, e
	}
	out.FollowedBy, e = q.Edge(ctx, socialsql.EdgeParams{OwnerID: actor, Kind: "follower", PeerID: target})
	return out, e
}
func (s *Store) Relationship(ctx context.Context, c access.Credentials, target string) (out social.Relationship, err error) {
	if !validTarget(target) {
		return out, social.Fail(apperror.ValidationFailed)
	}
	err = s.within(ctx, c, target, func(ctx context.Context, q *socialsql.Queries, a string) error {
		if a == target {
			return social.Fail(apperror.ValidationFailed)
		}
		var e error
		out, e = relation(ctx, q, a, target)
		return e
	})
	return
}
func (s *Store) Privacy(ctx context.Context, c access.Credentials, in *social.Privacy) (out social.Privacy, err error) {
	if in != nil && !in.Valid() {
		return out, social.Fail(apperror.ValidationFailed)
	}
	err = s.within(ctx, c, "", func(ctx context.Context, q *socialsql.Queries, a string) error {
		if in != nil {
			if e := q.PutPrivacy(ctx, socialsql.PutPrivacyParams{AccountID: a, FriendRequests: in.FriendRequests, Presence: in.Presence}); e != nil {
				return e
			}
		}
		p, e := q.Privacy(ctx, a)
		out = social.Privacy{FriendRequests: p.FriendRequests, Presence: p.Presence}
		return e
	})
	return
}
func (s *Store) Counts(ctx context.Context, c access.Credentials) (out social.Counts, err error) {
	err = s.within(ctx, c, "", func(ctx context.Context, q *socialsql.Queries, a string) error {
		v, e := q.Counts(ctx, a)
		out = social.Counts{Followers: v.Followers, Following: v.Following}
		return e
	})
	return
}
func (s *Store) List(ctx context.Context, c access.Credentials, kind, cursor string, limit int) (out social.Page, err error) {
	out.Items = []social.Entry{}
	if !slices.Contains([]string{"friends", "incoming", "outgoing", "followers", "following", "blocks", "online_friends"}, kind) || limit < 1 || limit > 100 || cursor != "" && !access.ValidID(cursor) {
		return out, social.Fail(apperror.ValidationFailed)
	}
	k := map[string]string{"friends": "friend", "followers": "follower", "blocks": "block", "online_friends": "friend"}[kind]
	if k == "" {
		k = kind
	}
	err = s.within(ctx, c, "", func(ctx context.Context, q *socialsql.Queries, a string) error {
		rows, e := q.List(ctx, socialsql.ListParams{Actor: a, Kind: k, Cursor: cursor, Online: kind == "online_friends", PageLimit: int32(limit + 1)})
		if e != nil {
			return e
		}
		if len(rows) > limit {
			rows = rows[:limit]
			out.More = true
			v := rows[len(rows)-1].AccountID
			out.Next = &v
		}
		for _, v := range rows {
			out.Items = append(out.Items, social.Entry{AccountID: v.AccountID, RequestID: v.RequestID})
		}
		return nil
	})
	return
}
func (s *Store) Mutate(ctx context.Context, c access.Credentials, target, key string, in social.Request) (out social.Relationship, err error) {
	if !validTarget(target) || !access.ValidCorrelation(key) || len(key) > 64 || !slices.Contains([]string{"send", "accept", "reject", "cancel", "remove", "follow", "unfollow", "block", "unblock"}, in.Action) {
		return out, social.Fail(apperror.ValidationFailed)
	}
	needsID := slices.Contains([]string{"accept", "reject", "cancel"}, in.Action)
	if needsID && !access.ValidID(in.RequestID) || !needsID && in.RequestID != "" {
		return out, social.Fail(apperror.ValidationFailed)
	}
	fingerprint := identity.Digest(target + ":" + in.Action + ":" + in.RequestID)
	err = s.Authorized(ctx, c, target, func(ctx context.Context, tx pgx.Tx, a string) error {
		q := socialsql.New(tx)
		if a == target {
			return social.Fail(apperror.ValidationFailed)
		}
		blocked, e := q.Blocked(ctx, socialsql.BlockedParams{OwnerID: a, PeerID: target})
		if e != nil {
			return e
		}
		// Current safety policy precedes even a previously successful receipt.
		if blocked.Bool && in.Action != "block" && in.Action != "unblock" && in.Action != "unfollow" && in.Action != "remove" {
			return social.Fail(apperror.Forbidden)
		}
		prior, e := q.Command(ctx, socialsql.CommandParams{ActorID: a, Key: key})
		if e == nil {
			if prior.Fingerprint != fingerprint {
				return social.Fail(apperror.Conflict)
			}
			if blocked.Bool {
				out, e = relation(ctx, q, a, target)
				return e
			}
			return json.Unmarshal(prior.Result, &out)
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		low, high := pair(a, target)
		p, e := q.Pair(ctx, socialsql.PairParams{LowID: low, HighID: high})
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		add := func(owner, kind, peer string) error {
			return q.AddEdge(ctx, socialsql.AddEdgeParams{OwnerID: owner, Kind: kind, PeerID: peer})
		}
		del := func(kinds ...string) error {
			return q.DeletePairEdges(ctx, socialsql.DeletePairEdgesParams{OwnerID: a, PeerID: target, Kinds: kinds})
		}
		switch in.Action {
		case "block", "unblock":
			own, e := q.Edge(ctx, socialsql.EdgeParams{OwnerID: a, Kind: "block", PeerID: target})
			if e != nil {
				return e
			}
			set := in.Action == "block"
			if own != set {
				if set {
					if e = add(a, "block", target); e != nil {
						return e
					}
				} else {
					if e = q.DeleteEdge(ctx, socialsql.DeleteEdgeParams{OwnerID: a, Kind: "block", PeerID: target}); e != nil {
						return e
					}
				}
				if e = q.History(ctx, socialsql.HistoryParams{ID: access.ID(), ActorID: a, TargetID: target, Blocked: set}); e != nil {
					return e
				}
			}
			if set {
				if e = del("friend", "incoming", "outgoing", "following", "follower"); e != nil {
					return e
				}
				if p.State == "pending" || p.State == "accepted" {
					p.State = "removed"
					if e = q.PutPair(ctx, socialsql.PutPairParams{LowID: low, HighID: high, RequestID: p.RequestID, Requester: p.Requester, State: p.State}); e != nil {
						return e
					}
				}
				if e = q.SuppressNotifications(ctx, socialsql.SuppressNotificationsParams{Actor: a, Target: target}); e != nil {
					return e
				}
			}
		case "follow", "unfollow":
			if in.Action == "follow" {
				if e = add(a, "following", target); e != nil {
					return e
				}
				if e = add(target, "follower", a); e != nil {
					return e
				}
			} else {
				if e = q.DeleteEdge(ctx, socialsql.DeleteEdgeParams{OwnerID: a, Kind: "following", PeerID: target}); e != nil {
					return e
				}
				if e = q.DeleteEdge(ctx, socialsql.DeleteEdgeParams{OwnerID: target, Kind: "follower", PeerID: a}); e != nil {
					return e
				}
			}
		default:
			if needsID && p.RequestID != in.RequestID {
				return social.Fail(apperror.Conflict)
			}
			if in.Action == "send" {
				if p.State == "pending" && p.Requester != a {
					return social.Fail(apperror.Conflict)
				}
				privacy, e := q.Privacy(ctx, target)
				if e != nil {
					return e
				}
				if privacy.FriendRequests != "everyone" {
					return social.Fail(apperror.Forbidden)
				}
			}
			if in.Action == "remove" && p.State == "" {
				break
			}
			next, e := social.Next(p.State, in.Action, p.Requester == a)
			if e != nil {
				return e
			}
			if next == p.State {
				break
			}
			if in.Action == "send" {
				p.RequestID = access.ID()
				p.Requester = a
			}
			if e = q.PutPair(ctx, socialsql.PutPairParams{LowID: low, HighID: high, RequestID: p.RequestID, Requester: p.Requester, State: next}); e != nil {
				return e
			}
			if e = del("friend", "incoming", "outgoing"); e != nil {
				return e
			}
			if next == "pending" {
				if e = add(a, "outgoing", target); e != nil {
					return e
				}
				if e = add(target, "incoming", a); e != nil {
					return e
				}
			}
			if next == "accepted" {
				if e = add(a, "friend", target); e != nil {
					return e
				}
				if e = add(target, "friend", a); e != nil {
					return e
				}
			}
			if next == "pending" || next == "accepted" {
				kind := "friend_request_received"
				if next == "accepted" {
					kind = "friend_request_accepted"
				}
				if e = q.Notify(ctx, socialsql.NotifyParams{ID: access.ID(), AccountID: target, Kind: kind, Reference: p.RequestID, ActorID: a, RequestID: p.RequestID}); e != nil {
					return e
				}
			}
		}
		if s.safety != nil && (in.Action == "block" || in.Action == "remove") {
			if e = s.safety(ctx, tx, a, target); e != nil {
				return e
			}
		}
		out, e = relation(ctx, q, a, target)
		if e != nil {
			return e
		}
		b, e := json.Marshal(out)
		if e != nil {
			return e
		}
		return q.SaveCommand(ctx, socialsql.SaveCommandParams{ActorID: a, Key: key, Fingerprint: fingerprint, Result: string(b)})
	})
	return
}

var _ social.Store = (*Store)(nil)

func (s *Store) Ready(ctx context.Context) error {
	ok, e := socialsql.New(s.pool).Ready(ctx)
	if e != nil || !ok {
		return social.Fail(apperror.ServiceUnavailable)
	}
	return nil
}

// within retains Social ownership of its existing sqlc adapter. Authorized lets
// Messenger compose business writes in the same current-security/account locks.
func (s *Store) within(ctx context.Context, c access.Credentials, target string, fn func(context.Context, *socialsql.Queries, string) error) error {
	return s.Authorized(ctx, c, target, func(ctx context.Context, tx pgx.Tx, actor string) error { return fn(ctx, socialsql.New(tx), actor) })
}

func (s *Store) Authorized(ctx context.Context, c access.Credentials, target string, fn func(context.Context, pgx.Tx, string) error) error {
	return s.authorized(ctx, c, target, true, fn)
}

// AuthorizedSafety permits only a restricted peer, never a restricted actor.
// Messenger uses this for participant reports and private self-hides, not contact.
func (s *Store) AuthorizedSafety(ctx context.Context, c access.Credentials, target string, fn func(context.Context, pgx.Tx, string) error) error {
	return s.authorized(ctx, c, target, false, fn)
}

// WithSafety is configured once at startup before concurrent requests.
func (s *Store) WithSafety(hook func(context.Context, pgx.Tx, string, string) error) *Store {
	s.safety = hook
	return s
}
