package postgres

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/packages"
	"github.com/Faysal9991/mega-backend/internal/modules/packages/postgres/packagessql"
	"github.com/Faysal9991/mega-backend/internal/modules/packages/postgres/projection"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"time"
)

func (r *Repository) Read(ctx context.Context, c access.Credentials, in packages.Query) (out packages.Page, err error) {
	if in.Limit < 1 || in.Limit > 50 || in.Cursor != "" && !access.ValidID(in.Cursor) || in.ID != "" && !access.ValidID(in.ID) {
		return out, access.Failure(apperror.ValidationFailed)
	}
	permission := ""
	admin := false
	switch in.Kind {
	case "admin.packages", "history", "subscribers", "visuals", "visual.history":
		permission = "packages.manage"
		admin = true
	case "purchases":
		permission = "packages.purchases.read"
		admin = true
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out.Limit = in.Limit
	err = r.guard.Authorized(ctx, c, permission, false, "", func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		q := packagessql.New(tx)
		limit := int32(in.Limit + 1)
		switch in.Kind {
		case "effective.visuals":
			target := u.Actor()
			if in.ID != "" {
				target = in.ID
				eligible, e := q.GrantTargetEligible(ctx, target)
				if e != nil {
					return e
				}
				if !eligible {
					return access.Failure(apperror.NotFound)
				}
			}
			values, e := projection.Visuals(ctx, tx, target)
			if e != nil {
				return e
			}
			out.Items = values
		case "visuals":
			v, e := q.VisualVersion(ctx, in.ID)
			if e != nil {
				return e
			}
			result, e := visual(v)
			if e != nil {
				return e
			}
			out.Items = result
		case "visual.history":
			rows, e := q.VisualHistory(ctx, packagessql.VisualHistoryParams{PackageID: in.ID, ID: in.Cursor, PageLimit: limit})
			if e != nil {
				return e
			}
			items := []packages.VisualVersion{}
			for i, v := range rows {
				if i == in.Limit {
					out.More = true
					break
				}
				result, e := visual(packagessql.VisualVersionRow(v))
				if e != nil {
					return e
				}
				items = append(items, result)
				out.Next = v.ID
			}
			out.Items = items
		case "grant.history":
			if !u.Effective().Allows("packages.grant") && !u.Effective().Allows("packages.revoke") {
				return access.Failure(apperror.Forbidden)
			}
			rows, e := q.GrantHistory(ctx, packagessql.GrantHistoryParams{GrantID: in.ID, Cursor: in.Cursor, PageLimit: limit})
			if e != nil {
				return e
			}
			items := []packages.GrantOperation{}
			for i, v := range rows {
				if i == in.Limit {
					out.More = true
					break
				}
				items = append(items, packages.GrantOperation{ID: v.ID, GrantID: v.GrantID, EntitlementID: v.EntitlementID.String, Revision: v.Revision, Kind: v.Kind, AccountID: v.AccountID, PackageID: v.PackageID, VersionID: v.VersionID, ActorID: v.ActorID, Reason: v.Reason, StartsAt: v.StartsAt.Time.UTC(), ExpiresAt: v.ExpiresAt.Time.UTC(), CreatedAt: v.CreatedAt.Time.UTC()})
				out.Next = v.ID
			}
			out.Items = items
		case "grants":
			rows, e := q.MyGrants(ctx, packagessql.MyGrantsParams{AccountID: u.Actor(), ID: in.Cursor, PageLimit: limit})
			if e != nil {
				return e
			}
			items := []any{}
			for i, v := range rows {
				if i == in.Limit {
					out.More = true
					break
				}
				var revoked *time.Time
				if v.RevokedAt.Valid {
					at := v.RevokedAt.Time.UTC()
					revoked = &at
				}
				items = append(items, map[string]any{"grant_id": v.ID, "account_id": v.AccountID, "package_id": v.PackageID, "version_id": v.VersionID, "administrator_id": v.ActorID, "reason": v.Reason, "created_at": v.CreatedAt.Time.UTC(), "source": "admin_grant", "operation_id": v.OperationID, "revision": v.Revision, "starts_at": v.StartsAt.Time.UTC(), "expires_at": v.ExpiresAt.Time.UTC(), "revoked_at": revoked})
				out.Next = v.ID
			}
			out.Items = items
		case "packages", "admin.packages":
			rows, e := q.Packages(ctx, packagessql.PackagesParams{ID: in.Cursor, Admin: admin, PageLimit: limit})
			if e != nil {
				return e
			}
			items := []packages.Definition{}
			for i, v := range rows {
				if i == in.Limit {
					out.More = true
					break
				}
				items = append(items, definition(packagessql.GetPackageRow(v)))
				out.Next = v.ID
			}
			out.Items = items
		case "package":
			v, e := q.GetPackage(ctx, in.ID)
			if e != nil {
				return e
			}
			if !v.Active {
				return access.Failure(apperror.NotFound)
			}
			out.Items = definition(v)
		case "entitlements":
			rows, e := q.Entitlements(ctx, packagessql.EntitlementsParams{AccountID: u.Actor(), ID: in.Cursor, PageLimit: limit})
			if e != nil {
				return e
			}
			items := []packages.Entitlement{}
			for i, v := range rows {
				if i == in.Limit {
					out.More = true
					break
				}
				items = append(items, packages.Entitlement{ID: v.ID, AccountID: v.AccountID, PackageID: v.PackageID, StartsAt: v.StartsAt.Time, ExpiresAt: v.ExpiresAt.Time, Source: v.Source, Powers: v.Powers, GrantID: v.GrantID})
				out.Next = v.ID
			}
			out.Items = items
		case "history":
			current, e := q.GetPackage(ctx, in.ID)
			if e != nil {
				return e
			}
			rows, e := q.VersionHistory(ctx, packagessql.VersionHistoryParams{PackageID: in.ID, ID: in.Cursor, PageLimit: limit})
			if e != nil {
				return e
			}
			items := []packages.Definition{}
			for i, v := range rows {
				if i == in.Limit {
					out.More = true
					break
				}
				items = append(items, packages.Definition{ID: v.PackageID, Code: current.Code, Version: v.ID, Name: v.Name, Description: v.Description, Price: v.Price, Duration: v.DurationSeconds, Powers: v.Powers, Badge: v.BadgeAssetID.String, Entrance: v.EntranceAssetID.String, Priority: v.ListingPriority, Active: v.Active, CreatedAt: v.CreatedAt.Time.UTC()})
				out.Next = v.ID
			}
			out.Items = items
		case "subscribers":
			rows, e := q.Subscribers(ctx, packagessql.SubscribersParams{PackageID: in.ID, ID: in.Cursor, PageLimit: limit})
			if e != nil {
				return e
			}
			items := []packages.Entitlement{}
			for i, v := range rows {
				if i == in.Limit {
					out.More = true
					break
				}
				items = append(items, packages.Entitlement{ID: v.ID, AccountID: v.AccountID, PackageID: v.PackageID, StartsAt: v.StartsAt.Time, ExpiresAt: v.ExpiresAt.Time, Source: v.Source, Powers: []string{}})
				out.Next = v.ID
			}
			out.Items = items
		case "purchases", "my.purchases":
			rows, e := q.Purchases(ctx, packagessql.PurchasesParams{AccountID: u.Actor(), Admin: admin, Cursor: in.Cursor, PageLimit: limit})
			if e != nil {
				return e
			}
			items := []packages.Purchase{}
			for i, v := range rows {
				if i == in.Limit {
					out.More = true
					break
				}
				items = append(items, packages.Purchase{AccountID: v.AccountID, CreatedAt: v.CreatedAt.Time.UTC(), StartsAt: v.StartsAt.Time.UTC(), ExpiresAt: v.ExpiresAt.Time.UTC(), OperationID: v.OperationID, PackageID: v.PackageID, VersionID: v.VersionID, EntitlementID: v.EntitlementID, Price: v.Price, FinancialStatus: "committed"})
				out.Next = v.OperationID
			}
			out.Items = items
		default:
			return access.Failure(apperror.ValidationFailed)
		}
		return nil
	})
	return out, safe(err)
}
