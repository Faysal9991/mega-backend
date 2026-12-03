package wallet

import (
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MethodsManage = "withdrawals.methods.manage"

type ReceiverField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	Min      int    `json:"min_length"`
	Max      int    `json:"max_length"`
}
type MethodLogo struct {
	ID       string `json:"asset_id"`
	URL      string `json:"url"`
	Format   string `json:"format"`
	Width    int32  `json:"width"`
	Height   int32  `json:"height"`
	Frames   int32  `json:"frame_count"`
	Duration int32  `json:"duration_ms"`
	Profile  string `json:"processing_profile"`
}
type WithdrawalMethod struct {
	FeeStatus   string          `json:"method_fee_status"`
	LogoRender  *MethodLogo     `json:"logo,omitempty"`
	ID          string          `json:"method_id"`
	Version     string          `json:"method_version_id"`
	Name        string          `json:"display_name"`
	Slug        string          `json:"slug"`
	Description string          `json:"description"`
	Logo        string          `json:"logo_asset_id"`
	Minimum     int64           `json:"min_diamonds"`
	Maximum     int64           `json:"max_diamonds"`
	FeeMetadata *Fee            `json:"fee_metadata"`
	Fields      []ReceiverField `json:"receiver_fields"`
	Order       int32           `json:"display_order"`
	Enabled     bool            `json:"enabled"`
}

func MethodKey(s string) bool {
	if len(s) < 1 || len(s) > 32 || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}
func methodText(s string, max int) bool {
	if !utf8.ValidString(s) || len(s) > max || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '<' || r == '>' {
			return false
		}
	}
	return true
}
func (m WithdrawalMethod) Validate() error {
	bad := func() error { return Error(apperror.ValidationFailed) }
	if !MethodKey(m.Slug) || m.Name == "" || !methodText(m.Name, 128) || !methodText(m.Description, 1024) || m.Logo != "" && !access.ValidID(m.Logo) || m.Minimum < 1 || m.Maximum < m.Minimum || m.Order < 0 || m.Order > 1000000 || len(m.Fields) < 1 || len(m.Fields) > 8 {
		return bad()
	}
	if m.FeeMetadata != nil {
		f := m.FeeMetadata
		if f.Fixed < 0 || f.BPS < 0 || f.BPS > 10000 || f.Rounding != "ceil" {
			return bad()
		}
	}
	keys := map[string]bool{}
	for _, f := range m.Fields {
		if !MethodKey(f.Key) || keys[f.Key] || f.Label == "" || !methodText(f.Label, 96) || f.Min < 1 || f.Max < f.Min || f.Max > 128 || f.Type != "text" && f.Type != "digits" && f.Type != "phone" || f.Type == "phone" && f.Max > 16 || f.Type == "digits" && f.Max > 64 {
			return bad()
		}
		keys[f.Key] = true
	}
	return nil
}
func (m WithdrawalMethod) ValidateReceiver(values map[string]string) error {
	if m.Validate() != nil || values == nil || len(values) > len(m.Fields) {
		return Error(apperror.ValidationFailed)
	}
	allowed := map[string]ReceiverField{}
	for _, f := range m.Fields {
		allowed[f.Key] = f
		if _, ok := values[f.Key]; f.Required && !ok {
			return Error(apperror.ValidationFailed)
		}
	}
	for k, v := range values {
		f, ok := allowed[k]
		n := utf8.RuneCountInString(v)
		if !ok || !methodText(v, 512) || n < f.Min || n > f.Max {
			return Error(apperror.ValidationFailed)
		}
		if f.Type == "digits" || f.Type == "phone" {
			s := v
			if f.Type == "phone" {
				s = strings.TrimPrefix(s, "+")
			}
			if s == "" {
				return Error(apperror.ValidationFailed)
			}
			for _, r := range s {
				if r < '0' || r > '9' {
					return Error(apperror.ValidationFailed)
				}
			}
		}
	}
	raw, e := json.Marshal(values)
	if e != nil || len(raw) > 4096 {
		return Error(apperror.ValidationFailed)
	}
	return nil
}
func MaskReceiver(values map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range values {
		r := []rune(v)
		out[k] = "****"
		if len(r) > 3 {
			out[k] += string(r[len(r)-2:])
		}
	}
	return out
}
