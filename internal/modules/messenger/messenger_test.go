package messenger

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestCommandsAndUnicode(t *testing.T) {
	l := DefaultLimits()
	if !l.Valid() {
		t.Fatal("limits")
	}
	id := strings.Repeat("a", 32)
	for _, c := range []Command{{Action: "send", Text: "বাংলা English 👨‍👩‍👧‍👦\n👍"}, {Action: "send", AssetID: id}, {Action: "send", Text: "reply", ReplyID: id}, {Action: "edit", Text: "নতুন", MessageID: id, Revision: 1}, {Action: "delete_everyone", MessageID: id, Revision: 1}, {Action: "delete_self", MessageID: id}, {Action: "react", MessageID: id, Emoji: "❤️"}, {Action: "react", MessageID: id}, {Action: "seen", ThroughSeq: 1}, {Action: "delivered", ThroughSeq: 1}, {Action: "report", Reason: "abuse"}} {
		if !c.Validate(l) {
			t.Fatalf("valid rejected %+v", c)
		}
	}
	for _, c := range []Command{{Action: "send"}, {Action: "send", Text: "  "}, {Action: "send", Text: strings.Repeat("ক", l.TextBytes)}, {Action: "send", Text: string([]byte{0xff})}, {Action: "send", Text: "a\x00b"}, {Action: "send", Text: "text", Emoji: "👍"}, {Action: "react", MessageID: id, Emoji: "http://invalid"}, {Action: "seen", ThroughSeq: -1}, {Action: "edit", Text: "new", MessageID: id}, {Action: "delete_everyone", MessageID: id}, {Action: "report", Reason: "unreviewed"}, {Action: "send", Text: "hello", AssetID: "forged"}} {
		if c.Validate(l) {
			t.Fatalf("invalid accepted %+v", c)
		}
	}
}
func TestMessageNullsAndPrivateFields(t *testing.T) {
	now := time.Now().UTC()
	b, e := json.Marshal(Message{ID: strings.Repeat("a", 32), Text: "বাংলা 😀", Created: now, Reactions: json.RawMessage(`[]`)})
	if e != nil {
		t.Fatal(e)
	}
	var v map[string]any
	if json.Unmarshal(b, &v) != nil {
		t.Fatal("json")
	}
	for _, k := range []string{"seen_at", "delivered_at", "deleted_at", "edited_at"} {
		value, ok := v[k]
		if !ok || value != nil {
			t.Fatal("timestamp null contract", k)
		}
	}
	for _, k := range []string{"Seen", "Edited", "session_id", "installation_id", "object_key"} {
		if _, ok := v[k]; ok {
			t.Fatal("private/internal field", k)
		}
	}
}
