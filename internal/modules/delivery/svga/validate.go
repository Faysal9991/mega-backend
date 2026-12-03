package svga

import (
	"bytes"
	"compress/zlib"
	"errors"
	"image"
	"image/png"
	"io"
	"math"
	"regexp"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

const Profile = "svga-2x-bitmap-v1"
const MaxCompressed = 2 << 20
const MaxInflated = 8 << 20

var ErrInvalid = errors.New("unsupported or invalid SVGA bitmap profile")
var keyPattern = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,63}$`)

type Result struct {
	Main, Preview                                  []byte
	Width, Height, Frames, FPS, DurationMS, Images int
	DecodedPixels                                  int64
	Transparent, Overlay                           bool
}
type layer struct {
	key    string
	frames []frame
}
type frame struct{ alpha, width, height, a, b, c, d, tx, ty float64 }

func value(m protoreflect.Message, name protoreflect.Name) protoreflect.Value {
	return m.Get(m.Descriptor().Fields().ByName(name))
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

type boundedBuffer struct {
	bytes.Buffer
	max int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.max-b.Len() {
		return 0, ErrInvalid
	}
	return b.Buffer.Write(p)
}

func Validate(data []byte, overlay bool) (Result, error) {
	bad := func() (Result, error) { return Result{}, ErrInvalid }
	if len(data) == 0 || len(data) > MaxCompressed {
		return bad()
	}
	input := bytes.NewReader(data)
	reader, e := zlib.NewReader(input)
	if e != nil {
		return bad()
	}
	raw, e := io.ReadAll(io.LimitReader(reader, MaxInflated+1))
	closeErr := reader.Close()
	if e != nil || closeErr != nil || len(raw) > MaxInflated || input.Len() != 0 {
		return bad()
	}
	if e = (&wireBudget{}).check(raw, movieSchema, 0); e != nil {
		return bad()
	}
	movie := dynamicpb.NewMessage(movieSchema)
	if e = (proto.UnmarshalOptions{RecursionLimit: 8}).Unmarshal(raw, movie); e != nil {
		return bad()
	}
	if value(movie, "version").String() != "2.0" {
		return bad()
	}
	params := value(movie, "params").Message()
	w, h := value(params, "width").Float(), value(params, "height").Float()
	fps, frames := int(value(params, "fps").Int()), int(value(params, "frames").Int())
	if !finite(w) || !finite(h) || w < 1 || h < 1 || w > 1024 || h > 1024 || w*h > 1_000_000 || w != math.Trunc(w) || h != math.Trunc(h) || frames < 1 || frames > 300 || fps < 1 || fps > 30 || frames > fps*30 {
		return bad()
	}
	allowedFPS := map[int]bool{1: true, 2: true, 3: true, 5: true, 6: true, 10: true, 12: true, 15: true, 20: true, 30: true}
	if !allowedFPS[fps] {
		return bad()
	}
	result := Result{Width: int(w), Height: int(h), Frames: frames, FPS: fps, DurationMS: (frames*1000 + fps - 1) / fps}
	images := value(movie, "images").Map()
	if images.Len() < 1 || images.Len() > 32 {
		return bad()
	}
	result.Images = images.Len()
	decoded := map[string]image.Image{}
	valid := true
	images.Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
		key, encoded := k.String(), v.Bytes()
		if !keyPattern.MatchString(key) || strings.Contains(key, "..") || strings.HasSuffix(key, ".matte") || strings.HasSuffix(key, ".vector") {
			valid = false
			return false
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(encoded))
		if err != nil || len(encoded) < 25 || encoded[24] > 8 || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
			valid = false
			return false
		}
		result.DecodedPixels += int64(cfg.Width) * int64(cfg.Height)
		if result.DecodedPixels > 8_000_000 {
			valid = false
			return false
		}
		img, err := png.Decode(bytes.NewReader(encoded))
		if err != nil {
			valid = false
			return false
		}
		decoded[key] = img
		if imageAlpha(img) {
			result.Transparent = true
		}
		// Strip embedded metadata while preserving bitmap pixels and alpha.
		clean := &boundedBuffer{max: MaxCompressed}
		if png.Encode(clean, img) != nil {
			valid = false
			return false
		}
		images.Set(k, protoreflect.ValueOfBytes(clean.Bytes()))
		return true
	})
	if !valid {
		return bad()
	}
	sprites := value(movie, "sprites").List()
	if sprites.Len() < 1 || sprites.Len() > 16 || sprites.Len()*frames > 4096 || overlay && sprites.Len() != 1 {
		return bad()
	}
	layers := make([]layer, 0, sprites.Len())
	used := map[string]bool{}
	work := make([]float64, frames)
	rawWork := make([]int64, frames)
	for i := 0; i < sprites.Len(); i++ {
		s := sprites.Get(i).Message()
		key := value(s, "image_key").String()
		if decoded[key] == nil {
			return bad()
		}
		used[key] = true
		fs := value(s, "frames").List()
		if fs.Len() != frames {
			return bad()
		}
		l := layer{key: key, frames: make([]frame, frames)}
		for j := 0; j < frames; j++ {
			m := fs.Get(j).Message()
			layout := value(m, "layout").Message()
			f := frame{alpha: value(m, "alpha").Float(), width: value(layout, "width").Float(), height: value(layout, "height").Float(), a: 1, d: 1}
			// Explicit positive alpha avoids absent/zero scalar differences between
			// players. Hidden/zero-alpha layers are outside this version's profile.
			if !finite(f.alpha) || f.alpha < 0.01 || f.alpha > 1 || !finite(f.width) || !finite(f.height) || f.width <= 0 || f.height <= 0 || f.width > 2*w || f.height > 2*h || value(layout, "x").Float() != 0 || value(layout, "y").Float() != 0 {
				return bad()
			}
			fd := m.Descriptor().Fields().ByName("transform")
			if m.Has(fd) {
				t := value(m, "transform").Message()
				f.a = value(t, "a").Float()
				f.b = value(t, "b").Float()
				f.c = value(t, "c").Float()
				f.d = value(t, "d").Float()
				f.tx = value(t, "tx").Float()
				f.ty = value(t, "ty").Float()
			}
			for _, n := range []float64{f.a, f.b, f.c, f.d} {
				if !finite(n) || math.Abs(n) > 8 {
					return bad()
				}
			}
			if !finite(f.tx) || !finite(f.ty) || math.Abs(f.tx) > 2*w || math.Abs(f.ty) > 2*h || math.Abs(f.a*f.d-f.b*f.c) < 0.0001 {
				return bad()
			}
			if overlay && (f.width != w || f.height != h || f.a != 1 || f.d != 1 || f.b != 0 || f.c != 0 || f.tx != 0 || f.ty != 0) {
				return bad()
			}
			rawBounds := f.rawBounds()
			if rawBounds.Dx() > 2048 || rawBounds.Dy() > 2048 {
				return bad()
			}
			rawWork[j] += int64(rawBounds.Dx()) * int64(rawBounds.Dy())
			if rawWork[j] > 4_000_000 {
				return bad()
			}
			bounds := f.bounds(result.Width, result.Height)
			work[j] += float64(bounds.Dx() * bounds.Dy())
			if work[j] > 2_000_000 {
				return bad()
			}
			// Alpha capability across all accepted frames, not a claim of
			// transparent compositor coverage in every frame.
			if f.alpha < 1 || f.width != w || f.height != h || f.a != 1 || f.d != 1 || f.b != 0 || f.c != 0 || f.tx != 0 || f.ty != 0 {
				result.Transparent = true
			}
			l.frames[j] = f
		}
		layers = append(layers, l)
	}
	if len(used) != len(decoded) {
		return bad()
	}
	preview := render(layers, decoded, 0, result.Width, result.Height)
	visible, _, transparent := alphaCounts(preview)
	if visible == 0 {
		return bad()
	}
	result.Transparent = result.Transparent || transparent > 0
	if overlay {
		// One identity-fit bitmap for all frames: source transparency is preserved
		// for every positive frame opacity, without rendering an unbounded movie.
		base := layers[0]
		base.frames = []frame{{alpha: 1, width: w, height: h, a: 1, d: 1}}
		_, holes, _ := alphaCounts(render([]layer{base}, decoded, 0, result.Width, result.Height))
		if holes*100 < result.Width*result.Height {
			return bad()
		}
		result.Overlay = true
	}
	previewBytes := &boundedBuffer{max: 4 << 20}
	if png.Encode(previewBytes, thumbnail(preview)) != nil {
		return bad()
	}
	result.Preview = previewBytes.Bytes()
	if proto.Size(movie) > MaxInflated {
		return bad()
	}
	canonical, e := (proto.MarshalOptions{Deterministic: true}).Marshal(movie)
	if e != nil || len(canonical) > MaxInflated {
		return bad()
	}
	compressed := &boundedBuffer{max: MaxCompressed}
	writer := zlib.NewWriter(compressed)
	_, e = writer.Write(canonical)
	endErr := writer.Close()
	if e != nil || endErr != nil {
		return bad()
	}
	result.Main = compressed.Bytes()
	return result, nil
}
