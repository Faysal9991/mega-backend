// Package feed owns authenticated social content; Messenger and Wallet are separate.
package feed

import (
	"context"
	"encoding/json"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"github.com/Faysal9991/mega-backend/internal/platform/apperror"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const PostModerate = "feed.posts.moderate"
const CommentModerate = "feed.comments.moderate"
const MaxImages = 4
const MaxMentions = 8

var reactions = []string{"👍", "❤️", "😂", "😮", "😢", "😡"}

func Reaction(v string) bool { return v == "" || slices.Contains(reactions, v) }
func Text(v string, max int) bool {
	if !utf8.ValidString(v) || len(v) > max {
		return false
	}
	for _, r := range v {
		if unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' {
			return false
		}
	}
	return true
}
func IDs(v []string, max int) bool {
	if len(v) > max {
		return false
	}
	seen := map[string]bool{}
	for _, id := range v {
		if !access.ValidID(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}
func Visibility(v string) bool   { return slices.Contains([]string{"public", "friends", "only_me"}, v) }
func Fail(c apperror.Code) error { return access.Failure(c) }

type Command struct {
	Action     string   `json:"action"`
	Text       string   `json:"text,omitempty"`
	Visibility string   `json:"visibility,omitempty"`
	Images     []string `json:"image_ids,omitempty"`
	Mentions   []string `json:"mention_ids,omitempty"`
	Original   string   `json:"original_post_id,omitempty"`
	Revision   int64    `json:"expected_revision,omitempty"`
	Comment    string   `json:"comment_id,omitempty"`
	Parent     string   `json:"parent_comment_id,omitempty"`
	Emoji      string   `json:"emoji,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

func (c Command) Valid(id string) bool {
	if id != "" && !access.ValidID(id) || !IDs(c.Images, MaxImages) || !IDs(c.Mentions, MaxMentions) || !Text(c.Text, 4096) {
		return false
	}
	switch c.Action {
	case "create":
		return id == "" && Visibility(c.Visibility) && (strings.TrimSpace(c.Text) != "" || len(c.Images) > 0) && c.Original == "" && c.Revision == 0 && c.Comment == "" && c.Parent == "" && c.Emoji == "" && c.Reason == ""
	case "share":
		return id == "" && access.ValidID(c.Original) && Visibility(c.Visibility) && len(c.Images) == 0 && c.Revision == 0 && c.Comment == "" && c.Parent == "" && c.Emoji == "" && c.Reason == ""
	case "edit":
		return id != "" && Visibility(c.Visibility) && c.Revision > 0 && c.Original == "" && c.Comment == "" && c.Parent == "" && c.Emoji == "" && c.Reason == ""
	case "comment":
		return id != "" && strings.TrimSpace(c.Text) != "" && Text(c.Text, 2048) && (c.Parent == "" || access.ValidID(c.Parent)) && len(c.Images) == 0 && c.Visibility == "" && c.Original == "" && c.Revision == 0 && c.Comment == "" && c.Emoji == "" && c.Reason == ""
	case "react":
		return id != "" && Reaction(c.Emoji) && c.emptyContent() && c.Comment == "" && c.Reason == ""
	case "delete", "hide", "unhide":
		return id != "" && c.emptyContent() && c.Comment == "" && c.Emoji == "" && c.Reason == ""
	case "delete_comment":
		return id != "" && access.ValidID(c.Comment) && c.emptyContent() && c.Emoji == "" && c.Reason == ""
	case "report":
		return id != "" && c.emptyContent() && c.Emoji == "" && c.Comment == "" && slices.Contains([]string{"spam", "abuse", "other"}, c.Reason)
	}
	return false
}
func (c Command) emptyContent() bool {
	return c.Text == "" && c.Visibility == "" && len(c.Images) == 0 && len(c.Mentions) == 0 && c.Original == "" && c.Revision == 0 && c.Parent == ""
}

type Result struct {
	Post     string  `json:"post_id"`
	Comment  *string `json:"comment_id"`
	Revision int64   `json:"revision"`
	Action   string  `json:"action"`
}
type Page struct {
	Items []json.RawMessage `json:"items"`
	Next  *string           `json:"next_cursor"`
	More  bool              `json:"has_more"`
}
type API interface {
	Command(context.Context, access.Credentials, string, string, Command) (Result, error)
	Get(context.Context, access.Credentials, string) (json.RawMessage, error)
	List(context.Context, access.Credentials, string, string, string, int) (Page, error)
	Comments(context.Context, access.Credentials, string, string, int) (Page, error)
	Image(context.Context, access.Credentials, string, string) (string, error)
	Moderate(context.Context, access.Credentials, string, string, string, string) error
}
