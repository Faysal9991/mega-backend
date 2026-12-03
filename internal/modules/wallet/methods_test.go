package wallet

import (
	"encoding/json"
	"strings"
	"testing"
)

func testMethod() WithdrawalMethod {
	return WithdrawalMethod{Name: "Custom provider", Slug: "custom_provider", Minimum: 5, Maximum: 100, Fields: []ReceiverField{{Key: "mobile", Label: "মোবাইল নম্বর", Type: "phone", Required: true, Min: 11, Max: 14}, {Key: "name", Label: "Account holder", Type: "text", Min: 1, Max: 64}}, Enabled: true}
}
func TestReceiverValidationAndMasking(t *testing.T) {
	m := testMethod()
	good := map[string]string{"mobile": "+8801712345678", "name": "বাংলা নাম"}
	if e := m.ValidateReceiver(good); e != nil {
		t.Fatal(e)
	}
	for name, v := range map[string]map[string]string{"missing": {}, "unknown": {"mobile": good["mobile"], "script": "arbitrary"}, "phone": {"mobile": "017x1234567"}, "HTML": {"mobile": good["mobile"], "name": "<script>"}, "control": {"mobile": good["mobile"], "name": "name\n"}, "too_long": {"mobile": strings.Repeat("1", 17)}, "null": nil} {
		t.Run(name, func(t *testing.T) {
			if m.ValidateReceiver(v) == nil {
				t.Fatal("receiver validation accepted invalid input")
			}
		})
	}
	masked, _ := json.Marshal(MaskReceiver(good))
	if strings.Contains(string(masked), good["mobile"]) || strings.Contains(string(masked), good["name"]) {
		t.Fatal("sensitive receiver exposed")
	}
}
func TestMethodValidation(t *testing.T) {
	for _, mutate := range []func(*WithdrawalMethod){func(m *WithdrawalMethod) { m.Minimum = 0 }, func(m *WithdrawalMethod) { m.Maximum = 1 }, func(m *WithdrawalMethod) { m.Fields = append(m.Fields, m.Fields[0]) }, func(m *WithdrawalMethod) { m.Fields[0].Type = "regex" }, func(m *WithdrawalMethod) { m.Slug = "bad/path" }, func(m *WithdrawalMethod) { m.FeeMetadata = &Fee{BPS: 10001, Rounding: "ceil"} }} {
		m := testMethod()
		mutate(&m)
		if m.Validate() == nil {
			t.Fatal("unsafe method accepted")
		}
	}
	m := testMethod()
	m.FeeMetadata = &Fee{Fixed: 5, BPS: 500, Rounding: "ceil"}
	if m.Validate() != nil {
		t.Fatal("metadata fee rejected")
	}
}

// The d9b409c command JSON shape is a durable retry contract, not an implementation copy.
func TestLegacyWithdrawalCanonicalShapeUnchanged(t *testing.T) {
	c := CanonicalCommand(Command{Kind: "withdrawal", Amount: 5, Key: "old-key", Correlation: "legacy-test"})
	got, e := json.Marshal(c)
	if e != nil {
		t.Fatal(e)
	}
	const previous = `{"Kind":"withdrawal","Target":"","ID":"","Key":"","Reason":"","Correlation":"","Reference":"","Action":"","GiftID":"","Direction":"","Amount":5,"Quantity":0,"Policy":null,"Association":null}`
	if string(got) != previous {
		t.Fatal("legacy canonical retry shape changed")
	}
}
