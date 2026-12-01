// Package projection exposes package-owned read projections inside a caller's
// existing authorized transaction. It performs no authentication or writes.
package projection

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Faysal9991/mega-backend/internal/modules/packages/postgres/packagessql"
)

func Visuals(ctx context.Context, db packagessql.DBTX, account string) ([]json.RawMessage, error) {
	rows, e := packagessql.New(db).EffectiveVisuals(ctx, account)
	if e != nil {
		return nil, e
	}
	out := make([]json.RawMessage, 0, len(rows))
	for _, v := range rows {
		if !json.Valid([]byte(v)) {
			return nil, errors.New("packages: invalid visual projection")
		}
		out = append(out, json.RawMessage(v))
	}
	return out, nil
}
