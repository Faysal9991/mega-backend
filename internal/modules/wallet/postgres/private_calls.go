package postgres

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/wallet"
	"github.com/Faysal9991/mega-backend/internal/modules/wallet/postgres/walletsql"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/jackc/pgx/v5"
	"time"
)

// PrivateCallPayment is deliberately read-only. The financial acceptance gate
// precedes balance lookup, account initialization, reservation and every ledger
// writer. Repeated denials have no effects; Calling owns durable intent receipts.
func (r *Repository) PrivateCallPayment(ctx context.Context, c access.Credentials, p wallet.PrivateCallPayment) error {
	if !p.Valid() {
		return wallet.Error(apperror.ValidationFailed)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return safe(r.guard.Financial(ctx, c, "", false, "", func(ctx context.Context, tx pgx.Tx, u access.Unit) error {
		v, e := walletsql.New(tx).PrivateCallPaymentGate(ctx, walletsql.PrivateCallPaymentGateParams{CallID: p.CallID, Actor: u.Actor()})
		if e != nil {
			return e
		}
		if v.VersionID != p.PolicyID {
			return wallet.Error(apperror.Conflict)
		}
		// Neither a runtime flag nor pricing metadata may bypass owner acceptance.
		return wallet.Error(wallet.ConfigurationRequired)
	}))
}

var _ wallet.PrivateCallPayments = (*Repository)(nil)
