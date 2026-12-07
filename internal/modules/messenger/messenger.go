// Package messenger owns private one-to-one messaging policy. It does not claim E2EE.
package messenger

import (
	"context"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Limits struct {
	TextBytes, Page, Unread int
	SendsPerMinute          int32
	TypingTTL               time.Duration
}

func DefaultLimits() Limits { return Limits{4096, 100, 1000, 30, 6 * time.Second} }
func (l Limits) Valid() bool {
	return l.TextBytes >= 1 && l.TextBytes <= 16384 && l.TextBytes*l.Page <= 512<<10 && l.Page >= 1 && l.Page <= 100 && l.Unread >= 1 && l.Unread <= 10000 && l.SendsPerMinute >= 1 && l.SendsPerMinute <= 120 && l.TypingTTL >= 2*time.Second && l.TypingTTL <= 10*time.Second
}
func Fail(c apperror.Code) error { return access.Failure(c) }
func Text(s string, max int, empty bool) bool {
	if !utf8.ValidString(s) || len(s) > max || !empty && strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return false
		}
	}
	return true
}

// Deliberately bounded reviewed emoji set; arbitrary text/URL reactions are rejected.
func Emoji(s string) bool {
	switch s {
	case "", "👍", "👎", "❤️", "😂", "😮", "😢", "🙏", "🔥", "🎉", "😍", "✅":
		return true
	}
	return false
}

type Command struct {
	Action     string `json:"action"`
	Text       string `json:"text,omitempty"`
	AssetID    string `json:"asset_id,omitempty"`
	ReplyID    string `json:"reply_id,omitempty"`
	MessageID  string `json:"message_id,omitempty"`
	Revision   int64  `json:"revision,omitempty"`
	ThroughSeq int64  `json:"through_seq,omitempty"`
	Emoji      string `json:"emoji,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

func (c Command) Validate(l Limits) bool {
	for _, id := range []string{c.AssetID, c.ReplyID, c.MessageID} {
		if id != "" && !access.ValidID(id) {
			return false
		}
	}
	if !Text(c.Text, l.TextBytes, true) {
		return false
	}
	switch c.Action {
	case "send":
		return (strings.TrimSpace(c.Text) != "" || c.AssetID != "") && c.MessageID == "" && c.Revision == 0 && c.ThroughSeq == 0 && c.Emoji == "" && c.Reason == ""
	case "edit":
		return c.MessageID != "" && c.Revision > 0 && Text(c.Text, l.TextBytes, false) && c.AssetID == "" && c.ReplyID == "" && c.ThroughSeq == 0 && c.Emoji == "" && c.Reason == ""
	case "delete_everyone":
		return c.MessageID != "" && c.Revision > 0 && c.Text == "" && c.AssetID == "" && c.ReplyID == "" && c.ThroughSeq == 0 && c.Emoji == "" && c.Reason == ""
	case "delete_self", "react":
		return c.MessageID != "" && c.Text == "" && c.AssetID == "" && c.ReplyID == "" && c.Revision == 0 && c.ThroughSeq == 0 && c.Reason == "" && (c.Action == "react" && Emoji(c.Emoji) || c.Action == "delete_self" && c.Emoji == "")
	case "delivered", "seen":
		return c.ThroughSeq > 0 && c.MessageID == "" && c.Text == "" && c.AssetID == "" && c.ReplyID == "" && c.Revision == 0 && c.Emoji == "" && c.Reason == ""
	case "report":
		return (c.Reason == "spam" || c.Reason == "abuse" || c.Reason == "other") && c.Text == "" && c.AssetID == "" && c.ReplyID == "" && c.Revision == 0 && c.ThroughSeq == 0 && c.Emoji == ""
	}
	return false
}

type Message struct {
	ID        string          `json:"message_id"`
	Seq       int64           `json:"sequence"`
	Sender    string          `json:"sender_id"`
	Text      string          `json:"text"`
	Asset     string          `json:"asset_id"`
	Reply     string          `json:"reply_id"`
	Revision  int64           `json:"revision"`
	Deleted   bool            `json:"deleted"`
	Created   time.Time       `json:"created_at"`
	Edited    *time.Time      `json:"-"`
	DeletedAt *time.Time      `json:"-"`
	Delivered *time.Time      `json:"-"`
	Seen      *time.Time      `json:"-"`
	Reactions json.RawMessage `json:"reactions"`
}

// Marshal fields with explicit stable timestamp names and deliberate nulls.
func (m Message) MarshalJSON() ([]byte, error) {
	type alias Message
	return json.Marshal(struct {
		alias
		Edited    *time.Time `json:"edited_at"`
		DeletedAt *time.Time `json:"deleted_at"`
		Delivered *time.Time `json:"delivered_at"`
		Seen      *time.Time `json:"seen_at"`
	}{alias(m), m.Edited, m.DeletedAt, m.Delivered, m.Seen})
}

type Result struct {
	SentAt         *time.Time `json:"sent_at"`
	ConversationID string     `json:"conversation_id"`
	MessageID      string     `json:"message_id"`
	EventID        string     `json:"event_id"`
	Revision       int64      `json:"revision"`
	Sequence       int64      `json:"sequence"`
	ReportID       string     `json:"report_id"`
}
type Page struct {
	Revision *int64                       `json:"revision,omitempty"`
	Items    any                          `json:"items"`
	Visuals  map[string][]json.RawMessage `json:"visuals,omitempty"`
	Next     *string                      `json:"-"`
	More     bool                         `json:"-"`
}
type Presence struct {
	Online   bool       `json:"online"`
	LastSeen *time.Time `json:"last_seen_at"`
}
type Store interface {
	Open(context.Context, access.Credentials, string) (Result, error)
	Command(context.Context, access.Credentials, string, string, Command) (Result, error)
	List(context.Context, access.Credentials, string, string, int) (Page, error)
	Typing(context.Context, access.Credentials, string, bool) error
	Presence(context.Context, access.Credentials, string) (Presence, error)
	Attachment(context.Context, access.Credentials, string, string) (string, error)
}
