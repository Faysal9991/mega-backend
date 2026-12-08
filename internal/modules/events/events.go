// Package events owns nonfinancial scheduling, invitations and performer intent.
package events

import (
	"context"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/feed"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const Manage = "events.manage"
const BookingManage = "events.bookings.manage"
const CategoriesManage = "events.categories.manage"
const MaxSlots = 32
const MaxAudience = 1000

func Fail(c apperror.Code) error { return access.Failure(c) }
func Kind(v string) bool         { return v == "audio" || v == "video" }
func Category(v string) bool {
	if len(v) < 1 || len(v) > 32 {
		return false
	}
	for _, r := range v {
		if r != '_' && (r < 'a' || r > 'z') {
			return false
		}
	}
	return true
}
func Title(v string) bool {
	return utf8.ValidString(v) && strings.TrimSpace(v) != "" && feed.Text(v, 128) && !strings.ContainsAny(v, "\r\n\t")
}
func Window(start, end, now time.Time) bool {
	return !start.IsZero() && !end.IsZero() && start.After(now) && !start.After(now.Add(180*24*time.Hour)) && end.After(start) && end.Sub(start) <= 24*time.Hour
}
func Next(state, action string) (string, error) {
	switch action {
	case "edit":
		if slices.Contains([]string{"draft", "published", "rescheduled"}, state) {
			return state, nil
		}
	case "publish":
		if state == "draft" {
			return "published", nil
		}
	case "reschedule":
		if state == "published" || state == "rescheduled" {
			return "rescheduled", nil
		}
	case "cancel":
		if slices.Contains([]string{"draft", "published", "rescheduled", "live", "canceled"}, state) {
			return "canceled", nil
		}
	case "start":
		if state == "published" || state == "rescheduled" {
			return "live", nil
		}
	case "complete":
		if state == "live" {
			return "completed", nil
		}
	}
	return "", Fail(apperror.Conflict)
}
func Overlap(a, b, c, d time.Time) bool { return a.Before(d) && c.Before(b) }

type Details struct {
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	Poster      string    `json:"poster_asset_id"`
	Start       time.Time `json:"starts_at"`
	End         time.Time `json:"ends_at"`
	RoomType    string    `json:"room_type"`
	Visibility  string    `json:"visibility"`
	Capacity    int32     `json:"capacity"`
}

func (d Details) Valid(now time.Time) bool {
	return Title(d.Title) && feed.Text(d.Description, 4096) && Category(d.Category) && (d.Poster == "" || access.ValidID(d.Poster)) && Kind(d.RoomType) && (d.Visibility == "public" || d.Visibility == "invite_only") && d.Capacity >= 2 && d.Capacity <= 500 && Window(d.Start, d.End, now)
}

type Command struct {
	Action       string    `json:"action"`
	Revision     int64     `json:"expected_revision,omitempty"`
	Details      *Details  `json:"details,omitempty"`
	Target       string    `json:"target_id,omitempty"`
	Slot         string    `json:"slot_id,omitempty"`
	Booking      string    `json:"booking_id,omitempty"`
	Room         string    `json:"room_id,omitempty"`
	RSVP         string    `json:"rsvp,omitempty"`
	SlotStart    time.Time `json:"slot_starts_at,omitempty"`
	Duration     int32     `json:"duration_minutes,omitempty"`
	SlotCapacity int32     `json:"slot_capacity,omitempty"`
	SlotTitle    string    `json:"slot_title,omitempty"`
	Reason       string    `json:"reason,omitempty"`
}

func (c Command) Valid(id string) bool {
	expected := Command{Action: c.Action, Reason: c.Reason}
	switch c.Action {
	case "create":
		expected.Details = c.Details
	case "edit", "reschedule":
		expected.Details = c.Details
		expected.Revision = c.Revision
	case "publish", "cancel", "complete":
		expected.Revision = c.Revision
	case "start":
		expected.Revision = c.Revision
		expected.Room = c.Room
	case "slot":
		expected.SlotTitle = c.SlotTitle
		expected.SlotStart = c.SlotStart
		expected.Duration = c.Duration
		expected.SlotCapacity = c.SlotCapacity
	case "cancel_slot", "request":
		expected.Slot = c.Slot
	case "approve", "reject", "cancel_booking":
		expected.Booking = c.Booking
	case "invite", "uninvite":
		expected.Target = c.Target
	case "rsvp":
		expected.RSVP = c.RSVP
	default:
		return false
	}
	if !reflect.DeepEqual(c, expected) {
		return false
	}
	if id != "" && !access.ValidID(id) || c.Target != "" && !access.ValidID(c.Target) || c.Slot != "" && !access.ValidID(c.Slot) || c.Booking != "" && !access.ValidID(c.Booking) || c.Room != "" && !access.ValidID(c.Room) || c.Reason != "" && !access.ValidReason(c.Reason) {
		return false
	}
	switch c.Action {
	case "create":
		return id == "" && c.Details != nil
	case "edit", "reschedule":
		return id != "" && c.Details != nil && c.Revision > 0
	case "publish", "cancel", "start", "complete":
		return id != "" && c.Revision > 0 && (c.Action != "start" || c.Room != "")
	case "slot":
		return id != "" && Title(c.SlotTitle) && !c.SlotStart.IsZero() && c.Duration >= 1 && c.Duration <= 120 && c.SlotCapacity >= 1 && c.SlotCapacity <= 20
	case "cancel_slot", "request":
		return id != "" && c.Slot != ""
	case "approve", "reject", "cancel_booking":
		return id != "" && c.Booking != ""
	case "invite", "uninvite":
		return id != "" && c.Target != ""
	case "rsvp":
		return id != "" && slices.Contains([]string{"none", "interested", "going"}, c.RSVP)
	}
	return false
}

type Result struct {
	Event    string  `json:"event_id"`
	Revision int64   `json:"revision"`
	State    string  `json:"state"`
	Slot     *string `json:"slot_id"`
	Booking  *string `json:"booking_id"`
}
type Page struct {
	Items []json.RawMessage `json:"items"`
	Next  *string           `json:"next_cursor"`
	More  bool              `json:"has_more"`
}
type CategoryChange struct {
	Code     string `json:"code"`
	Label    string `json:"label"`
	Enabled  bool   `json:"enabled"`
	Revision int64  `json:"expected_revision"`
	Reason   string `json:"reason"`
}
type API interface {
	Command(context.Context, access.Credentials, string, string, Command, bool) (Result, error)
	Get(context.Context, access.Credentials, string) (json.RawMessage, error)
	List(context.Context, access.Credentials, string, string, int) (Page, error)
	People(context.Context, access.Credentials, string, string, string, int) (Page, error)
	Poster(context.Context, access.Credentials, string) (string, error)
	Categories(context.Context, access.Credentials) (json.RawMessage, error)
	Category(context.Context, access.Credentials, string, CategoryChange) error
}
