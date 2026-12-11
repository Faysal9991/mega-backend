package delivery

import (
	"os"
	"testing"
)

func TestEffectsUseExistingApprovedFormats(t *testing.T) {
	p, m, s := picture(t, 8, 8, false)
	if v, e := ProcessPackageImage(p, m, s, "room_effect"); e != nil || v.Format != "png" {
		t.Fatal("effect PNG", e)
	}
	g := animation(t, 2, 8, 8, 10)
	if v, e := ProcessPackageImage(g, "image/gif", digest(g), "room_effect"); e != nil || v.Format != "gif" {
		t.Fatal("effect GIF", e)
	}
	sv, e := os.ReadFile("../../../tests/compat/flutter_svga/assets/white.svga")
	if e != nil {
		t.Fatal(e)
	}
	if v, e := ProcessPackageImage(sv, "application/x-svga", digest(sv), "room_effect"); e != nil || v.Format != "svga" {
		t.Fatal("effect limited SVGA", e)
	}
	for _, m := range []string{"image/svg+xml", "image/jpeg", "application/octet-stream"} {
		if (Upload{Purpose: "room_effect", ContentType: m, Size: 1, SHA256: digest([]byte{1})}).Validate() == nil {
			t.Fatal("unapproved animation format")
		}
	}
	if _, e = ProcessPackageImage([]byte("bad svga"), "application/x-svga", digest([]byte("bad svga")), "room_effect"); e == nil {
		t.Fatal("malformed SVGA")
	}
}
