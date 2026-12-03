package httpapi

import (
	"net/http"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/packages"
)

// Decode exactly the endpoint's contract. A union DTO loses the distinction
// between an absent property and an unsupported property with an empty value.
func (h *Handler) decodeCommand(r *http.Request, kind string) (packages.Command, error) {
	var in packages.Command
	switch kind {
	case "save":
		var body struct {
			Definition *definitionRequest `json:"definition"`
			Reason     string             `json:"reason"`
		}
		if e := h.d.Decode(r, &body); e != nil {
			return in, e
		}
		if body.Definition == nil || body.Definition.Active == nil || body.Definition.Priority == nil {
			return in, invalid()
		}
		d := body.Definition
		in.Definition = &packages.Definition{Code: d.Code, Previous: d.Previous, Name: d.Name, Description: d.Description, Price: d.Price, Duration: d.Duration, Powers: d.Powers, Badge: d.Badge, Entrance: d.Entrance, Priority: *d.Priority, Active: *d.Active}
		in.Reason = body.Reason
	case "visuals":
		var body struct {
			Visuals *packages.VisualConfig `json:"visuals"`
			Reason  string                 `json:"reason"`
		}
		if e := h.d.Decode(r, &body); e != nil {
			return in, e
		}
		in.Visuals = body.Visuals
		in.Reason = body.Reason
	case "grant":
		var body struct {
			AccountID string `json:"account_id"`
			Reason    string `json:"reason"`
			Grant     *struct {
				StartsAt     *time.Time `json:"starts_at"`
				DurationDays *int32     `json:"duration_days"`
			} `json:"grant"`
		}
		if e := h.d.Decode(r, &body); e != nil {
			return in, e
		}
		in.Target = body.AccountID
		in.Reason = body.Reason
		if body.Grant != nil {
			in.Grant = &packages.GrantOptions{DurationDays: body.Grant.DurationDays}
			if body.Grant.StartsAt != nil {
				if body.Grant.StartsAt.IsZero() {
					return in, invalid()
				}
				in.Grant.StartsAt = *body.Grant.StartsAt
			}
		}
	case "extend":
		var body struct {
			Reason string `json:"reason"`
			Grant  *struct {
				DurationDays *int32 `json:"duration_days"`
				Previous     string `json:"previous_operation_id"`
			} `json:"grant"`
		}
		if e := h.d.Decode(r, &body); e != nil {
			return in, e
		}
		in.Reason = body.Reason
		if body.Grant != nil {
			in.Grant = &packages.GrantOptions{DurationDays: body.Grant.DurationDays, Previous: body.Grant.Previous}
		}
	case "revoke":
		var body struct {
			Reason string `json:"reason"`
			Grant  *struct {
				Previous string `json:"previous_operation_id"`
			} `json:"grant"`
		}
		if e := h.d.Decode(r, &body); e != nil {
			return in, e
		}
		in.Reason = body.Reason
		if body.Grant != nil {
			in.Grant = &packages.GrantOptions{Previous: body.Grant.Previous}
		}
	default:
		return in, invalid()
	}
	return in, nil
}
