package packages

import (
	"regexp"
	"strings"
	"time"

	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
)

type VisualConfig struct {
	Previous    string            `json:"previous_version_id"`
	Priority    int32             `json:"priority"`
	BubbleColor string            `json:"bubble_color"`
	Assets      map[string]string `json:"assets"`
}

func VisualPurpose(category string) string {
	switch category {
	case "logo":
		return "package_logo"
	case "profile_frame", "comment_frame", "chat_bubble_frame":
		return category
	case "badge":
		return "package_badge"
	case "entrance":
		return "entrance_effect"
	case "vehicle":
		return "vehicle_effect"
	}
	return ""
}

var colorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func (v VisualConfig) Validate() error {
	if v.Priority < 0 || v.Priority > 1000000 || v.Previous != "" && !access.ValidID(v.Previous) || v.BubbleColor != "" && !colorPattern.MatchString(v.BubbleColor) || len(v.Assets) > 7 {
		return access.Failure(apperror.ValidationFailed)
	}
	for category, id := range v.Assets {
		if VisualPurpose(category) == "" || !access.ValidID(id) {
			return access.Failure(apperror.ValidationFailed)
		}
	}
	return nil
}
func (v VisualConfig) Canonical() VisualConfig {
	v.BubbleColor = strings.ToUpper(v.BubbleColor)
	assets := map[string]string{}
	for k, id := range v.Assets {
		assets[k] = id
	}
	v.Assets = assets
	return v
}

type VisualVersion struct {
	ID        string `json:"version_id"`
	PackageID string `json:"package_id"`
	VisualConfig
	CreatedAt time.Time `json:"created_at"`
}
type GrantOptions struct {
	StartsAt     time.Time `json:"starts_at,omitzero"`
	DurationDays *int32    `json:"duration_days,omitempty"`
	Previous     string    `json:"previous_operation_id,omitempty"`
}

func (g GrantOptions) Validate() error {
	if g.DurationDays != nil && (*g.DurationDays < 1 || *g.DurationDays > 365) || g.Previous != "" && !access.ValidID(g.Previous) {
		return access.Failure(apperror.ValidationFailed)
	}
	return nil
}

type GrantOperation struct {
	ID            string    `json:"operation_id"`
	GrantID       string    `json:"grant_id"`
	EntitlementID string    `json:"entitlement_id"`
	AccountID     string    `json:"account_id"`
	PackageID     string    `json:"package_id"`
	VersionID     string    `json:"version_id"`
	ActorID       string    `json:"administrator_id"`
	Kind          string    `json:"kind"`
	Reason        string    `json:"reason"`
	Revision      int64     `json:"revision"`
	StartsAt      time.Time `json:"starts_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	CreatedAt     time.Time `json:"created_at"`
}
