package delivery

import (
	"encoding/base64"
	"testing"
)

func TestMessengerImagePurposeIsImageOnly(t *testing.T) {
	for _, mime := range []string{"image/png", "image/jpeg"} {
		u := Upload{Purpose: "messenger_image", ContentType: mime, Size: 100, SHA256: base64.StdEncoding.EncodeToString(make([]byte, 32))}
		if e := u.Validate(); e != nil {
			t.Fatal("private image rejected", e)
		}
	}
	for _, v := range []struct{ purpose, mime string }{{"messenger_image", "audio/ogg"}, {"messenger_voice", "audio/ogg"}, {"messenger_image", "image/gif"}, {"messenger_image", "application/x-svga"}} {
		u := Upload{Purpose: v.purpose, ContentType: v.mime, Size: 100, SHA256: base64.StdEncoding.EncodeToString(make([]byte, 32))}
		if u.Validate() == nil {
			t.Fatal("unchecked private format accepted", v)
		}
	}
}

func TestFeedImagePurposeIsolation(t *testing.T) {
	u := Upload{Purpose: "feed_image", ContentType: "image/jpeg", Size: 100, SHA256: base64.StdEncoding.EncodeToString(make([]byte, 32))}
	if u.Validate() != nil || !PrivateImagePurpose(u.Purpose) || PrivateImageNamespace(u.Purpose) != "feed" || PrivateImageNamespace("messenger_image") != "messenger" {
		t.Fatal("private feed image purpose")
	}
	u.ContentType = "image/gif"
	if u.Validate() == nil {
		t.Fatal("unapproved animation")
	}
}
