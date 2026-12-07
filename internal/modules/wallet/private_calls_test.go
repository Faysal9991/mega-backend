package wallet

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"testing"
)

func TestPrivateCallsCannotPostMoney(t *testing.T) {
	for _, a := range []string{"reserve", "charge", "settle", "refund"} {
		p := PrivateCallPayment{CallID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", PolicyID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Action: a, Key: "retry"}
		for range 2 {
			e := (DisabledPrivateCalls{}).PrivateCallPayment(context.Background(), access.Credentials{}, p)
			if apperror.Public(e).Code() != ConfigurationRequired {
				t.Fatal(a, e)
			}
		}
	}
	if e := (DisabledPrivateCalls{}).PrivateCallPayment(context.Background(), access.Credentials{}, PrivateCallPayment{}); apperror.Public(e).Code() != apperror.ValidationFailed {
		t.Fatal(e)
	}
}
