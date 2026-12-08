package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/deliverysql"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/effectssql"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/intents"
	"github.com/Faysal9991/mega-backend/internal/modules/effects"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/identity/postgres/identitysql"
	livepg "github.com/Faysal9991/mega-backend/internal/modules/live/postgres"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"slices"
	"time"
)

func (r *Repository) WithLive(l *livepg.Repository) { r.live = l }
func effectActive(v effectssql.CatalogRow, now time.Time) bool {
	return v.CurrentEnabled && v.Enabled && v.CurrentVersion.String == v.ID_2 && v.AssetState == "ready" && v.Purpose == "room_effect" && v.PublicUrl != "" && v.ApprovedKey != "" && v.AssetExpiry.Time.After(now) && v.ValidUntil.Time.After(now) && v.AssetDuration >= 0 && v.AssetDuration <= effects.MaxDurationMS && effects.Profile(v.Format, v.ProcessingProfile)
}
func effectView(v effectssql.CatalogRow, now time.Time) map[string]any {
	return map[string]any{"effect_id": v.EffectID, "version_id": v.ID_2, "name": v.Name, "effect_type": v.EffectType, "asset": effects.Asset{ID: v.AssetID, Format: v.Format, URL: v.PublicUrl, Profile: v.ProcessingProfile}, "duration_ms": v.DurationMs, "priority": v.Priority, "enabled": v.Enabled, "effective": effectActive(v, now), "triggers": v.Triggers, "gift_id": v.GiftID.String, "valid_until": v.ValidUntil.Time.UTC(), "created_at": v.CreatedAt.Time.UTC()}
}
func (r *Repository) PutEffect(ctx context.Context, c access.Credentials, id, key string, in effects.Change) (any, error) {
	if !in.Valid() || id != "" && !access.ValidID(id) {
		return nil, delivery.Fail(apperror.ValidationFailed)
	}
	in.ValidUntil = in.ValidUntil.UTC()
	return r.command(ctx, c, effects.Manage, "effects.configure", key, in.Reason, struct {
		ID    string
		Input effects.Change
	}{id, in}, func(ctx context.Context, tx pgx.Tx, u access.Unit) (any, string, error) {
		q := effectssql.New(tx)
		now, e := q.Clock(ctx)
		if e != nil {
			return nil, "", e
		}
		if !in.ValidUntil.After(now.Time) || in.ValidUntil.After(now.Time.Add(180*24*time.Hour)) {
			return nil, "", delivery.Fail(apperror.ValidationFailed)
		}
		if id == "" {
			if in.Previous != "" {
				return nil, "", delivery.Fail(apperror.Conflict)
			}
			count, e := q.CatalogCount(ctx)
			if e != nil {
				return nil, "", e
			}
			if count >= 64 {
				return nil, "", delivery.Fail(apperror.Conflict)
			}
			id = access.ID()
			if e = q.NewCatalog(ctx, id); e != nil {
				return nil, "", e
			}
		} else {
			old, e := q.Catalog(ctx, id)
			if e != nil {
				return nil, "", e
			}
			if old.ID_2 != in.Previous {
				return nil, "", delivery.Fail(apperror.Conflict)
			}
		}
		a, e := q.Asset(ctx, in.Asset)
		if e != nil {
			return nil, "", e
		}
		if a.Purpose != "room_effect" || in.Enabled && (a.State != "ready" || a.Format != in.Format || a.PublicUrl == "" || a.ApprovedKey == "" || !a.ExpiresAt.Time.After(now.Time) || a.DurationMs > effects.MaxDurationMS || !effects.Profile(a.Format, a.ProcessingProfile)) {
			return nil, "", delivery.Fail(apperror.ValidationFailed)
		}
		version := access.ID()
		b, e := json.Marshal(in)
		if e != nil {
			return nil, "", e
		}
		if e = q.VersionAdd(ctx, effectssql.VersionAddParams{ID: version, EffectID: id, ActorID: u.Actor(), Details: string(b)}); e != nil {
			return nil, "", e
		}
		if e = q.Point(ctx, effectssql.PointParams{ID: id, CurrentVersion: pgtype.Text{String: version, Valid: true}, Enabled: in.Enabled, Gift: in.Gift}); e != nil {
			return nil, "", e
		}
		v, e := q.Catalog(ctx, id)
		return effectView(v, now.Time), id, e
	})
}
func (r *Repository) Effect(ctx context.Context, c access.Credentials, id string) (out any, err error) {
	if !access.ValidID(id) {
		return nil, delivery.Fail(apperror.ValidationFailed)
	}
	err = r.effectRead(ctx, c, effects.Manage, func(ctx context.Context, tx pgx.Tx, _ access.ReadUnit) error {
		q := effectssql.New(tx)
		v, e := q.Catalog(ctx, id)
		if e != nil {
			return e
		}
		now, e := q.Clock(ctx)
		if e != nil {
			return e
		}
		out = effectView(v, now.Time)
		return nil
	})
	return
}
func (r *Repository) Effects(ctx context.Context, c access.Credentials, cursor string, limit int) (out delivery.Page, err error) {
	if !ValidPage(cursor, limit) || limit > 20 {
		return out, delivery.Fail(apperror.ValidationFailed)
	}
	out.Limit = limit
	err = r.effectRead(ctx, c, effects.Manage, func(ctx context.Context, tx pgx.Tx, _ access.ReadUnit) error {
		rows, e := effectssql.New(tx).List(ctx, effectssql.ListParams{ID: cursor, Limit: int32(limit + 1)})
		if e != nil {
			return e
		}
		items := []json.RawMessage{}
		for i, v := range rows {
			if i == limit {
				out.More = true
				break
			}
			items = append(items, v.Document)
			out.Next = v.ID
		}
		out.Data = items
		return nil
	})
	return
}
func (r *Repository) LinkEffect(ctx context.Context, c access.Credentials, id, event, key, reason string) (any, error) {
	if !access.ValidID(id) || !access.ValidID(event) {
		return nil, delivery.Fail(apperror.ValidationFailed)
	}
	return r.command(ctx, c, effects.Manage, "effects.link", key, reason, []string{id, event, reason}, func(ctx context.Context, tx pgx.Tx, u access.Unit) (any, string, error) {
		q := effectssql.New(tx)
		v, e := q.Catalog(ctx, id)
		if e != nil {
			return nil, "", e
		}
		now, e := q.Clock(ctx)
		if e != nil {
			return nil, "", e
		}
		if !effectActive(v, now.Time) || !slices.Contains(v.Triggers, "scheduled_event") {
			return nil, "", delivery.Fail(apperror.Conflict)
		}
		a, e := q.LinkAuthority(ctx, effectssql.LinkAuthorityParams{Viewer: u.Actor(), Event: event})
		if e != nil {
			return nil, "", e
		}
		if a.OwnerID != u.Actor() && !u.Effective().Allows("events.manage") || !a.Visible {
			return nil, "", delivery.Fail(apperror.Forbidden)
		}
		e = q.Link(ctx, effectssql.LinkParams{EventID: event, EffectID: id})
		return map[string]string{"event_id": event, "effect_id": id}, event, e
	})
}
func (r *Repository) TriggerEffect(ctx context.Context, c access.Credentials, id, key string, in effects.Request) (out any, err error) {
	if !access.ValidID(id) || !in.Valid() || !access.ValidCorrelation(key) || len(key) > 64 {
		return nil, delivery.Fail(apperror.ValidationFailed)
	}
	fp, e := delivery.Fingerprint(struct {
		ID    string
		Input effects.Request
	}{id, in})
	if e != nil {
		return nil, safe(e)
	}
	err = r.within(ctx, c, effects.Trigger, func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		if r.live == nil {
			return delivery.Fail(apperror.ServiceUnavailable)
		}
		if e := r.live.ValidateEffect(ctx, tx, in.Room, in.Session, u.Actor(), in.Category == "host_entrance"); e != nil {
			return e
		}
		q := effectssql.New(tx)
		v, e := q.Catalog(ctx, id)
		if e != nil {
			return e
		}
		now, e := q.Clock(ctx)
		if e != nil {
			return e
		}
		if !effectActive(v, now.Time) || !slices.Contains(v.Triggers, in.Category) {
			return delivery.Fail(apperror.Conflict)
		}
		if in.Category == "scheduled_event" {
			linked, e := q.Linked(ctx, effectssql.LinkedParams{Event: in.Scheduled, Effect: id, Room: in.Room, Viewer: u.Actor()})
			if e != nil {
				return e
			}
			if !linked {
				return delivery.Fail(apperror.Forbidden)
			}
		}
		dq := deliverysql.New(tx)
		old, e := dq.Command(ctx, deliverysql.CommandParams{ActorID: u.Actor(), Kind: "effects.trigger", Key: key})
		if e == nil {
			if old.Fingerprint != fp {
				return delivery.Fail(apperror.Conflict)
			}
			out = json.RawMessage(old.Result)
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		event, e := r.addEffect(ctx, tx, q, v, in.Room, in.Session, u.Actor(), in.Category, "test", access.ID(), now.Time)
		if e != nil {
			return e
		}
		out = event
		if e = audit(ctx, u, event.ID, "effects.trigger", in.Reason); e != nil {
			return e
		}
		b, e := json.Marshal(event)
		if e != nil {
			return e
		}
		return dq.SaveCommand(ctx, deliverysql.SaveCommandParams{ActorID: u.Actor(), Kind: "effects.trigger", Key: key, Fingerprint: fp, Result: string(b)})
	})
	return
}
func (r *Repository) addEffect(ctx context.Context, tx pgx.Tx, q *effectssql.Queries, v effectssql.CatalogRow, room, session, actor, category, sourceKind, sourceID string, now time.Time) (out effects.Event, err error) {
	old, e := q.Source(ctx, effectssql.SourceParams{SourceKind: sourceKind, SourceID: sourceID})
	if e == nil {
		err = json.Unmarshal(old, &out)
		return
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	attempts, e := identitysql.New(tx).Rate(ctx, identity.Digest("effect-trigger:"+actor))
	if e != nil {
		return out, e
	}
	if attempts > 6 {
		return out, delivery.Fail(apperror.RateLimited)
	}
	n, e := q.Rate(ctx, room)
	if e != nil {
		return out, e
	}
	pending, e := q.Pending(ctx, session)
	if e != nil {
		return out, e
	}
	if n.Recent >= 10 || n.Active >= effects.MaxActive || pending >= effects.MaxPending {
		return out, delivery.Fail(apperror.RateLimited)
	}
	seq, e := q.Stream(ctx, effectssql.StreamParams{SessionID: session, RoomID: room})
	if e != nil {
		return out, e
	}
	out = effects.Event{ID: access.ID(), Type: "room.effect.v1", Room: room, Session: session, Actor: actor, Effect: v.EffectID, Version: v.ID_2, Sequence: seq, At: now.UTC(), Expires: now.UTC().Add(time.Duration(v.DurationMs) * time.Millisecond), DurationMS: v.DurationMs, Priority: v.Priority, Category: category, Asset: effects.Asset{ID: v.AssetID, Format: v.Format, URL: v.PublicUrl, Profile: v.ProcessingProfile}}
	b, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	if len(b) > 2048 {
		return out, delivery.Fail(apperror.ValidationFailed)
	}
	if e = q.AddEvent(ctx, effectssql.AddEventParams{ID: out.ID, RoomID: room, SessionID: session, Sequence: seq, EffectID: v.EffectID, EffectVersionID: v.ID_2, ActorID: actor, SourceKind: sourceKind, SourceID: sourceID, CreatedAt: stamp(now), ExpiresAt: stamp(out.Expires), Payload: string(b)}); e != nil {
		return out, e
	}
	err = intents.Enqueue(ctx, tx, out.ID, "room_effect", out.ID, map[string]string{"event_id": out.ID}, now)
	return
}
func (r *Repository) ActiveEffects(ctx context.Context, c access.Credentials, room, session string, after int64) (out []json.RawMessage, err error) {
	out = []json.RawMessage{}
	if !access.ValidID(room) || !access.ValidID(session) || after < 0 {
		return out, delivery.Fail(apperror.ValidationFailed)
	}
	err = r.effectRead(ctx, c, "", func(ctx context.Context, tx pgx.Tx, u access.ReadUnit) error {
		if r.live == nil {
			return delivery.Fail(apperror.ServiceUnavailable)
		}
		if e := r.live.ValidateEffect(ctx, tx, room, session, u.Actor(), false); e != nil {
			return e
		}
		rows, e := effectssql.New(tx).Active(ctx, effectssql.ActiveParams{SessionID: session, AfterSequence: after})
		if e != nil {
			return e
		}
		for _, v := range rows {
			out = append(out, json.RawMessage(v))
		}
		return nil
	})
	return
}

type effectReadGuard interface {
	AuthorizedRead(context.Context, access.Credentials, string, func(context.Context, pgx.Tx, access.ReadUnit) error) error
}

func (r *Repository) effectRead(ctx context.Context, c access.Credentials, permission string, fn func(context.Context, pgx.Tx, access.ReadUnit) error) error {
	ctx, cancel := context.WithTimeout(ctx, r.cfg.DatabaseTimeout)
	defer cancel()
	g, ok := r.guard.(effectReadGuard)
	if !ok {
		return delivery.Fail(apperror.ServiceUnavailable)
	}
	return safe(g.AuthorizedRead(ctx, c, permission, fn))
}
