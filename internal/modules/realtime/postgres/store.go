// Package postgres implements authoritative, short personal-realtime transactions.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	identitypg "github.com/Faysal9991/mega-backend/internal/modules/identity/postgres"
	"github.com/Faysal9991/mega-backend/internal/modules/realtime"
	"github.com/Faysal9991/mega-backend/internal/modules/realtime/postgres/realtimesql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type Store struct {
	pool     *pgxpool.Pool
	identity *identitypg.Repository
	typing   func(context.Context, pgx.Tx, string) ([]json.RawMessage, error)
}

func New(pool *pgxpool.Pool) (*Store, error) {
	r, e := identitypg.New(pool)
	if e != nil {
		return nil, e
	}
	return &Store{pool: pool, identity: r}, nil
}
func fail(c apperror.Code) error { return apperror.New(c, nil) }

// Lock order matches Identity: installation, account, session. No socket I/O or
// process-local authorization state is used inside a transaction.
func (s *Store) within(ctx context.Context, c access.Credentials, fn func(context.Context, *realtimesql.Queries, identity.Principal, pgtype.Timestamptz, pgx.Tx) error) error {
	if len(c.Access) != 43 || !identity.ValidInstallation(c.Installation) {
		return fail(apperror.Unauthenticated)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	p, e := s.identity.Access(ctx, identity.Digest(c.Access), c.Installation)
	if errors.Is(e, identity.ErrMissing) {
		return fail(apperror.Unauthenticated)
	}
	if e != nil {
		return access.Safe(e)
	}
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return access.Safe(e)
	}
	defer func() {
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = tx.Rollback(clean)
	}()
	sec := identitypg.BindSecurity(tx)
	if e = sec.ReadInstallation(ctx, c.Installation); e != nil {
		return access.Safe(e)
	}
	a, e := sec.ReadAccount(ctx, p.Account.ID)
	if e != nil {
		return access.Safe(e)
	}
	if a.Status != "active" {
		return fail(apperror.Forbidden)
	}
	q := realtimesql.New(tx)
	expiry, e := q.LockSession(ctx, realtimesql.LockSessionParams{ID: p.SessionID, AccessHash: identity.Digest(c.Access), InstallationID: c.Installation})
	if errors.Is(e, pgx.ErrNoRows) {
		return fail(apperror.Unauthenticated)
	}
	if e != nil {
		return access.Safe(e)
	}
	if _, e = sec.Access(ctx, identity.Digest(c.Access), c.Installation); e != nil {
		if errors.Is(e, identity.ErrMissing) {
			return fail(apperror.Unauthenticated)
		}
		return access.Safe(e)
	}
	if e = fn(ctx, q, p, expiry, tx); e != nil {
		return access.Safe(e)
	}
	return access.Safe(tx.Commit(ctx))
}
func (s *Store) Open(ctx context.Context, c access.Credentials, id, instance string, users, installations int) error {
	return s.within(ctx, c, func(ctx context.Context, q *realtimesql.Queries, p identity.Principal, expiry pgtype.Timestamptz, tx pgx.Tx) error {
		if e := q.LockConnections(ctx, p.Account.ID); e != nil {
			return e
		}
		n, e := q.ConnectionCount(ctx, realtimesql.ConnectionCountParams{AccountID: p.Account.ID, InstallationID: c.Installation})
		if e != nil {
			return e
		}
		if n.Total >= int64(users) || n.Installation >= int64(installations) {
			return fail(apperror.RateLimited)
		}
		return q.OpenConnection(ctx, realtimesql.OpenConnectionParams{ID: id, AccountID: p.Account.ID, InstallationID: c.Installation, SessionID: p.SessionID, AccessHash: identity.Digest(c.Access), InstanceID: instance, Expiry: expiry})
	})
}
func (s *Store) Close(ctx context.Context, id string) error {
	return access.Safe(realtimesql.New(s.pool).CloseConnection(ctx, id))
}
func (s *Store) Poll(ctx context.Context, c access.Credentials, connection, cursor string, limit int) (out realtime.Page, err error) {
	out.Events = []realtime.Event{}
	if limit < 1 || limit > 50 || cursor != "" && !access.ValidID(cursor) {
		return out, fail(apperror.ValidationFailed)
	}
	err = s.within(ctx, c, func(ctx context.Context, q *realtimesql.Queries, p identity.Principal, expiry pgtype.Timestamptz, tx pgx.Tx) error {
		if connection != "" {
			n, e := q.TouchConnection(ctx, realtimesql.TouchConnectionParams{ID: connection, AccountID: p.Account.ID, AccessHash: identity.Digest(c.Access), Expiry: expiry})
			if e != nil {
				return e
			}
			if n != 1 {
				return fail(apperror.Unauthenticated)
			}
		}
		var after int64
		if cursor != "" {
			var e error
			after, e = q.Cursor(ctx, realtimesql.CursorParams{ID: cursor, AccountID: p.Account.ID})
			if errors.Is(e, pgx.ErrNoRows) {
				return fail(apperror.Conflict)
			}
			if e != nil {
				return e
			}
		}
		rows, e := q.Inbox(ctx, realtimesql.InboxParams{AccountID: p.Account.ID, AfterSequence: after, Limit: int32(limit + 1)})
		if e != nil {
			return e
		}
		for i, v := range rows {
			if i == limit {
				out.More = true
				break
			}
			var read *time.Time
			if v.ReadAt.Valid {
				t := v.ReadAt.Time.UTC()
				read = &t
			}
			out.Events = append(out.Events, realtime.Event{Template: v.Template, ID: v.ID, Sequence: v.Sequence, Version: v.Version, Type: v.Kind, Reference: v.Reference, Payload: v.Payload, CreatedAt: v.CreatedAt.Time.UTC(), ReadAt: read})
			out.Cursor = v.ID
		}
		out.Unread, e = q.Unread(ctx, p.Account.ID)
		if e != nil {
			return e
		}
		if s.typing != nil && connection != "" {
			out.Typing, e = s.typing(ctx, tx, p.Account.ID)
		}
		return e
	})
	return
}
func (s *Store) Ack(ctx context.Context, c access.Credentials, id string) error {
	if !access.ValidID(id) {
		return fail(apperror.ValidationFailed)
	}
	return s.within(ctx, c, func(ctx context.Context, q *realtimesql.Queries, p identity.Principal, _ pgtype.Timestamptz, tx pgx.Tx) error {
		n, e := q.Acknowledge(ctx, realtimesql.AcknowledgeParams{ID: id, AccountID: p.Account.ID})
		if e == nil && n != 1 {
			return fail(apperror.NotFound)
		}
		return e
	})
}
func (s *Store) Presence(ctx context.Context, c access.Credentials) (out realtime.Presence, err error) {
	err = s.within(ctx, c, func(ctx context.Context, q *realtimesql.Queries, p identity.Principal, _ pgtype.Timestamptz, tx pgx.Tx) error {
		var e error
		out.Connections, e = q.OwnPresence(ctx, p.Account.ID)
		out.Online = out.Connections > 0
		return e
	})
	return
}

// WithTyping is configured once at startup, before the store is shared.
func (s *Store) WithTyping(reader func(context.Context, pgx.Tx, string) ([]json.RawMessage, error)) *Store {
	s.typing = reader
	return s
}
