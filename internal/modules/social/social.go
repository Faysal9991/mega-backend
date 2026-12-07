// Package social owns friendship, directional follow and personal safety policy.
package social

import (
	"context"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
)

type Privacy struct {
	FriendRequests string `json:"friend_requests"`
	Presence       string `json:"presence"`
}

func (p Privacy) Valid() bool {
	return (p.FriendRequests == "nobody" || p.FriendRequests == "everyone") && (p.Presence == "nobody" || p.Presence == "friends")
}

type Request struct {
	Action    string `json:"action"`
	RequestID string `json:"request_id"`
}
type Relationship struct {
	Friendship string `json:"friendship"`
	RequestID  string `json:"request_id"`
	Following  bool   `json:"following"`
	FollowedBy bool   `json:"followed_by"`
	Blocked    bool   `json:"blocked"`
}
type Counts struct {
	Followers int64 `json:"followers"`
	Following int64 `json:"following"`
}
type Entry struct {
	AccountID string `json:"account_id"`
	RequestID string `json:"request_id,omitempty"`
}
type Page struct {
	Items []Entry `json:"items"`
	Next  *string `json:"-"`
	More  bool    `json:"-"`
}

func Fail(c apperror.Code) error { return access.Failure(c) }

// Next requires the current request generation for every pending-request action.
// Crossed requests never imply acceptance. Repeated terminal actions are no-ops.
func Next(state, action string, requester bool) (string, error) {
	switch action {
	case "send":
		if state == "pending" || state == "accepted" {
			return state, nil
		}
		return "pending", nil
	case "accept":
		if !requester && (state == "pending" || state == "accepted") {
			return "accepted", nil
		}
	case "reject":
		if !requester && (state == "pending" || state == "rejected") {
			return "rejected", nil
		}
	case "cancel":
		if requester && (state == "pending" || state == "cancelled") {
			return "cancelled", nil
		}
	case "remove":
		if state == "accepted" || state == "removed" {
			return "removed", nil
		}
	}
	return "", Fail(apperror.Conflict)
}

type Store interface {
	Mutate(context.Context, access.Credentials, string, string, Request) (Relationship, error)
	Relationship(context.Context, access.Credentials, string) (Relationship, error)
	Privacy(context.Context, access.Credentials, *Privacy) (Privacy, error)
	List(context.Context, access.Credentials, string, string, int) (Page, error)
	Counts(context.Context, access.Credentials) (Counts, error)
}
