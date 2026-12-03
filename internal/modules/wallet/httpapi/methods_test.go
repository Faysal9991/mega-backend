package httpapi

import (
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"testing"
)

func TestMethodStrictHTTP(t *testing.T) {
	f := &fixtureRepository{}
	router := setup(t, f)
	base := `{"display_name":"Custom provider","slug":"custom","min_diamonds":1,"max_diamonds":100,"display_order":1,"enabled":true,"previous_method_version_id":"","reason":"Synthetic method test","receiver_fields":[{"key":"account","label":"Account","type":"digits","required":true,"min_length":11,"max_length":11}]}`
	w := request(router, http.MethodPost, "/admin/withdrawal-methods", base, "method-fixture", true)
	if w.Code != 201 || f.command.Kind != "withdrawal_method" || f.command.Method == nil {
		t.Fatal("method DTO was not routed", w.Code)
	}
	var parsed map[string]any
	if json.Unmarshal([]byte(base), &parsed) != nil {
		t.Fatal("fixture")
	}
	for _, key := range []string{"enabled", "min_diamonds", "max_diamonds", "display_order", "previous_method_version_id"} {
		copy := map[string]any{}
		for k, v := range parsed {
			copy[k] = v
		}
		delete(copy, key)
		raw, _ := json.Marshal(copy)
		w = request(router, "POST", "/admin/withdrawal-methods", string(raw), "method-missing", true)
		if w.Code != 422 {
			t.Fatal("missing required configuration accepted", key, w.Code)
		}
	}
	w = request(router, "POST", "/admin/withdrawal-methods", base[:len(base)-1]+`,"script":"run()"}`, "method-script", true)
	if w.Code != 400 {
		t.Fatal("unknown admin field accepted")
	}
	w = request(router, "POST", "/wallet/withdrawals", `{"diamonds":5,"method_id":"`+testResource+`","method_version_id":"`+testResource+`","receiver_details":{"account":"01012345678"}}`, "method-withdraw", true)
	if w.Code != 202 || f.command.MethodID != testResource || f.command.Receiver["account"] != "01012345678" {
		t.Fatal("method-bound withdrawal DTO", w.Code)
	}
	for _, path := range []string{"/wallet/withdrawal-methods", "/admin/withdrawal-methods", "/admin/withdrawals/" + testResource} {
		w = request(router, "GET", path, "", "", true)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("method/read projection route", path, w.Code)
		}
	}
}

func TestMethodSharedContract(t *testing.T) {
	raw, e := os.ReadFile("../../../../contracts/openapi/fixtures/withdrawal_methods.json")
	if e != nil {
		t.Fatal(e)
	}
	var fixtures []struct {
		Schema string
		Body   json.RawMessage
	}
	if json.Unmarshal(raw, &fixtures) != nil {
		t.Fatal("fixture")
	}
	var requestBody json.RawMessage
	var expected map[string]any
	for _, f := range fixtures {
		if f.Schema == "WithdrawalMethodRequest" {
			requestBody = f.Body
		}
		if f.Schema == "MethodSavedEnvelope" {
			if e = json.Unmarshal(f.Body, &expected); e != nil {
				t.Fatal(e)
			}
		}
	}
	w := request(setup(t, &fixtureRepository{}), "POST", "/admin/withdrawal-methods", string(requestBody), "contract-method", true)
	var actual map[string]any
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &actual) != nil || !reflect.DeepEqual(actual, expected) {
		t.Fatal("actual method response differs from shared contract")
	}
}
