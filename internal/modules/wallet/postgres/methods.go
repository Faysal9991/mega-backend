package postgres

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery"
	"github.com/Faysal9991/mega-backend/internal/modules/wallet"
	"github.com/Faysal9991/mega-backend/internal/modules/wallet/postgres/walletsql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"time"
)

func (r *Repository) WithReceiverKey(key []byte) *Repository {
	r.receiverKey = append([]byte(nil), key...)
	return r
}
func (r *Repository) commandFingerprint(in wallet.Command) (string, error) {
	canonical := wallet.CanonicalCommand(in)
	if in.Kind != "withdrawal" || in.MethodID == "" {
		return wallet.Fingerprint(canonical)
	}
	if len(r.receiverKey) != 32 {
		return "", wallet.Error(wallet.ConfigurationRequired)
	}
	raw, e := json.Marshal(canonical)
	if e != nil {
		return "", e
	}
	h := hmac.New(sha256.New, r.receiverKey)
	h.Write([]byte("withdrawal-command-v1:"))
	h.Write(raw)
	return hex.EncodeToString(h.Sum(nil)), nil
}
func saveMethod(ctx context.Context, q *walletsql.Queries, actor string, in wallet.Command) (wallet.WithdrawalMethod, error) {
	m := *in.Method
	m.ID = in.ID
	m.Version = access.ID()
	m.LogoRender = nil
	logoOwner := actor
	m.FeeStatus = "metadata_only"
	if in.ID == "" {
		if in.MethodPrevious != "" {
			return m, wallet.Error(apperror.Conflict)
		}
		m.ID = access.ID()
		if e := q.CreateMethod(ctx, walletsql.CreateMethodParams{ID: m.ID, Slug: m.Slug}); e != nil {
			return m, fmt.Errorf("create method: %w", e)
		}
	} else {
		current, e := q.Method(ctx, in.ID)
		if e != nil {
			return m, e
		}
		if current.CurrentVersionID.String != in.MethodPrevious || current.Slug != m.Slug {
			return m, wallet.Error(apperror.Conflict)
		}
		var approved wallet.WithdrawalMethod
		if e = json.Unmarshal(current.Config, &approved); e != nil {
			return m, e
		}
		if m.Logo != "" && approved.Logo == m.Logo {
			logoOwner = ""
		}
	}
	if m.Logo != "" {
		a, e := q.MethodLogo(ctx, walletsql.MethodLogoParams{ID: m.Logo, OwnerID: logoOwner})
		if errors.Is(e, pgx.ErrNoRows) {
			return m, wallet.Error(apperror.ValidationFailed)
		}
		if e != nil {
			return m, e
		}
		m.LogoRender = &wallet.MethodLogo{ID: a.ID, URL: a.PublicUrl, Format: a.Format, Width: a.Width, Height: a.Height, Frames: a.FrameCount, Duration: a.DurationMs, Profile: a.ProcessingProfile}
	}
	b, e := json.Marshal(m)
	if e != nil {
		return m, e
	}
	if e = q.InsertMethodVersion(ctx, walletsql.InsertMethodVersionParams{ID: m.Version, MethodID: m.ID, PreviousID: in.MethodPrevious, Config: string(b), Logo: m.Logo, Enabled: m.Enabled, DisplayOrder: m.Order, ActorID: actor, Reason: in.Reason}); e != nil {
		return m, fmt.Errorf("insert method version: %w", e)
	}
	return m, q.SwitchMethodVersion(ctx, walletsql.SwitchMethodVersionParams{ID: m.ID, CurrentVersionID: text(m.Version)})
}
func resolveMethod(ctx context.Context, q *walletsql.Queries, in wallet.Command) (*wallet.WithdrawalMethod, error) {
	if !access.ValidID(in.MethodID) || !access.ValidID(in.MethodVersion) || in.Receiver == nil {
		return nil, wallet.Error(apperror.ValidationFailed)
	}
	v, e := q.Method(ctx, in.MethodID)
	if e != nil {
		return nil, e
	}
	var m wallet.WithdrawalMethod
	if json.Unmarshal(v.Config, &m) != nil {
		return nil, wallet.Error(apperror.ServiceUnavailable)
	}
	if !m.Enabled || m.Version != in.MethodVersion {
		return nil, wallet.Error(apperror.Conflict)
	}
	if m.ID != in.MethodID || m.Validate() != nil {
		return nil, wallet.Error(apperror.ServiceUnavailable)
	}
	if in.Amount < m.Minimum || in.Amount > m.Maximum {
		return nil, wallet.Error(apperror.ValidationFailed)
	}
	return &m, m.ValidateReceiver(in.Receiver)
}
func (r *Repository) saveReceiver(ctx context.Context, q *walletsql.Queries, id string, m *wallet.WithdrawalMethod, values map[string]string) error {
	if len(r.receiverKey) != 32 {
		return wallet.Error(wallet.ConfigurationRequired)
	}
	raw, e := json.Marshal(values)
	if e != nil {
		return e
	}
	cipher, e := delivery.Seal(r.receiverKey, string(raw), "withdrawal-receiver-v1:"+id)
	if e != nil {
		return e
	}
	snapshot, e := json.Marshal(m)
	if e != nil {
		return e
	}
	masked, e := json.Marshal(wallet.MaskReceiver(values))
	if e != nil {
		return e
	}
	return q.SaveReceiver(ctx, walletsql.SaveReceiverParams{WithdrawalID: id, MethodVersionID: m.Version, MethodSnapshot: string(snapshot), ReceiverCipher: cipher, MaskedDetails: string(masked)})
}
func (r *Repository) reviewerDetail(ctx context.Context, q *walletsql.Queries, u access.Unit, id, correlation string) (wallet.Withdrawal, error) {
	v, e := q.Withdrawal(ctx, id)
	if e != nil {
		return wallet.Withdrawal{}, e
	}
	out, e := withdrawal(v)
	if e != nil {
		return out, e
	}
	if out.Method == nil {
		return out, nil
	}
	if len(r.receiverKey) != 32 {
		return out, wallet.Error(wallet.ConfigurationRequired)
	}
	secret, e := q.Receiver(ctx, id)
	if e != nil {
		return out, e
	}
	raw, e := delivery.Open(r.receiverKey, secret.ReceiverCipher, "withdrawal-receiver-v1:"+id)
	if e != nil {
		return out, wallet.Error(apperror.ServiceUnavailable)
	}
	if e = json.Unmarshal([]byte(raw), &out.Receiver); e != nil {
		return out, e
	}
	if out.Method.ValidateReceiver(out.Receiver) != nil {
		return out, wallet.Error(apperror.ServiceUnavailable)
	}
	if e = u.Audit(ctx, access.Audit{Actor: u.Actor(), Target: id, Action: "financial.withdrawal.receiver_read", Fields: []string{"receiver_details"}, Reason: "Read receiver details for withdrawal review", Correlation: correlation}); e != nil {
		return out, e
	}
	return out, nil
}

type methodRecord struct {
	wallet.WithdrawalMethod
	Actor     string    `json:"administrator_id"`
	Reason    string    `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}
