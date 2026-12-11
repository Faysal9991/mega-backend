package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/events"
	"github.com/Faysal9991/mega-backend/internal/modules/events/postgres/eventssql"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/requestmeta"
	"github.com/jackc/pgx/v5"
)

func (s *Store) Category(ctx context.Context, c access.Credentials, key string, in events.CategoryChange) error {
	if !events.Category(in.Code) || !events.Title(in.Label) || in.Revision < 0 || !access.ValidReason(in.Reason) || !access.ValidCorrelation(key) || len(key) > 64 {
		return events.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	b, e := json.Marshal(in)
	if e != nil {
		return safe(e)
	}
	fp := identity.Digest("category:" + string(b))
	return safe(s.guard.Authorized(ctx, c, events.CategoriesManage, false, "", func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		q := eventssql.New(tx)
		old, e := q.Command(ctx, eventssql.CommandParams{ActorID: u.Actor(), Key: key})
		if e == nil {
			if old.Fingerprint != fp {
				return events.Fail(apperror.Conflict)
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		if in.Revision == 0 {
			_, e = q.Category(ctx, eventssql.CategoryParams{Code: in.Code, Label: in.Label, Enabled: in.Enabled, Expected: in.Revision})
		} else {
			_, e = q.UpdateCategory(ctx, eventssql.UpdateCategoryParams{Code: in.Code, Label: in.Label, Enabled: in.Enabled, Expected: in.Revision})
		}
		if errors.Is(e, pgx.ErrNoRows) {
			return events.Fail(apperror.Conflict)
		}
		if e != nil {
			return e
		}
		if e = audit(ctx, q, u.Actor(), "", "category", in.Reason, in); e != nil {
			return e
		}
		correlation := requestmeta.ID(ctx)
		if correlation == "" {
			correlation = access.ID()
		}
		if e = u.Audit(ctx, access.Audit{Actor: u.Actor(), Target: in.Code, Action: events.CategoriesManage, Reason: in.Reason, Correlation: correlation, Fields: []string{"category"}}); e != nil {
			return e
		}
		return q.SaveCommand(ctx, eventssql.SaveCommandParams{ActorID: u.Actor(), Key: key, Fingerprint: fp, Result: "{}"})
	}))
}
