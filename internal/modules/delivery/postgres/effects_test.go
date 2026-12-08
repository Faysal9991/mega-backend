package postgres

import (
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/effectssql"
	"github.com/jackc/pgx/v5/pgtype"
	"testing"
	"time"
)

func TestEffectiveMetadataRejectsDisabledExpiredUnapproved(t *testing.T) {
	now := time.Now().UTC()
	v := effectssql.CatalogRow{Format: "png", ProcessingProfile: "package-raster-v1", CurrentEnabled: true, Enabled: true, CurrentVersion: pgtype.Text{String: "version", Valid: true}, ID_2: "version", AssetState: "ready", Purpose: "room_effect", PublicUrl: "https://approved.invalid/asset", ApprovedKey: "approved/asset", AssetExpiry: stamp(now.Add(time.Hour)), ValidUntil: stamp(now.Add(time.Hour))}
	if !effectActive(v, now) {
		t.Fatal("active configuration")
	}
	for _, mutate := range []func(*effectssql.CatalogRow){func(v *effectssql.CatalogRow) { v.CurrentEnabled = false }, func(v *effectssql.CatalogRow) { v.AssetExpiry = stamp(now) }, func(v *effectssql.CatalogRow) { v.ValidUntil = stamp(now) }, func(v *effectssql.CatalogRow) { v.CurrentVersion.String = "new" }, func(v *effectssql.CatalogRow) { v.AssetState = "processing" }, func(v *effectssql.CatalogRow) { v.Purpose = "vehicle_effect" }, func(v *effectssql.CatalogRow) { v.AssetDuration = 30001 }} {
		copy := v
		mutate(&copy)
		if effectActive(copy, now) {
			t.Fatal("inactive media/configuration accepted")
		}
	}
}
