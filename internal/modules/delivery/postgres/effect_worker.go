package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/access/postgres/accesssql"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/deliverysql"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/postgres/effectssql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	platform "github.com/Faysal9991/mega-backend/internal/platform/postgres"
	"github.com/jackc/pgx/v5"
	"slices"
	"time"
)

type effectSink interface {
	SendEffect(context.Context, string, []byte) error
}

func (d *Dispatcher) deliverEffect(ctx context.Context, job deliverysql.ClaimRow) (string, string, error) {
	var payload []byte
	var session string
	giftQueued := false
	txs, e := platform.NewTransactions(d.Repo.pool, time.Second)
	if e != nil {
		return "", "", e
	}
	ctx, cancel := context.WithTimeout(ctx, d.Repo.cfg.DatabaseTimeout)
	defer cancel()
	e = txs.Within(ctx, pgx.TxOptions{}, func(ctx context.Context, tx pgx.Tx) error {
		if e := accesssql.New(tx).LockSecurity(ctx); e != nil {
			return e
		}
		q := effectssql.New(tx)
		leased, e := q.Lease(ctx, effectssql.LeaseParams{ID: job.ID, LeaseID: job.LeaseID})
		if e != nil {
			return e
		}
		if !leased {
			return nil
		}
		if d.Repo.live == nil {
			return errors.New("live authority unavailable")
		}
		now, e := q.Clock(ctx)
		if e != nil {
			return e
		}
		if job.Topic == "gift_effect" {
			var p struct {
				Operation string `json:"operation_id"`
				Version   string `json:"effect_version_id"`
			}
			if json.Unmarshal(job.Payload, &p) != nil || p.Operation != job.AggregateID || !access.ValidID(p.Operation) || !access.ValidID(p.Version) {
				return delivery.ErrPermanent
			}
			gift, e := q.Gift(ctx, p.Operation)
			if errors.Is(e, pgx.ErrNoRows) {
				return nil
			}
			if e != nil {
				return e
			}
			raw, e := q.Version(ctx, p.Version)
			if e != nil {
				return e
			}
			v := effectssql.CatalogRow(raw)
			if !effectActive(v, now.Time) || v.GiftID.String != gift.GiftID || !slices.Contains(v.Triggers, "gift") {
				return nil
			}
			for _, a := range []string{gift.SenderID, gift.RecipientID} {
				if e := d.Repo.live.ValidateEffect(ctx, tx, gift.RoomID, gift.SessionID, a, false); e != nil {
					return effectDenial(e)
				}
			}
			_, e = d.Repo.addEffect(ctx, tx, q, v, gift.RoomID, gift.SessionID, gift.SenderID, "gift", "gift", gift.OperationID, now.Time)
			if e != nil && apperror.Public(e).Code() == apperror.RateLimited {
				return nil
			}
			if e == nil {
				giftQueued = true
			}
			return e
		}
		event, e := q.Event(ctx, job.AggregateID)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		if e != nil {
			return e
		}
		v, e := q.Catalog(ctx, event.EffectID)
		if e != nil {
			return e
		}
		if !event.ExpiresAt.Time.After(now.Time) || !effectActive(v, now.Time) || v.ID_2 != event.EffectVersionID {
			return nil
		}
		if e := d.Repo.live.ValidateEffect(ctx, tx, event.RoomID, event.SessionID, event.ActorID, false); e != nil {
			return effectDenial(e)
		}
		gate, e := deliverysql.New(tx).LiveSession(ctx, deliverysql.LiveSessionParams{ID: event.RoomID, SessionID: event.SessionID})
		if e != nil {
			return e
		}
		if gate.Synchronizing {
			return errors.New("room reconciliation pending")
		}
		payload = append([]byte(nil), event.Payload...)
		session = event.SessionID
		return nil
	})
	if e != nil {
		return "", "", e
	}
	if giftQueued {
		return "delivered", "", nil
	}
	if len(payload) == 0 {
		return "skipped", "EFFECT_INACTIVE", nil
	}
	sink, ok := d.Rooms.(effectSink)
	if !ok {
		return "", "", errors.New("effect provider unavailable")
	}
	remote, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	return "delivered", "", sink.SendEffect(remote, session, payload)
}
func effectDenial(e error) error {
	if e == nil {
		return nil
	}
	switch apperror.Public(e).Code() {
	case apperror.Forbidden, apperror.NotFound, apperror.Conflict, apperror.Unauthenticated:
		return nil
	}
	return e
}
