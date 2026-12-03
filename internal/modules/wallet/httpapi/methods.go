package httpapi

import (
	"github.com/Faysal9991/mega-backend/internal/modules/wallet"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"github.com/go-chi/chi/v5"
	"net/http"
)

type methodFieldDTO struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	Required *bool  `json:"required"`
	Min      *int   `json:"min_length"`
	Max      *int   `json:"max_length"`
}
type methodDTO struct {
	Name        string           `json:"display_name"`
	Slug        string           `json:"slug"`
	Description string           `json:"description"`
	Logo        string           `json:"logo_asset_id"`
	Min         *int64           `json:"min_diamonds"`
	Max         *int64           `json:"max_diamonds"`
	Fee         *feeRequest      `json:"fee_metadata"`
	Fields      []methodFieldDTO `json:"receiver_fields"`
	Order       *int32           `json:"display_order"`
	Enabled     *bool            `json:"enabled"`
	Previous    *string          `json:"previous_method_version_id"`
	Reason      string           `json:"reason"`
}

func (h *Handler) method(w http.ResponseWriter, r *http.Request) {
	var dto methodDTO
	e := h.methodDecoder.Decode(r, &dto)
	in, keyErr := command(r, "withdrawal_method")
	if e == nil {
		e = keyErr
	}
	in.ID = chi.URLParam(r, "method_id")
	in.Reason = dto.Reason
	if e == nil {
		if r.URL.RawQuery != "" || dto.Min == nil || dto.Max == nil || dto.Order == nil || dto.Enabled == nil || dto.Previous == nil {
			e = wallet.Error(apperror.ValidationFailed)
		} else {
			m := wallet.WithdrawalMethod{Name: dto.Name, Slug: dto.Slug, Description: dto.Description, Logo: dto.Logo, Minimum: *dto.Min, Maximum: *dto.Max, Order: *dto.Order, Enabled: *dto.Enabled, Fields: []wallet.ReceiverField{}}
			in.MethodPrevious = *dto.Previous
			for _, f := range dto.Fields {
				if f.Required == nil || f.Min == nil || f.Max == nil {
					e = wallet.Error(apperror.ValidationFailed)
					break
				}
				m.Fields = append(m.Fields, wallet.ReceiverField{Key: f.Key, Label: f.Label, Type: f.Type, Required: *f.Required, Min: *f.Min, Max: *f.Max})
			}
			if dto.Fee != nil {
				if dto.Fee.Fixed == nil || dto.Fee.BPS == nil {
					e = wallet.Error(apperror.ValidationFailed)
				} else {
					m.FeeMetadata = &wallet.Fee{Fixed: *dto.Fee.Fixed, BPS: *dto.Fee.BPS, Rounding: dto.Fee.Rounding}
				}
			}
			in.Method = &m
		}
	}
	status := 201
	if in.ID != "" {
		status = 200
	}
	h.execute(w, r, status, "WITHDRAWAL_METHOD_SAVED", in, e)
}
