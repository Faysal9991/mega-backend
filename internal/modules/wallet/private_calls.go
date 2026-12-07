package wallet

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"slices"
)

// PrivateCallPayment is an internal server-resolved intent, never a transport DTO.
// No payer, amount, conversion, rounding or revenue distribution is authorized yet.
type PrivateCallPayment struct{ CallID, PolicyID, Action, Key string }

func (p PrivateCallPayment) Valid() bool {
	return access.ValidID(p.CallID) && access.ValidID(p.PolicyID) && ValidKey(p.Key) && slices.Contains([]string{"reserve", "charge", "settle", "refund"}, p.Action)
}

// PrivateCallPayments is owned by the Wallet Engine. Calling may persist intent
// metadata; only a later approved Wallet implementation may ever post money.
type PrivateCallPayments interface {
	PrivateCallPayment(context.Context, access.Credentials, PrivateCallPayment) error
}
type DisabledPrivateCalls struct{}

func (DisabledPrivateCalls) PrivateCallPayment(_ context.Context, _ access.Credentials, p PrivateCallPayment) error {
	if !p.Valid() {
		return Error(apperror.ValidationFailed)
	}
	return Error(ConfigurationRequired)
}
