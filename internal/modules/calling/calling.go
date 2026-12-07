// Package calling owns test-gated one-to-one signaling, never Wallet or billing.
package calling

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/modules/live"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"time"
)

type Limits struct {
	Ring, Connect, Reconnect, TokenTTL, MaxDuration, Quarantine, Database, Provider time.Duration
	StartsPerMinute                                                                 int32
}

func DefaultLimits() Limits {
	return Limits{30 * time.Second, 45 * time.Second, 20 * time.Second, 30 * time.Second, time.Hour, 15 * time.Minute, 8 * time.Second, 3 * time.Second, 3}
}
func (l Limits) Valid() bool {
	return l.Ring >= 5*time.Second && l.Ring <= time.Minute && l.Connect >= 5*time.Second && l.Connect <= 2*time.Minute && l.Reconnect >= 5*time.Second && l.Reconnect <= time.Minute && l.TokenTTL >= 5*time.Second && l.TokenTTL <= time.Minute && l.MaxDuration >= time.Minute && l.MaxDuration <= 4*time.Hour && l.Quarantine >= 15*time.Minute && l.Quarantine <= time.Hour && l.Database >= time.Millisecond*100 && l.Database <= 30*time.Second && l.Provider >= time.Millisecond*100 && l.Provider <= 10*time.Second && l.StartsPerMinute >= 1 && l.StartsPerMinute <= 10
}
func Terminal(s string) bool {
	switch s {
	case "rejected", "cancelled", "busy", "missed", "ended", "failed":
		return true
	}
	return false
}
func Next(state, action string, caller bool) (string, error) {
	if Terminal(state) {
		return "", Fail(apperror.Conflict)
	}
	switch action {
	case "accept":
		if !caller && state == "ringing" {
			return "accepted", nil
		}
	case "reject":
		if !caller && state == "ringing" {
			return "rejected", nil
		}
	case "busy":
		if !caller && state == "ringing" {
			return "busy", nil
		}
	case "cancel":
		if caller && state == "ringing" {
			return "cancelled", nil
		}
	case "hangup":
		if state != "ringing" {
			return "ended", nil
		}
	case "reconnect":
		if state == "connecting" || state == "connected" || state == "reconnecting" {
			return "reconnecting", nil
		}
	}
	return "", Fail(apperror.Conflict)
}
func Fail(c apperror.Code) error { return access.Failure(c) }

type Call struct {
	ID           string     `json:"call_id"`
	Conversation string     `json:"conversation_id"`
	Caller       string     `json:"caller_id"`
	Callee       string     `json:"callee_id"`
	Type         string     `json:"call_type"`
	State        string     `json:"state"`
	Revision     int64      `json:"revision"`
	Epoch        int64      `json:"epoch"`
	Created      time.Time  `json:"created_at"`
	Accepted     *time.Time `json:"accepted_at"`
	Connected    *time.Time `json:"media_connected_at"`
	Ended        *time.Time `json:"ended_at"`
	DurationMS   int64      `json:"duration_ms"`
	StateReason  string     `json:"state_reason"`
	Reason       string     `json:"termination_reason"`
	Cleanup      bool       `json:"provider_cleanup_pending"`
	MediaActive  bool       `json:"media_active"`
	Billing      string     `json:"billing_state"`
	Pricing      *string    `json:"pricing_policy_ref"`
}
type Page struct {
	Items []Call  `json:"items"`
	Next  *string `json:"-"`
	More  bool    `json:"-"`
}
type Token struct {
	Token    string    `json:"token"`
	URL      string    `json:"url"`
	CallID   string    `json:"call_id"`
	Room     string    `json:"room"`
	Identity string    `json:"identity"`
	Epoch    int64     `json:"epoch"`
	Expires  time.Time `json:"expires_at"`
}
type Grant struct {
	live.Grant
	Epoch   int64
	Expires time.Time
}
type API interface {
	Start(context.Context, access.Credentials, string, string, string) (Call, error)
	Command(context.Context, access.Credentials, string, string, string) (Call, error)
	Read(context.Context, access.Credentials, string) (Call, error)
	History(context.Context, access.Credentials, string, int) (Page, error)
	Token(context.Context, access.Credentials, string) (Token, error)
	Report(context.Context, access.Credentials, string, string, string) error
	Terminate(context.Context, access.Credentials, string, string, string) error
}
