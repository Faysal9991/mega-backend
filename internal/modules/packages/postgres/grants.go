package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/packages"
	"github.com/Faysal9991/mega-backend/internal/modules/packages/postgres/packagessql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func stamp(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// Every call runs inside the existing global authorization transaction. Grants
// create only package-owned rows; no Wallet posting or purchase adapter is used.
func (r *Repository) grantCommand(ctx context.Context, tx pgx.Tx, u access.Unit, in packages.Command) (any, error) {
	q := packagessql.New(tx)
	g := packages.GrantOptions{}
	if in.Grant != nil {
		g = *in.Grant
	}
	now, e := q.Clock(ctx)
	if e != nil {
		return nil, e
	}
	if in.Kind == "grant" {
		if g.Previous != "" {
			return nil, access.Failure(apperror.ValidationFailed)
		}
		if _, e := q.LockGrantTarget(ctx, in.Target); e != nil {
			return nil, e
		}
		p, e := q.GetPackage(ctx, in.ID)
		if e != nil {
			return nil, e
		}
		if !p.Active {
			return nil, access.Failure(apperror.Conflict)
		}
		count, e := q.ActiveEntitlementCount(ctx, in.Target)
		if e != nil {
			return nil, e
		}
		if count >= 100 {
			return nil, access.Failure(apperror.Conflict)
		}
		start := now.Time.UTC()
		if !g.StartsAt.IsZero() {
			start = g.StartsAt
			if start.Before(now.Time) || start.After(now.Time.Add(365*24*time.Hour)) {
				return nil, access.Failure(apperror.ValidationFailed)
			}
		}
		duration := time.Duration(p.DurationSeconds) * time.Second
		if g.DurationDays != nil {
			duration = time.Duration(*g.DurationDays) * 24 * time.Hour
		}
		expires := start.Add(duration)
		id, operation := access.ID(), access.ID()
		if e = q.InsertEntitlement(ctx, packagessql.InsertEntitlementParams{ID: id, AccountID: in.Target, PackageID: in.ID, StartsAt: stamp(start), ExpiresAt: stamp(expires), Source: "admin_grant"}); e != nil {
			return nil, e
		}
		if e = q.InsertAdminGrant(ctx, packagessql.InsertAdminGrantParams{ID: id, VersionID: p.VersionID, ActorID: u.Actor(), Reason: in.Reason, CreatedAt: now}); e != nil {
			return nil, e
		}
		if e = q.InsertGrantOperation(ctx, packagessql.InsertGrantOperationParams{ID: operation, GrantID: id, Revision: 1, Kind: "grant", EntitlementID: text(id), ActorID: u.Actor(), Reason: in.Reason, StartsAt: stamp(start), ExpiresAt: stamp(expires), CreatedAt: now}); e != nil {
			return nil, e
		}
		return packages.Entitlement{ID: id, GrantID: id, OperationID: operation, AccountID: in.Target, PackageID: in.ID, VersionID: p.VersionID, AdministratorID: u.Actor(), Reason: in.Reason, CreatedAt: now.Time.UTC(), StartsAt: start, ExpiresAt: expires, Source: "admin_grant", Powers: p.Powers}, nil
	}
	state, e := q.GrantState(ctx, in.ID)
	if errors.Is(e, pgx.ErrNoRows) && in.Kind == "revoke" {
		if in.GrantOnly {
			return nil, access.Failure(apperror.Conflict)
		}
		source, e := q.EntitlementSource(ctx, in.ID)
		if e != nil {
			return nil, e
		}
		// A grant extension segment is managed only through its root grant.
		if source == "admin_grant" {
			return nil, access.Failure(apperror.Conflict)
		}
		if in.Grant != nil {
			return nil, access.Failure(apperror.ValidationFailed)
		}
		if _, e = q.RevokeEntitlement(ctx, packagessql.RevokeEntitlementParams{ID: in.ID, ActorID: u.Actor()}); e != nil {
			return nil, e
		}
		return map[string]string{"entitlement_id": in.ID, "status": "revoked"}, nil
	}
	if e != nil {
		return nil, e
	}
	if g.Previous != "" && g.Previous != state.OperationID || state.Kind == "revoke" {
		return nil, access.Failure(apperror.Conflict)
	}
	op := packages.GrantOperation{ID: access.ID(), GrantID: in.ID, AccountID: state.AccountID, PackageID: state.PackageID, VersionID: state.VersionID, ActorID: u.Actor(), Reason: in.Reason, Kind: in.Kind, Revision: state.Revision + 1, StartsAt: state.StartsAt.Time.UTC(), ExpiresAt: state.ExpiresAt.Time.UTC(), CreatedAt: now.Time.UTC()}
	if in.Kind == "revoke" {
		if g.DurationDays != nil || !g.StartsAt.IsZero() {
			return nil, access.Failure(apperror.ValidationFailed)
		}
		if e = q.RevokeGrantSegments(ctx, packagessql.RevokeGrantSegmentsParams{GrantID: in.ID, ActorID: u.Actor()}); e != nil {
			return nil, e
		}
	} else {
		if _, e := q.LockGrantTarget(ctx, state.AccountID); e != nil {
			return nil, e
		}
		p, e := q.GetPackage(ctx, state.PackageID)
		if e != nil {
			return nil, e
		}
		if !p.Active {
			return nil, access.Failure(apperror.Conflict)
		}
		count, e := q.ActiveEntitlementCount(ctx, state.AccountID)
		if e != nil {
			return nil, e
		}
		if count >= 100 {
			return nil, access.Failure(apperror.Conflict)
		}
		op.EntitlementID = access.ID()
		op.StartsAt = state.ExpiresAt.Time.UTC()
		if op.StartsAt.Before(now.Time) {
			op.StartsAt = now.Time.UTC()
		}
		op.ExpiresAt = op.StartsAt.Add(time.Duration(*g.DurationDays) * 24 * time.Hour)
		if op.ExpiresAt.After(now.Time.Add(2 * 365 * 24 * time.Hour)) {
			return nil, access.Failure(apperror.ValidationFailed)
		}
		if e = q.InsertEntitlement(ctx, packagessql.InsertEntitlementParams{ID: op.EntitlementID, AccountID: state.AccountID, PackageID: state.PackageID, StartsAt: stamp(op.StartsAt), ExpiresAt: stamp(op.ExpiresAt), Source: "admin_grant"}); e != nil {
			return nil, e
		}
	}
	if e = q.InsertGrantOperation(ctx, packagessql.InsertGrantOperationParams{ID: op.ID, GrantID: op.GrantID, Revision: op.Revision, Kind: op.Kind, EntitlementID: text(op.EntitlementID), ActorID: op.ActorID, Reason: op.Reason, StartsAt: stamp(op.StartsAt), ExpiresAt: stamp(op.ExpiresAt), CreatedAt: now}); e != nil {
		return nil, e
	}
	return op, nil
}
