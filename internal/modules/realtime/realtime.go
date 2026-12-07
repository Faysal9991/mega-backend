// Package realtime owns personal notification transport contracts. Room events stay in LiveKit.
package realtime

import (
	"context"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"time"
)

type Event struct {
	Template  string          `json:"template"`
	ID        string          `json:"notification_id"`
	Version   int32           `json:"version"`
	Sequence  int64           `json:"-"`
	Type      string          `json:"type"`
	Reference string          `json:"reference"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
	ReadAt    *time.Time      `json:"read_at"`
}
type Page struct {
	Events []Event           `json:"notifications"`
	Typing []json.RawMessage `json:"-"`
	Unread int64             `json:"unread_count"`
	More   bool              `json:"has_more"`
	Cursor string            `json:"next_cursor"`
}
type Presence struct {
	Online      bool  `json:"online"`
	Connections int64 `json:"connections"`
}
type Store interface {
	Open(context.Context, access.Credentials, string, string, int, int) error
	Close(context.Context, string) error
	Poll(context.Context, access.Credentials, string, string, int) (Page, error)
	Ack(context.Context, access.Credentials, string) error
	Presence(context.Context, access.Credentials) (Presence, error)
}
