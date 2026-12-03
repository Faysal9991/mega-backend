package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/svga"
	"sort"

	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/packages"
	"github.com/Faysal9991/mega-backend/internal/modules/packages/postgres/packagessql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) saveVisuals(ctx context.Context, tx pgx.Tx, u access.Unit, in packages.Command) (packages.VisualVersion, error) {
	q := packagessql.New(tx)
	v := in.Visuals
	if _, e := q.GetPackage(ctx, in.ID); e != nil {
		return packages.VisualVersion{}, e
	}
	categories := []string{}
	for category := range v.Assets {
		categories = append(categories, category)
	}
	sort.Strings(categories)
	for _, category := range categories {
		a, e := q.PackageVisualAsset(ctx, packagessql.PackageVisualAssetParams{ID: v.Assets[category], PackageID: text(in.ID), Purpose: packages.VisualPurpose(category), OwnerID: u.Actor()})
		if e != nil {
			if errors.Is(e, pgx.ErrNoRows) {
				return packages.VisualVersion{}, access.Failure(apperror.Conflict)
			}
			return packages.VisualVersion{}, e
		}
		overlay := category == "profile_frame" || category == "comment_frame" || category == "chat_bubble_frame"
		validFormat := a.Format == "png" || a.Format == "gif" || a.Format == "svga" && a.ProcessingProfile == svga.Profile
		if !validFormat || overlay && !(a.Format == "png" && a.Transparent || a.Format == "svga" && a.OverlayEligible) || category == "vehicle" && a.Format != "svga" || category == "entrance" && a.Format != "gif" && a.Format != "svga" {
			return packages.VisualVersion{}, access.Failure(apperror.Conflict)
		}

	}
	id := access.ID()
	if e := q.InsertVisualVersion(ctx, packagessql.InsertVisualVersionParams{ID: id, PackageID: in.ID, PreviousID: text(v.Previous), Priority: v.Priority, BubbleColor: v.BubbleColor, ActorID: u.Actor(), Reason: in.Reason}); e != nil {
		return packages.VisualVersion{}, e
	}
	for _, category := range categories {
		if e := q.InsertVisualAsset(ctx, packagessql.InsertVisualAssetParams{VersionID: id, Category: category, AssetID: v.Assets[category]}); e != nil {
			return packages.VisualVersion{}, e
		}
	}
	if _, e := q.SwitchVisualVersion(ctx, packagessql.SwitchVisualVersionParams{PackageID: in.ID, VersionID: id, Previous: v.Previous}); e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return packages.VisualVersion{}, access.Failure(apperror.Conflict)
		}
		return packages.VisualVersion{}, e
	}
	stored, e := q.VisualVersion(ctx, in.ID)
	if e != nil {
		return packages.VisualVersion{}, e
	}
	return visual(stored)
}
func visual(v packagessql.VisualVersionRow) (packages.VisualVersion, error) {
	assets := map[string]string{}
	// Values were constructed by PostgreSQL from validated normalized references.
	if e := json.Unmarshal([]byte(v.Assets), &assets); e != nil {
		return packages.VisualVersion{}, e
	}
	return packages.VisualVersion{ID: v.ID, PackageID: v.PackageID, VisualConfig: packages.VisualConfig{Previous: v.PreviousID.String, Priority: v.Priority, BubbleColor: v.BubbleColor, Assets: assets}, CreatedAt: v.CreatedAt.Time.UTC()}, nil
}
