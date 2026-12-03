package delivery

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"
)

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return base64.StdEncoding.EncodeToString(sum[:])
}
func animation(t *testing.T, frames, w, h, delay int) []byte {
	t.Helper()
	g := &gif.GIF{LoopCount: 0}
	for i := 0; i < frames; i++ {
		f := image.NewPaletted(image.Rect(0, 0, w, h), color.Palette{color.Transparent, color.White})
		f.SetColorIndex(0, 0, 1)
		g.Image = append(g.Image, f)
		g.Delay = append(g.Delay, delay)
	}
	var b bytes.Buffer
	if e := gif.EncodeAll(&b, g); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestPackageRasterValidation(t *testing.T) {
	data, mime, sum := picture(t, 20, 20, false)
	for _, purpose := range []string{"profile_frame", "comment_frame", "chat_bubble_frame"} {
		v, e := ProcessPackageImage(data, mime, sum, purpose)
		if e != nil || !v.Transparent || v.Format != "png" {
			t.Fatal("alpha overlay", e)
		}
	}
	opaque := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			opaque.SetNRGBA(x, y, color.NRGBA{A: 255})
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, opaque); e != nil {
		t.Fatal(e)
	}
	if _, e := ProcessPackageImage(b.Bytes(), "image/png", digest(b.Bytes()), "profile_frame"); e == nil {
		t.Fatal("opaque overlay accepted")
	}
	if _, e := ProcessPackageImage(b.Bytes(), "image/png", digest(b.Bytes()), "package_logo"); e != nil {
		t.Fatal(e)
	}
	almostOpaque := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			almostOpaque.SetNRGBA(x, y, color.NRGBA{R: 255, A: 254})
		}
	}
	b.Reset()
	if e := png.Encode(&b, almostOpaque); e != nil {
		t.Fatal(e)
	}
	if _, e := ProcessPackageImage(b.Bytes(), "image/png", digest(b.Bytes()), "profile_frame"); e == nil {
		t.Fatal("nearly opaque pixels counted as meaningful overlay transparency")
	}
	valid := animation(t, 3, 10, 10, 5)
	v, e := ProcessPackageImage(valid, "image/gif", digest(valid), "entrance_effect")
	if e != nil || v.Frames != 3 || v.DurationMS != 150 || v.Format != "gif" {
		t.Fatal("animation metadata", e)
	}
	decoded, e := gif.DecodeAll(bytes.NewReader(v.Main))
	if e != nil || len(decoded.Image) != 3 || decoded.Delay[1] != 5 {
		t.Fatal("animation flattened", e)
	}
	for _, bad := range [][]byte{valid[:len(valid)-1], append(bytes.Clone(valid), 0), animation(t, 121, 1, 1, 2), animation(t, 2, 1, 1, 2000), animation(t, 1, 1, 1, 1), animation(t, 9, 1024, 900, 2), []byte("<svg/>"), {0x78, 0x9c, 0, 0}} {
		if _, e := ProcessPackageImage(bad, "image/gif", digest(bad), "package_badge"); e == nil {
			t.Fatal("corrupt/resource-excess animation accepted")
		}
	}
	if _, e := ProcessPackageImage(valid, "image/gif", digest(valid), "profile_frame"); e == nil {
		t.Fatal("unsupported animated overlay")
	}
	if _, e := ProcessPackageImage([]byte("SVGA"), "application/x-svga", digest([]byte("SVGA")), "vehicle_effect"); e == nil {
		t.Fatal("unvalidated SVGA bytes approved")
	}
	for _, mime := range []string{"image/svg+xml", "application/octet-stream"} {
		if (Upload{Purpose: "vehicle_effect", Target: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ContentType: mime, Size: 4, SHA256: digest([]byte("SVGA"))}).Validate() == nil {
			t.Fatal("unvalidated SVGA upload accepted")
		}
	}
}

func TestGIFUnusedTransparentPaletteDoesNotClaimAlpha(t *testing.T) {
	f := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.Transparent, color.White})
	for i := range f.Pix {
		f.Pix[i] = 1
	}
	var b bytes.Buffer
	if e := gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{f, f}, Delay: []int{5, 5}}); e != nil {
		t.Fatal(e)
	}
	result, e := ProcessPackageImage(b.Bytes(), "image/gif", digest(b.Bytes()), "package_logo")
	if e != nil || result.Transparent {
		t.Fatal("unused palette entry reported as image transparency", e)
	}
}
func TestWithdrawalLogoUsesExistingValidators(t *testing.T) {
	pngData, mime, sum := picture(t, 16, 16, false)
	v, e := ProcessPackageImage(pngData, mime, sum, "withdrawal_method_logo")
	if e != nil || v.Format != "png" || v.Profile != "package-raster-v1" {
		t.Fatal("withdrawal PNG validation", e)
	}
	gifData := animation(t, 2, 16, 16, 10)
	if v, e = ProcessPackageImage(gifData, "image/gif", digest(gifData), "withdrawal_method_logo"); e != nil || v.Format != "gif" {
		t.Fatal("withdrawal GIF validation", e)
	}
	for _, mime := range []string{"image/png", "image/gif", "application/x-svga"} {
		if e := (Upload{Purpose: "withdrawal_method_logo", ContentType: mime, Size: 1, SHA256: digest([]byte{1})}).Validate(); e != nil {
			t.Fatal("supported purpose MIME", e)
		}
	}
	if _, e = ProcessPackageImage([]byte("bad svga"), "application/x-svga", digest([]byte("bad svga")), "withdrawal_method_logo"); e == nil {
		t.Fatal("invalid SVGA accepted")
	}
}
