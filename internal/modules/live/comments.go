package live

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
)

const CommentTopic = "biho.room.comment.v1"
const CommentMute = "room.comment.mute"
const CommentDelete = "room.comment.delete"

type CommentLimits struct{ Burst, PerMinute int }

func (l CommentLimits) Effective() CommentLimits {
	if l.Burst == 0 {
		l.Burst = 5
	}
	if l.PerMinute == 0 {
		l.PerMinute = 30
	}
	return l
}
func (l CommentLimits) Valid() bool {
	l = l.Effective()
	return l.Burst >= 1 && l.Burst <= 100 && l.PerMinute >= l.Burst && l.PerMinute <= 1000
}

type CommentCommand struct {
	Kind, RoomID, SessionID, Target, Key, Text, Reason string
	Muted                                              bool
}

func (c CommentCommand) Validate() error {
	if !access.ValidID(c.RoomID) || !access.ValidID(c.SessionID) || !commentKey(c.Key) {
		return Fail(apperror.ValidationFailed)
	}
	switch c.Kind {
	case "comment.created":
		if !CommentText(c.Text) || c.Target != "" || c.Reason != "" {
			return Fail(apperror.ValidationFailed)
		}
	case "comment.deleted", "comment.muted", "comment.unmuted":
		if !access.ValidID(c.Target) || !Text(c.Reason, 500) || c.Text != "" {
			return Fail(apperror.ValidationFailed)
		}
	default:
		return Fail(apperror.ValidationFailed)
	}
	return nil
}
func commentKey(s string) bool {
	if len(s) < 1 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if r < 33 || r > 126 {
			return false
		}
	}
	return true
}
func CommentText(s string) bool {
	if len(s) == 0 || len(s) > 1600 || !utf8.ValidString(s) || utf8.RuneCountInString(s) > 400 || strings.TrimSpace(s) == "" {
		return false
	}
	visible := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			visible = true
		}
		if unicode.Is(unicode.Cf, r) && r != 0x200c && r != 0x200d || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
			return false
		}
		if unicode.IsControl(r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return false
		}
	}
	return visible
}

type CommentVisual struct {
	Category     string    `json:"category"`
	AssetID      string    `json:"asset_id,omitempty"`
	AssetVersion string    `json:"asset_version,omitempty"`
	Format       string    `json:"format"`
	Color        string    `json:"bubble_color,omitempty"`
	Profile      string    `json:"processing_profile,omitempty"`
	Width        int       `json:"width,omitempty"`
	Height       int       `json:"height,omitempty"`
	Frames       int       `json:"frame_count,omitempty"`
	Duration     int       `json:"duration_ms,omitempty"`
	FPS          int       `json:"fps,omitempty"`
	Transparent  bool      `json:"transparent,omitempty"`
	Overlay      bool      `json:"overlay_eligible,omitempty"`
	ValidUntil   time.Time `json:"valid_until"`
}
type CommentEvent struct {
	Version   int             `json:"version"`
	ID        string          `json:"event_id"`
	RoomID    string          `json:"room_id"`
	SessionID string          `json:"session_id"`
	Sequence  string          `json:"sequence"`
	Kind      string          `json:"kind"`
	SenderID  string          `json:"sender_id"`
	At        time.Time       `json:"server_timestamp"`
	CommentID string          `json:"comment_id,omitempty"`
	TargetID  string          `json:"target_id,omitempty"`
	Text      string          `json:"text,omitempty"`
	Visuals   []CommentVisual `json:"visuals"`
}
type CommentPage struct {
	Events []CommentEvent `json:"events"`
	Next   string         `json:"next_cursor"`
	More   bool           `json:"has_more"`
}
type CommentStore interface {
	CommentCommand(context.Context, access.Credentials, CommentCommand) (CommentEvent, error)
	CommentHistory(context.Context, access.Credentials, string, string, string, int) (CommentPage, error)
}

func (s *Service) CommentCommand(ctx context.Context, c access.Credentials, in CommentCommand) (CommentEvent, error) {
	r, ok := s.store.(CommentStore)
	if !ok {
		return CommentEvent{}, Fail(apperror.ServiceUnavailable)
	}
	return r.CommentCommand(ctx, c, in)
}
func (s *Service) CommentHistory(ctx context.Context, c access.Credentials, room, session, cursor string, limit int) (CommentPage, error) {
	r, ok := s.store.(CommentStore)
	if !ok {
		return CommentPage{}, Fail(apperror.ServiceUnavailable)
	}
	return r.CommentHistory(ctx, c, room, session, cursor, limit)
}

func CommentHistoryCursor(room, session, cursor string, limit int) (int64, error) {
	var after int64
	var e error
	if cursor != "" {
		after, e = strconv.ParseInt(cursor, 10, 64)
	}
	if !access.ValidID(room) || !access.ValidID(session) || e != nil || after < 0 || cursor != "" && strconv.FormatInt(after, 10) != cursor || limit < 1 || limit > 50 {
		return 0, Fail(apperror.ValidationFailed)
	}
	return after, nil
}

// EncodeCommentEvent targets a JSON data packet, not an HTML document. Avoid
// HTML escaping amplification while preserving the strict transport budget.
func EncodeCommentEvent(event CommentEvent) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if e := encoder.Encode(event); e != nil || out.Len() > 4096 {
		return nil, Fail(apperror.ValidationFailed)
	}
	return out.Bytes(), nil
}
