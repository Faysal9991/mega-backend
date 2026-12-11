// Package effects defines nonfinancial room celebration metadata.
package effects

import (
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const Manage = "effects.manage"
const Trigger = "effects.trigger"
const MaxActive = 2
const MaxPending = 8
const MaxDurationMS = 30000

func Slug(s string) bool {
	if len(s) < 1 || len(s) > 32 {
		return false
	}
	for _, r := range s {
		if r != '_' && (r < 'a' || r > 'z') {
			return false
		}
	}
	return true
}

type Change struct {
	Previous   string    `json:"previous_version_id"`
	Name       string    `json:"name"`
	Type       string    `json:"effect_type"`
	Asset      string    `json:"asset_id"`
	Format     string    `json:"format"`
	DurationMS int32     `json:"duration_ms"`
	Priority   int32     `json:"priority"`
	Enabled    bool      `json:"enabled"`
	Triggers   []string  `json:"triggers"`
	Gift       string    `json:"gift_id"`
	ValidUntil time.Time `json:"valid_until"`
	Reason     string    `json:"reason"`
}

func (c Change) Valid() bool {
	if c.Previous != "" && !access.ValidID(c.Previous) || !Slug(c.Type) || !access.ValidID(c.Asset) || !slices.Contains([]string{"png", "gif", "svga"}, c.Format) || c.DurationMS < 100 || c.DurationMS > MaxDurationMS || c.Priority < 0 || c.Priority > 100 || !access.ValidReason(c.Reason) || !utf8.ValidString(c.Name) || len(c.Name) > 128 || strings.TrimSpace(c.Name) == "" || strings.ContainsAny(c.Name, "\r\n\x00\t") || len(c.Triggers) < 1 || len(c.Triggers) > 4 || c.Gift != "" && !access.ValidID(c.Gift) || c.ValidUntil.IsZero() {
		return false
	}
	seen := map[string]bool{}
	for _, v := range c.Triggers {
		if seen[v] || !slices.Contains([]string{"admin_test", "host_entrance", "gift", "scheduled_event"}, v) {
			return false
		}
		seen[v] = true
	}
	return seen["gift"] == (c.Gift != "")
}

type Request struct {
	Room      string `json:"room_id"`
	Session   string `json:"session_id"`
	Category  string `json:"category"`
	Scheduled string `json:"scheduled_event_id"`
	Reason    string `json:"reason"`
}

func (r Request) Valid() bool {
	return access.ValidID(r.Room) && access.ValidID(r.Session) && access.ValidReason(r.Reason) && slices.Contains([]string{"admin_test", "host_entrance", "scheduled_event"}, r.Category) && (r.Category == "scheduled_event" && access.ValidID(r.Scheduled) || r.Category != "scheduled_event" && r.Scheduled == "")
}

type Asset struct {
	ID      string `json:"asset_id"`
	Format  string `json:"format"`
	URL     string `json:"url"`
	Profile string `json:"processing_profile"`
}
type Event struct {
	ID         string    `json:"event_id"`
	Type       string    `json:"type"`
	Room       string    `json:"room_id"`
	Session    string    `json:"session_id"`
	Actor      string    `json:"actor_id"`
	Effect     string    `json:"effect_id"`
	Version    string    `json:"effect_version_id"`
	Sequence   int64     `json:"sequence"`
	At         time.Time `json:"created_at"`
	Expires    time.Time `json:"expires_at"`
	DurationMS int32     `json:"duration_ms"`
	Priority   int32     `json:"priority"`
	Category   string    `json:"trigger_category"`
	Asset      Asset     `json:"asset"`
}

func Profile(format, profile string) bool {
	return (format == "png" || format == "gif") && profile == "package-raster-v1" || format == "svga" && profile == "svga-2x-bitmap-v1"
}
