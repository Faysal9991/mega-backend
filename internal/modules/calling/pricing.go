package calling

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"time"
)

const PricingRead = "calls.pricing.read"
const PricingWrite = "calls.pricing.write"

type PriceChange struct {
	Previous  string `json:"previous_policy_id"`
	Rate      int64  `json:"rate_units_per_minute"`
	Requested bool   `json:"charges_requested"`
	Reason    string `json:"reason"`
}

func (p PriceChange) Valid() bool {
	return access.ValidID(p.Previous) && p.Rate >= 0 && access.ValidReason(p.Reason)
}

type Price struct {
	ID        string    `json:"policy_id"`
	Type      string    `json:"call_type"`
	Revision  int64     `json:"revision"`
	Previous  *string   `json:"previous_policy_id"`
	Rate      *int64    `json:"rate_units_per_minute"`
	Requested bool      `json:"charges_requested"`
	Enabled   bool      `json:"charges_enabled"`
	Unit      string    `json:"unit"`
	Approval  string    `json:"financial_approval"`
	Actor     *string   `json:"actor_id"`
	Reason    string    `json:"reason"`
	Created   time.Time `json:"created_at"`
}
type PricePage struct {
	Items []Price `json:"items"`
	Next  *string `json:"-"`
	More  bool    `json:"-"`
}
type PublicPrice struct {
	ID        string `json:"policy_id"`
	Type      string `json:"call_type"`
	Revision  int64  `json:"revision"`
	Rate      *int64 `json:"rate_units_per_minute"`
	Requested bool   `json:"charges_requested"`
	Enabled   bool   `json:"charges_enabled"`
	Unit      string `json:"unit"`
	Approval  string `json:"financial_approval"`
}
type Quote struct {
	ID           string      `json:"quote_id"`
	Conversation string      `json:"conversation_id"`
	Price        PublicPrice `json:"policy"`
	Created      time.Time   `json:"created_at"`
	Expires      time.Time   `json:"expires_at"`
	Valid        bool        `json:"valid"`
	State        string      `json:"billing_state"`
	Payer        *string     `json:"payer_id"`
	Amount       *int64      `json:"total_amount"`
}
type Receipt struct {
	CallID          string       `json:"call_id"`
	Policy          *PublicPrice `json:"policy"`
	Revision        int64        `json:"receipt_revision"`
	CallRevision    int64        `json:"call_revision"`
	State           string       `json:"billing_state"`
	Gate            string       `json:"gate_reason"`
	Evidence        string       `json:"evidence_state"`
	ObservedMS      int64        `json:"observed_connection_ms"`
	BillableMS      *int64       `json:"billable_duration_ms"`
	Payer           *string      `json:"payer_id"`
	Amount          *int64       `json:"charged_amount"`
	Reserved        *int64       `json:"reserved_amount"`
	Refunded        *int64       `json:"refunded_amount"`
	WalletOperation *string      `json:"wallet_operation_id"`
	FinancialEffect string       `json:"financial_effect"`
}
type Intent struct {
	ID              string  `json:"intent_id"`
	CallID          string  `json:"call_id"`
	Action          string  `json:"action"`
	State           string  `json:"status"`
	FinancialEffect string  `json:"financial_effect"`
	WalletOperation *string `json:"wallet_operation_id"`
}

func BillingState(requested, terminal bool) string {
	if terminal {
		return "closed_no_charge"
	}
	if requested {
		return "blocked_policy"
	}
	return "disabled"
}
func EvidenceState(connected, discontinuous bool) string {
	if !connected {
		return "not_available"
	}
	if discontinuous {
		return "discontinuous"
	}
	return "unproven"
}

type PricingAPI interface {
	Price(context.Context, access.Credentials, string) (Price, error)
	Prices(context.Context, access.Credentials, string, string, int) (PricePage, error)
	ChangePrice(context.Context, access.Credentials, string, string, PriceChange) (Price, error)
	Quote(context.Context, access.Credentials, string, string, string) (Quote, error)
	StartQuoted(context.Context, access.Credentials, string, string, string, string) (Call, error)
	Receipt(context.Context, access.Credentials, string) (Receipt, error)
	PaymentIntent(context.Context, access.Credentials, string, string, string) (Intent, error)
}
