package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/calling"
	"github.com/Faysal9991/mega-backend/internal/modules/calling/postgres/callingsql"
	"github.com/Faysal9991/mega-backend/internal/modules/identity"
	"github.com/Faysal9991/mega-backend/internal/modules/wallet"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/Faysal9991/mega-backend/internal/platform/requestmeta"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"math"
	"slices"
	"strconv"
	"time"
)

func qPricingReady(ctx context.Context, p *pgxpool.Pool) (bool, error) {
	return callingsql.New(p).PricingReady(ctx)
}
func (s *Store) WithPayments(p wallet.PrivateCallPayments) *Store {
	if p != nil {
		s.payments = p
	}
	return s
}
func kindValid(k string) bool { return k == "audio" || k == "video" }
func keyValid(k string) bool  { return len(k) <= 64 && access.ValidCorrelation(k) }
func nullableText(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	v := t.String
	return &v
}
func price(v callingsql.AppCallPriceVersion) calling.Price {
	var rate *int64
	if v.Rate.Valid {
		r := v.Rate.Int64
		rate = &r
	}
	return calling.Price{ID: v.ID, Type: v.CallType, Revision: v.Revision, Previous: nullableText(v.PreviousID), Rate: rate, Requested: v.ChargesRequested, Enabled: false, Unit: v.Unit, Approval: "unapproved", Actor: nullableText(v.ActorID), Reason: v.Reason, Created: v.CreatedAt.Time.UTC()}
}
func publicPrice(v callingsql.AppCallPriceVersion) calling.PublicPrice {
	p := price(v)
	return calling.PublicPrice{ID: p.ID, Type: p.Type, Revision: p.Revision, Rate: p.Rate, Requested: p.Requested, Enabled: false, Unit: p.Unit, Approval: p.Approval}
}
func fingerprint(v any) (string, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	return identity.Digest(string(b)), nil
}
func (s *Store) Price(ctx context.Context, c access.Credentials, kind string) (out calling.Price, err error) {
	if !kindValid(kind) {
		return out, calling.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.limits.Database)
	defer cancel()
	err = safe(s.staff.Authorized(ctx, c, calling.PricingRead, false, "", func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		v, e := callingsql.New(tx).CurrentPrice(ctx, kind)
		if e == nil {
			out = price(v)
		}
		if e != nil {
			return e
		}
		return priceReadAudit(ctx, u, kind)
	}))
	return
}
func (s *Store) Prices(ctx context.Context, c access.Credentials, kind, cursor string, limit int) (out calling.PricePage, err error) {
	out.Items = []calling.Price{}
	before := int64(math.MaxInt64)
	if cursor != "" {
		before, err = strconv.ParseInt(cursor, 10, 64)
	}
	if err != nil || before < 1 || !kindValid(kind) || limit < 1 || limit > 50 {
		return out, calling.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.limits.Database)
	defer cancel()
	err = safe(s.staff.Authorized(ctx, c, calling.PricingRead, false, "", func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		rows, e := callingsql.New(tx).PriceHistory(ctx, callingsql.PriceHistoryParams{CallType: kind, BeforeRevision: before, PageLimit: int32(limit + 1)})
		if e != nil {
			return e
		}
		if len(rows) > limit {
			out.More = true
			rows = rows[:limit]
			n := strconv.FormatInt(rows[len(rows)-1].Revision-1, 10)
			out.Next = &n
		}
		for _, v := range rows {
			out.Items = append(out.Items, price(v))
		}
		return priceReadAudit(ctx, u, kind)
	}))
	return
}
func (s *Store) ChangePrice(ctx context.Context, c access.Credentials, kind, key string, in calling.PriceChange) (out calling.Price, err error) {
	if !kindValid(kind) || !keyValid(key) || !in.Valid() {
		return out, calling.Fail(apperror.ValidationFailed)
	}
	fp, e := fingerprint(struct {
		Kind   string
		Change calling.PriceChange
	}{kind, in})
	if e != nil {
		return out, safe(e)
	}
	ctx, cancel := context.WithTimeout(ctx, s.limits.Database)
	defer cancel()
	err = safe(s.staff.Authorized(ctx, c, calling.PricingWrite, false, "", func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		q := callingsql.New(tx)
		old, e := q.PriceCommand(ctx, callingsql.PriceCommandParams{ActorID: u.Actor(), Key: key})
		if e == nil {
			if old.Fingerprint != fp {
				return calling.Fail(apperror.Conflict)
			}
			v, e := q.Price(ctx, old.VersionID)
			if e == nil {
				out = price(v)
			}
			return e
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		head, e := q.WritePrice(ctx, kind)
		if e != nil {
			return e
		}
		if head.ID != in.Previous || head.Revision == math.MaxInt64 {
			return calling.Fail(apperror.Conflict)
		}
		v, e := q.InsertPrice(ctx, callingsql.InsertPriceParams{ID: access.ID(), CallType: kind, Revision: head.Revision + 1, PreviousID: pgtype.Text{String: head.ID, Valid: true}, Rate: pgtype.Int8{Int64: in.Rate, Valid: true}, ChargesRequested: in.Requested, ActorID: pgtype.Text{String: u.Actor(), Valid: true}, Reason: in.Reason})
		if e != nil {
			return e
		}
		if e = q.HeadPrice(ctx, callingsql.HeadPriceParams{CallType: kind, VersionID: v.ID}); e != nil {
			return e
		}
		correlation := requestmeta.ID(ctx)
		if correlation == "" {
			correlation = access.ID()
		}
		if e = u.Audit(ctx, access.Audit{Actor: u.Actor(), Target: v.ID, Action: calling.PricingWrite, Reason: in.Reason, Correlation: correlation, Fields: []string{"rate_units_per_minute", "charges_requested"}}); e != nil {
			return e
		}
		out = price(v)
		return q.SavePriceCommand(ctx, callingsql.SavePriceCommandParams{ActorID: u.Actor(), Key: key, Fingerprint: fp, VersionID: v.ID})
	}))
	return
}
func (s *Store) Quote(ctx context.Context, c access.Credentials, conversation, kind, key string) (out calling.Quote, err error) {
	if e := s.admit(); e != nil {
		return out, e
	}
	if !kindValid(kind) || !keyValid(key) || !access.ValidID(conversation) {
		return out, calling.Fail(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, s.limits.Database)
	defer cancel()
	p, e := s.principal(ctx, c)
	if e != nil {
		return out, e
	}
	peer, e := callingsql.New(s.pool).Conversation(ctx, callingsql.ConversationParams{ID: conversation, Actor: p.Account.ID})
	if e != nil {
		return out, safe(e)
	}
	fp, e := fingerprint([]string{conversation, kind, p.SessionID})
	if e != nil {
		return out, safe(e)
	}
	err = safe(s.guard.Authorized(ctx, c, peer, func(ctx context.Context, tx pgx.Tx, actor string) error {
		q := callingsql.New(tx)
		allowed, e := q.Allowed(ctx, callingsql.AllowedParams{Viewer: actor, Conversation: conversation})
		if e != nil {
			return e
		}
		if !allowed {
			return calling.Fail(apperror.Forbidden)
		}
		current, e := q.LockPrice(ctx, kind)
		if e != nil {
			return e
		}
		now, e := q.Clock(ctx)
		if e != nil {
			return e
		}
		v, e := q.QuoteCommand(ctx, callingsql.QuoteCommandParams{ActorID: actor, Key: key})
		if e == nil {
			if v.Fingerprint != fp {
				return calling.Fail(apperror.Conflict)
			}
		} else if !errors.Is(e, pgx.ErrNoRows) {
			return e
		} else {
			v, e = q.SaveQuote(ctx, callingsql.SaveQuoteParams{ID: access.ID(), ActorID: actor, SessionID: p.SessionID, ConversationID: conversation, CallType: kind, VersionID: current.ID, Key: key, Fingerprint: fp, CreatedAt: now, ExpiresAt: ts(now.Time.Add(time.Minute))})
			if e != nil {
				return e
			}
		}
		version := current
		if v.VersionID != current.ID {
			version, e = q.Price(ctx, v.VersionID)
			if e != nil {
				return e
			}
		}
		used, e := q.QuoteUsed(ctx, pgtype.Text{String: v.ID, Valid: true})
		if e != nil {
			return e
		}
		out = calling.Quote{ID: v.ID, Conversation: conversation, Price: publicPrice(version), Created: v.CreatedAt.Time.UTC(), Expires: v.ExpiresAt.Time.UTC(), Valid: v.VersionID == current.ID && now.Time.Before(v.ExpiresAt.Time) && !used, State: calling.BillingState(version.ChargesRequested, false)}
		return nil
	}))
	return
}
func (s *Store) resolvePrice(ctx context.Context, q *callingsql.Queries, actor, session, conversation, kind, quoteID string, now time.Time) (string, error) {
	v, e := q.LockPrice(ctx, kind)
	if e != nil {
		return "", e
	}
	if quoteID == "" {
		return v.ID, nil
	}
	quote, e := q.PriceQuote(ctx, callingsql.PriceQuoteParams{ID: quoteID, ActorID: actor})
	if e != nil {
		return "", e
	}
	clock, e := q.Clock(ctx)
	if e != nil {
		return "", e
	}
	now = clock.Time
	if quote.SessionID != session || quote.ConversationID != conversation || quote.CallType != kind || quote.VersionID != v.ID || !now.Before(quote.ExpiresAt.Time) {
		return "", calling.Fail(apperror.Conflict)
	}
	used, e := q.QuoteUsed(ctx, pgtype.Text{String: quoteID, Valid: true})
	if e != nil {
		return "", e
	}
	if used {
		return "", calling.Fail(apperror.Conflict)
	}
	return v.ID, nil
}

// syncBilling runs with the existing authorized pair and call transaction. It
// records nonmonetary disposition; provider connection samples never authorize money.
func syncBilling(ctx context.Context, q *callingsql.Queries, v callingsql.AppPrivateCall, callerOnly bool) error {
	snap, e := q.BillingSnapshot(ctx, v.ID)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	p, e := q.Price(ctx, snap.VersionID)
	if e != nil {
		return e
	}
	gap, e := q.BillingGap(ctx, v.ID)
	if e != nil {
		return e
	}
	state := calling.BillingState(p.ChargesRequested, calling.Terminal(v.State))
	gate := "policy_disabled"
	if p.ChargesRequested {
		gate = "financial_acceptance_required"
	}
	evidence := calling.EvidenceState(v.MediaConnectedAt.Valid, gap || v.State == "reconnecting" || v.Epoch > 1)
	n, e := q.SaveBillingReceipt(ctx, callingsql.SaveBillingReceiptParams{CallID: v.ID, CallRevision: v.Revision, State: state, GateReason: gate, EvidenceState: evidence, ObservedMs: v.DurationMs})
	if e != nil || n == 0 {
		return e
	}
	receipt, e := q.BillingReceipt(ctx, v.ID)
	if e != nil {
		return e
	}
	event := access.ID()
	if e = q.BillingEvent(ctx, callingsql.BillingEventParams{ID: event, CallID: v.ID, Revision: receipt.Revision, State: state, GateReason: gate, EvidenceState: evidence, CallRevision: v.Revision}); e != nil {
		return e
	}
	recipients := []string{v.CallerID, v.CalleeID}
	if callerOnly {
		recipients = recipients[:1]
	}
	slices.Sort(recipients)
	for _, a := range recipients {
		if e = q.BillingNotify(ctx, callingsql.BillingNotifyParams{ID: access.ID(), AccountID: a, Reference: event, CallID: v.ID, ReceiptRevision: receipt.Revision, State: state}); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) Receipt(ctx context.Context, c access.Credentials, id string) (out calling.Receipt, err error) {
	err = s.within(ctx, c, id, true, func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, _ identity.Principal, v *callingsql.AppPrivateCall, now time.Time) error {
		if e := s.expire(ctx, tx, q, v, now); e != nil {
			return e
		}
		out = calling.Receipt{CallID: id, State: calling.BillingState(false, calling.Terminal(v.State)), Gate: "legacy_no_snapshot", Evidence: calling.EvidenceState(v.MediaConnectedAt.Valid, v.Epoch > 1 || v.State == "reconnecting"), FinancialEffect: "none", CallRevision: v.Revision, ObservedMS: dto(*v, now).DurationMS}
		snap, e := q.BillingSnapshot(ctx, id)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		if e != nil {
			return e
		}
		p, e := q.Price(ctx, snap.VersionID)
		if e != nil {
			return e
		}
		r, e := q.BillingReceipt(ctx, id)
		if e != nil {
			return e
		}
		public := publicPrice(p)
		out.Policy = &public
		out.Revision = r.Revision
		out.CallRevision = r.CallRevision
		out.State = r.State
		out.Gate = r.GateReason
		out.Evidence = r.EvidenceState
		return nil
	})
	return
}
func intent(v callingsql.AppCallPaymentIntent) calling.Intent {
	return calling.Intent{ID: v.ID, CallID: v.CallID, Action: v.Action, State: v.State, FinancialEffect: "none"}
}
func (s *Store) PaymentIntent(ctx context.Context, c access.Credentials, id, action, key string) (out calling.Intent, err error) {
	if !keyValid(key) || !slices.Contains([]string{"reserve", "charge", "settle", "refund"}, action) {
		return out, calling.Fail(apperror.ValidationFailed)
	}
	var request wallet.PrivateCallPayment
	var fp string
	replay := false
	capture := func(ctx context.Context, _ pgx.Tx, q *callingsql.Queries, p identity.Principal, v *callingsql.AppPrivateCall, _ time.Time) error {
		snap, e := q.BillingSnapshot(ctx, id)
		if e != nil {
			return e
		}
		request = wallet.PrivateCallPayment{CallID: id, PolicyID: snap.VersionID, Action: action, Key: key}
		fp, e = fingerprint([]string{id, snap.VersionID, action})
		if e != nil {
			return e
		}
		old, e := q.PaymentIntent(ctx, callingsql.PaymentIntentParams{ActorID: p.Account.ID, Key: key})
		if e == nil {
			if old.Fingerprint != fp {
				return calling.Fail(apperror.Conflict)
			}
			out = intent(old)
			replay = true
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		return nil
	}
	if err = s.within(ctx, c, id, true, capture); err != nil || replay {
		return
	}
	// Wallet boundary is outside the Calling transaction; no second writer exists.
	e := s.payments.PrivateCallPayment(ctx, c, request)
	if e == nil {
		return out, calling.Fail(apperror.ServiceUnavailable)
	}
	if apperror.Public(e).Code() != wallet.ConfigurationRequired {
		return out, e
	}
	err = s.within(ctx, c, id, true, func(ctx context.Context, tx pgx.Tx, q *callingsql.Queries, p identity.Principal, v *callingsql.AppPrivateCall, now time.Time) error {
		if e := capture(ctx, tx, q, p, v, now); e != nil {
			return e
		}
		if replay {
			return nil
		}
		price, e := q.Price(ctx, request.PolicyID)
		if e != nil {
			return e
		}
		state := calling.BillingState(price.ChargesRequested, false)
		saved, e := q.SavePaymentIntent(ctx, callingsql.SavePaymentIntentParams{ID: access.ID(), ActorID: p.Account.ID, CallID: id, Action: action, Key: key, Fingerprint: fp, State: state})
		if e == nil {
			out = intent(saved)
		}
		return e
	})
	return
}

var _ calling.PricingAPI = (*Store)(nil)

func priceReadAudit(ctx context.Context, u access.Unit, kind string) error {
	correlation := requestmeta.ID(ctx)
	if correlation == "" {
		correlation = access.ID()
	}
	return u.Audit(ctx, access.Audit{Actor: u.Actor(), Target: kind, Action: calling.PricingRead, Reason: "Inspect private call pricing", Correlation: correlation, Fields: []string{"pricing_metadata"}})
}
