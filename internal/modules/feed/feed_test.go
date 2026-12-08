package feed

import (
	"strings"
	"testing"
)

func TestContentAndClosedCommands(t *testing.T) {
	id := strings.Repeat("a", 32)
	for _, c := range []Command{{Action: "create", Text: "বাংলা English 😀", Visibility: "only_me"}, {Action: "create", Images: []string{id}, Visibility: "friends"}, {Action: "share", Original: id, Visibility: "public"}} {
		if !c.Valid("") {
			t.Fatal(c)
		}
	}
	for _, c := range []Command{{Action: "create", Visibility: "public"}, {Action: "create", Text: strings.Repeat("ক", 1366), Visibility: "public"}, {Action: "share", Original: id, Images: []string{id}, Visibility: "public"}, {Action: "comment", Text: "x", Images: []string{id}}, {Action: "react", Emoji: "forged"}, {Action: "delete", Text: "forged"}, {Action: "report", Reason: "private contents"}} {
		post := id
		if c.Action == "create" || c.Action == "share" {
			post = ""
		}
		if c.Valid(post) {
			t.Fatal("invalid command accepted", c.Action)
		}
	}
	if !Reaction("👍") || !Reaction("") || Reaction("❤") {
		t.Fatal("reaction set")
	}
	if IDs([]string{id, id}, 4) || Text("x\x00", 4096) || Text(string([]byte{255}), 4096) {
		t.Fatal("strict content bounds")
	}
}
