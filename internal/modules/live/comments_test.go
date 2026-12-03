package live

import (
	"bytes"
	"github.com/Faysal9991/mega-backend/internal/modules/access"
	"strings"
	"testing"
	"time"
)

func TestCommentUnicodeAndAbuse(t *testing.T) {
	for _, v := range []string{"বাংলা কথা ❤️", "Hello 👨‍👩‍👧‍👦", "পরীক্ষা 👍🏽", strings.Repeat("🙂", 400)} {
		if !CommentText(v) {
			t.Fatal("valid Unicode rejected")
		}
	}
	for _, v := range []string{"", "  ", "hello\nspam", "x\x00", string([]byte{255}), strings.Repeat("🙂", 401), "x\u202ey", "\u200d\u200c", "\u200b", "a\u2028b"} {
		if CommentText(v) {
			t.Fatal("abusive/oversized text accepted")
		}
	}
	if (CommentLimits{Burst: 6, PerMinute: 5}).Valid() || (CommentLimits{Burst: 101, PerMinute: 500}).Valid() {
		t.Fatal("unbounded config")
	}
	c := CommentCommand{Kind: "comment.created", RoomID: strings.Repeat("a", 32), SessionID: strings.Repeat("b", 32), Key: "synthetic", Text: "বাংলা 🙂"}
	if c.Validate() != nil {
		t.Fatal("valid command")
	}
	c.Target = strings.Repeat("c", 32)
	if c.Validate() == nil {
		t.Fatal("untrusted field")
	}
	for _, p := range []string{CommentMute, CommentDelete} {
		if access.PackagePower(p) {
			t.Fatal("package-safe moderation")
		}
		for _, roles := range access.RoomDefaults() {
			for _, power := range roles {
				if power == p {
					t.Fatal("expanded room preset")
				}
			}
		}
		for _, power := range access.ModeratorDefaults() {
			if power == p {
				t.Fatal("expanded Moderator preset")
			}
		}
	}
}

func TestCommentPacketHTMLCharactersStayWithinBudget(t *testing.T) {
	id := strings.Repeat("a", 32)
	event := CommentEvent{Version: 1, ID: id, RoomID: id, SessionID: id, Sequence: "9223372036854775807", Kind: "comment.created", SenderID: id, At: time.Now().UTC(), CommentID: id, Text: strings.Repeat("<", 400), Visuals: []CommentVisual{}}
	for _, category := range []string{"profile_frame", "comment_frame", "chat_bubble_frame", "badge"} {
		event.Visuals = append(event.Visuals, CommentVisual{Category: category, AssetID: id, AssetVersion: id, Format: "svga", Profile: "svga-2x-bitmap-v1", Width: 1024, Height: 1024, Frames: 300, Duration: 30000, FPS: 30, Transparent: true, Overlay: true, ValidUntil: time.Now().UTC().Add(time.Hour)})
	}
	event.Visuals = append(event.Visuals, CommentVisual{Category: "bubble_color", Format: "color", Color: "#ABCDEF", ValidUntil: time.Now().UTC().Add(time.Hour)})
	data, e := EncodeCommentEvent(event)
	if e != nil || len(data) > 4096 || bytes.Contains(data, []byte("\\u003c")) {
		t.Fatal("valid bounded comment expanded during transport")
	}
	event.Text = strings.Repeat("x", 5000)
	if _, e = EncodeCommentEvent(event); e == nil {
		t.Fatal("transport bound bypass")
	}
}
