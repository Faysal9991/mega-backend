package delivery

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/svga"
	"image"
	"image/draw"
	"image/gif"
	"image/png"
)

// Package format eligibility is independent of the actual binary validation.
// SVGA must satisfy the strict versioned bitmap compatibility profile.
func PackagePurpose(p string) bool {
	switch p {
	case "package_logo", "profile_frame", "comment_frame", "chat_bubble_frame", "package_badge", "entrance_effect", "vehicle_effect":
		return true
	}
	return false
}
func OverlayPurpose(p string) bool {
	return p == "profile_frame" || p == "comment_frame" || p == "chat_bubble_frame"
}
func PackageFormat(p, mime string) bool {
	if mime == "application/x-svga" {
		return PackagePurpose(p) || (p == "withdrawal_method_logo" || p == "room_effect")
	}
	if OverlayPurpose(p) {
		return mime == "image/png"
	}
	if p == "vehicle_effect" {
		return false
	}
	if p == "entrance_effect" {
		return mime == "image/gif"
	}
	return (PackagePurpose(p) || (p == "withdrawal_method_logo" || p == "room_effect")) && (mime == "image/png" || mime == "image/gif")
}

func ProcessPackageImage(data []byte, mime, checksum, purpose string) (ProcessedImage, error) {
	bad := func() (ProcessedImage, error) { return ProcessedImage{}, Fail("VALIDATION_FAILED") }
	if !PackageFormat(purpose, mime) || len(data) == 0 || int64(len(data)) > MaxImageBytes {
		return bad()
	}
	sum := sha256.Sum256(data)
	if base64.StdEncoding.EncodeToString(sum[:]) != checksum {
		return bad()
	}
	if mime == "application/x-svga" {
		result, e := svga.Validate(data, OverlayPurpose(purpose))
		if e != nil {
			return bad()
		}
		return ProcessedImage{Main: result.Main, Thumbnail: result.Preview, Width: result.Width, Height: result.Height, Format: "svga", Frames: result.Frames, DurationMS: result.DurationMS, Transparent: result.Transparent, Profile: svga.Profile, FPS: result.FPS, EmbeddedImages: result.Images, DecodedPixels: result.DecodedPixels, OverlayEligible: result.Overlay}, nil
	}
	if mime == "image/png" {
		out, e := ProcessImage(data, mime, checksum)
		if e != nil {
			return bad()
		}
		img, e := png.Decode(bytes.NewReader(out.Main))
		if e != nil {
			return bad()
		}
		transparent, clear, visible := 0, 0, 0
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				_, _, _, a := img.At(x, y).RGBA()
				if a < 65535 {
					transparent++
				}
				if a <= 32767 {
					clear++
				}
				if a > 0 {
					visible++
				}
			}
		}
		out.Transparent = transparent > 0
		if OverlayPurpose(purpose) && (clear*100 < out.Width*out.Height || visible == 0) {
			return bad()
		}
		out.Format = "png"
		out.Frames = 1
		out.Profile = "package-raster-v1"
		out.OverlayEligible = OverlayPurpose(purpose)
		return out, nil
	}
	// Preflight before DecodeAll, which otherwise allocates one decoded image
	// per frame. Bound both canvas and cumulative frame allocations.
	if !boundedGIF(data) {
		return bad()
	}
	animation, e := gif.DecodeAll(bytes.NewReader(data))
	if e != nil || len(animation.Image) == 0 {
		return bad()
	}
	var main, thumb bytes.Buffer
	if gif.EncodeAll(&main, animation) != nil || int64(main.Len()) > MaxImageBytes {
		return bad()
	}
	canvas := image.NewNRGBA(image.Rect(0, 0, animation.Config.Width, animation.Config.Height))
	draw.Draw(canvas, animation.Image[0].Bounds(), animation.Image[0], animation.Image[0].Bounds().Min, draw.Src)
	if png.Encode(&thumb, canvas) != nil {
		return bad()
	}
	preview, e := ProcessImage(thumb.Bytes(), "image/png", func() string { x := sha256.Sum256(thumb.Bytes()); return base64.StdEncoding.EncodeToString(x[:]) }())
	if e != nil {
		return bad()
	}
	out := ProcessedImage{Main: main.Bytes(), Thumbnail: preview.Thumbnail, Width: animation.Config.Width, Height: animation.Config.Height, Format: "gif", Frames: len(animation.Image), Profile: "package-raster-v1", EmbeddedImages: len(animation.Image)}
	for i, f := range animation.Image {
		out.DurationMS += animation.Delay[i] * 10
		out.DecodedPixels += int64(f.Bounds().Dx()) * int64(f.Bounds().Dy())
		for _, index := range f.Pix {
			_, _, _, a := f.Palette[index].RGBA()
			if a < 65535 {
				out.Transparent = true
			}
		}
	}
	return out, nil
}

func boundedGIF(b []byte) bool {
	if len(b) < 14 || string(b[:6]) != "GIF87a" && string(b[:6]) != "GIF89a" {
		return false
	}
	u16 := func(i int) int { return int(binary.LittleEndian.Uint16(b[i : i+2])) }
	w, h := u16(6), u16(8)
	if w < 1 || h < 1 || w > 1024 || h > 1024 || w*h > 1_000_000 {
		return false
	}
	i := 13
	if b[10]&128 != 0 {
		i += 3 * (1 << ((b[10] & 7) + 1))
	}
	blocks := func() bool {
		for {
			if i >= len(b) {
				return false
			}
			n := int(b[i])
			i++
			if n == 0 {
				return true
			}
			if n > len(b)-i {
				return false
			}
			i += n
		}
	}
	frames, pixels, duration, delay := 0, 0, 0, 0
	for i < len(b) {
		tag := b[i]
		i++
		switch tag {
		case 0x3b:
			return frames > 0 && i == len(b)
		case 0x21:
			if i >= len(b) {
				return false
			}
			label := b[i]
			i++
			if label == 0xf9 {
				if len(b)-i < 6 || b[i] != 4 || b[i+5] != 0 {
					return false
				}
				delay = u16(i + 2)
				i += 6
			} else if label == 0xff || label == 0xfe {
				if !blocks() {
					return false
				}
			} else {
				return false
			}
		case 0x2c:
			if len(b)-i < 9 {
				return false
			}
			x, y, fw, fh := u16(i), u16(i+2), u16(i+4), u16(i+6)
			flags := b[i+8]
			i += 9
			frames++
			pixels += fw * fh
			duration += delay * 10
			if fw < 1 || fh < 1 || x+fw > w || y+fh > h || frames > 120 || pixels > 8_000_000 || delay < 2 || duration > 30_000 {
				return false
			}
			delay = 0
			if flags&128 != 0 {
				i += 3 * (1 << ((flags & 7) + 1))
			}
			if i >= len(b) || b[i] < 2 || b[i] > 8 {
				return false
			}
			i++
			if !blocks() {
				return false
			}
		default:
			return false
		}
	}
	return false
}
