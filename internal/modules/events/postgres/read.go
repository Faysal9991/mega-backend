package postgres

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/events"
	"github.com/Faysal9991/mega-backend/internal/modules/events/postgres/eventssql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"slices"
	"strings"
	"time"
)

func (s *Store) withinRead(ctx context.Context, c access.Credentials, id string, fn func(context.Context, *eventssql.Queries, string) error) error {
	ctx, cancel := context.WithTimeout(ctx, s.budget)
	defer cancel()
	if id != "" && !access.ValidID(id) {
		return events.Fail(apperror.ValidationFailed)
	}
	if e := s.auth(ctx, c); e != nil {
		return e
	}
	targets := []string{}
	if id != "" {
		a, e := eventssql.New(s.pool).Discover(ctx, id)
		if e != nil {
			return safe(e)
		}
		targets = append(targets, a)
	}
	return safe(s.read.AuthorizedTargets(ctx, c, targets, func(ctx context.Context, tx pgx.Tx, a string) error {
		if e := s.live.CheckEventParticipant(ctx, tx, a); e != nil {
			return e
		}
		q := eventssql.New(tx)
		if id != "" {
			if e := visible(ctx, q, a, id); e != nil {
				return e
			}
		}
		return fn(ctx, q, a)
	}))
}
func (s *Store) Get(ctx context.Context, c access.Credentials, id string) (out json.RawMessage, err error) {
	if !access.ValidID(id) {
		return nil, events.Fail(apperror.ValidationFailed)
	}
	err = s.withinRead(ctx, c, id, func(ctx context.Context, q *eventssql.Queries, a string) error {
		v, e := q.Get(ctx, eventssql.GetParams{Viewer: a, Event: id})
		if e != nil {
			return e
		}
		if len(v) == 0 || string(v) == "null" {
			return events.Fail(apperror.NotFound)
		}
		var doc map[string]json.RawMessage
		if e = json.Unmarshal(v, &doc); e != nil {
			return e
		}
		slots, e := q.Slots(ctx, eventssql.SlotsParams{Event: id, Actor: a})
		if e != nil {
			return e
		}
		doc["slots"] = slots
		out, e = json.Marshal(doc)
		return e
	})
	return
}
func cursor(raw string) (time.Time, string, error) {
	if raw == "" {
		return time.Unix(0, 0).UTC(), "", nil
	}
	b, e := base64.RawURLEncoding.DecodeString(raw)
	if e != nil || len(b) > 96 {
		return time.Time{}, "", events.Fail(apperror.ValidationFailed)
	}
	parts := strings.Split(string(b), "|")
	if len(parts) != 2 || !access.ValidID(parts[1]) {
		return time.Time{}, "", events.Fail(apperror.ValidationFailed)
	}
	t, e := time.Parse(time.RFC3339Nano, parts[0])
	if e != nil {
		return time.Time{}, "", events.Fail(apperror.ValidationFailed)
	}
	return t.UTC(), parts[1], nil
}
func (s *Store) List(ctx context.Context, c access.Credentials, mode, mark string, limit int) (out events.Page, err error) {
	out.Items = []json.RawMessage{}
	at, id, e := cursor(mark)
	if e != nil || limit < 1 || limit > 20 || !slices.Contains([]string{"upcoming", "mine", "invited"}, mode) {
		return out, events.Fail(apperror.ValidationFailed)
	}
	err = s.withinRead(ctx, c, "", func(ctx context.Context, q *eventssql.Queries, a string) error {
		params := eventssql.ListParams{Actor: a, AfterTime: ts(at), AfterID: id, PageLimit: int32(limit + 1)}
		var rows []eventssql.ListRow
		var e error
		switch mode {
		case "mine":
			v, er := q.Mine(ctx, eventssql.MineParams(params))
			e = er
			for _, item := range v {
				rows = append(rows, eventssql.ListRow(item))
			}
		case "invited":
			v, er := q.Invited(ctx, eventssql.InvitedParams(params))
			e = er
			for _, item := range v {
				rows = append(rows, eventssql.ListRow(item))
			}
		default:
			rows, e = q.List(ctx, params)
		}
		if e != nil {
			return e
		}
		out.More = len(rows) > limit
		if out.More {
			rows = rows[:limit]
		}
		for _, v := range rows {
			out.Items = append(out.Items, json.RawMessage(v.Document))
		}
		if out.More {
			v := rows[len(rows)-1]
			next := base64.RawURLEncoding.EncodeToString([]byte(v.StartsAt.Time.UTC().Format(time.RFC3339Nano) + "|" + v.ID))
			out.Next = &next
		}
		return nil
	})
	return
}
func (s *Store) People(ctx context.Context, c access.Credentials, id, kind, mark string, limit int) (out events.Page, err error) {
	out.Items = []json.RawMessage{}
	if !access.ValidID(id) || mark != "" && !access.ValidID(mark) || limit < 1 || limit > 20 || kind != "attendees" && kind != "performers" {
		return out, events.Fail(apperror.ValidationFailed)
	}
	err = s.withinRead(ctx, c, id, func(ctx context.Context, q *eventssql.Queries, a string) error {
		ids := []string{}
		if kind == "attendees" {
			rows, e := q.People(ctx, eventssql.PeopleParams{EventID: id, AfterID: mark, Actor: a, PageLimit: int32(limit + 1)})
			if e != nil {
				return e
			}
			for _, v := range rows {
				out.Items = append(out.Items, v.Document)
				ids = append(ids, v.AccountID)
			}
		} else {
			rows, e := q.Performers(ctx, eventssql.PerformersParams{EventID: id, AfterID: mark, Actor: a, PageLimit: int32(limit + 1)})
			if e != nil {
				return e
			}
			for _, v := range rows {
				out.Items = append(out.Items, v.Document)
				ids = append(ids, v.ID)
			}
		}
		out.More = len(out.Items) > limit
		if out.More {
			out.Items = out.Items[:limit]
			next := ids[limit-1]
			out.Next = &next
		}
		return nil
	})
	return
}
func (s *Store) Poster(ctx context.Context, c access.Credentials, id string) (out string, err error) {
	if !access.ValidID(id) {
		return "", events.Fail(apperror.ValidationFailed)
	}
	err = s.withinRead(ctx, c, id, func(ctx context.Context, q *eventssql.Queries, a string) error {
		var e error
		out, e = q.Poster(ctx, eventssql.PosterParams{ID: id, Viewer: a})
		return e
	})
	return
}
func (s *Store) Categories(ctx context.Context, c access.Credentials) (out json.RawMessage, err error) {
	err = s.withinRead(ctx, c, "", func(ctx context.Context, q *eventssql.Queries, _ string) error {
		v, e := q.Categories(ctx)
		out = v
		return e
	})
	return
}

var _ events.API = (*Store)(nil)
