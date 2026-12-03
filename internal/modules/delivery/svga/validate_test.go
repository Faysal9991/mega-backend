package svga

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

func set(m protoreflect.Message, k protoreflect.Name, v protoreflect.Value) {
	m.Set(m.Descriptor().Fields().ByName(k), v)
}
func child(name protoreflect.Name) *dynamicpb.Message {
	return dynamicpb.NewMessage(movieSchema.ParentFile().Messages().ByName(name))
}
func compress(t testing.TB, b []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zlib.NewWriter(&out)
	if _, e := w.Write(b); e != nil {
		t.Fatal(e)
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	return out.Bytes()
}
func fixture(t testing.TB) *dynamicpb.Message {
	t.Helper()
	m := dynamicpb.NewMessage(movieSchema)
	set(m, "version", protoreflect.ValueOfString("2.0"))
	p := child("Params")
	set(p, "width", protoreflect.ValueOfFloat32(16))
	set(p, "height", protoreflect.ValueOfFloat32(16))
	set(p, "frames", protoreflect.ValueOfInt32(3))
	set(p, "fps", protoreflect.ValueOfInt32(10))
	set(m, "params", protoreflect.ValueOfMessage(p))
	im := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	im.SetNRGBA(4, 4, color.NRGBA{R: 255, A: 255})
	var data bytes.Buffer
	if e := png.Encode(&data, im); e != nil {
		t.Fatal(e)
	}
	m.Mutable(m.Descriptor().Fields().ByName("images")).Map().Set(protoreflect.ValueOfString("frame.png").MapKey(), protoreflect.ValueOfBytes(data.Bytes()))
	s := child("Sprite")
	set(s, "image_key", protoreflect.ValueOfString("frame.png"))
	fs := s.Mutable(s.Descriptor().Fields().ByName("frames")).List()
	for _, a := range []float32{1, 0.5, 1} {
		f := child("Frame")
		set(f, "alpha", protoreflect.ValueOfFloat32(a))
		l := child("Layout")
		set(l, "width", protoreflect.ValueOfFloat32(16))
		set(l, "height", protoreflect.ValueOfFloat32(16))
		set(f, "layout", protoreflect.ValueOfMessage(l))
		fs.Append(protoreflect.ValueOfMessage(f))
	}
	m.Mutable(m.Descriptor().Fields().ByName("sprites")).List().Append(protoreflect.ValueOfMessage(s))
	return m
}
func encode(t testing.TB, m proto.Message) []byte {
	t.Helper()
	b, e := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	return compress(t, b)
}
func TestBitmapProfileAndCanonicalAnimation(t *testing.T) {
	m := fixture(t)
	result, e := Validate(encode(t, m), true)
	if e != nil || result.Frames != 3 || result.FPS != 10 || result.DurationMS != 300 || !result.Overlay || !result.Transparent {
		t.Fatal("validated animation metadata", e)
	}
	if _, e = Validate(result.Main, true); e != nil {
		t.Fatal("canonical format cannot roundtrip", e)
	}
	p, e := png.Decode(bytes.NewReader(result.Preview))
	if e != nil || color.NRGBAModel.Convert(p.At(4, 4)).(color.NRGBA).A != 255 {
		t.Fatal("static preview", e)
	}
	if bytes.Equal(result.Main, result.Preview) {
		t.Fatal("animation flattened")
	}
}
func TestRejectUnsupportedCorruptionAndBudgets(t *testing.T) {
	for _, mutate := range []func(*dynamicpb.Message){
		func(m *dynamicpb.Message) { set(m, "version", protoreflect.ValueOfString("1.0")) },
		func(m *dynamicpb.Message) {
			set(value(m, "params").Message(), "width", protoreflect.ValueOfFloat32(float32(math.NaN())))
		},
		func(m *dynamicpb.Message) {
			set(value(m, "params").Message(), "width", protoreflect.ValueOfFloat32(4096))
		},
		func(m *dynamicpb.Message) {
			set(value(m, "params").Message(), "frames", protoreflect.ValueOfInt32(301))
		},
		func(m *dynamicpb.Message) { set(value(m, "params").Message(), "fps", protoreflect.ValueOfInt32(60)) },
		func(m *dynamicpb.Message) {
			m.SetUnknown(protowire.AppendBytes(protowire.AppendTag(nil, 5, protowire.BytesType), []byte("audio")))
		},
		func(m *dynamicpb.Message) {
			s := value(m, "sprites").List().Get(0).Message()
			f := value(s, "frames").List().Get(0).Message()
			f.SetUnknown(protowire.AppendBytes(protowire.AppendTag(nil, 4, protowire.BytesType), []byte("M0 0")))
		},
		func(m *dynamicpb.Message) {
			images := m.Mutable(m.Descriptor().Fields().ByName("images")).Map()
			v := images.Get(protoreflect.ValueOfString("frame.png").MapKey())
			images.Clear(protoreflect.ValueOfString("frame.png").MapKey())
			images.Set(protoreflect.ValueOfString("../frame.png").MapKey(), v)
		},
		func(m *dynamicpb.Message) {
			images := m.Mutable(m.Descriptor().Fields().ByName("images")).Map()
			images.Set(protoreflect.ValueOfString("frame.png").MapKey(), protoreflect.ValueOfBytes([]byte("https://remote/image.png")))
		},
	} {
		m := fixture(t)
		mutate(m)
		if _, e := Validate(encode(t, m), true); e == nil {
			t.Fatal("unsupported SVGA accepted")
		}
	}
	valid := encode(t, fixture(t))
	for _, b := range [][]byte{[]byte("<svg/>"), valid[:len(valid)-2], append(bytes.Clone(valid), 1), compress(t, bytes.Repeat([]byte{'x'}, MaxInflated+1)), bytes.Repeat([]byte{'x'}, MaxCompressed+1)} {
		if _, e := Validate(b, false); e == nil {
			t.Fatal("corrupt/oversized stream accepted")
		}
	}
	// Duplicate singular wire fields are rejected before the maintained decoder.
	raw, e := proto.Marshal(fixture(t))
	if e != nil {
		t.Fatal(e)
	}
	raw = protowire.AppendBytes(protowire.AppendTag(raw, 1, protowire.BytesType), []byte("2.0"))
	if _, e = Validate(compress(t, raw), false); e == nil {
		t.Fatal("ambiguous duplicate field accepted")
	}
}
func FuzzBitmapProfile(f *testing.F) {
	f.Add(encode(f, fixture(f)))
	f.Add([]byte{0x78, 0x9c, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > MaxCompressed {
			return
		}
		_, _ = Validate(b, true)
	})
}

func TestTranslucentWhiteLayersDoNotWrap(t *testing.T) {
	lower, upper := image.NewNRGBA(image.Rect(0, 0, 1, 1)), image.NewNRGBA(image.Rect(0, 0, 1, 1))
	lower.SetNRGBA(0, 0, color.NRGBA{255, 255, 255, 128})
	upper.SetNRGBA(0, 0, color.NRGBA{255, 255, 255, 64})
	f := frame{alpha: 1, width: 1, height: 1, a: 1, d: 1}
	out := render([]layer{{key: "lower", frames: []frame{f}}, {key: "upper", frames: []frame{f}}}, map[string]image.Image{"lower": lower, "upper": upper}, 0, 1, 1).NRGBAAt(0, 0)
	if out.R != 255 || out.G != 255 || out.B != 255 || out.A < 159 || out.A > 160 {
		t.Fatal("source-over channel overflow", out)
	}
}

func TestProfileResourceAndSemanticBoundaries(t *testing.T) {
	for name, mutate := range map[string]func(*dynamicpb.Message){
		"missing params": func(m *dynamicpb.Message) { m.Clear(m.Descriptor().Fields().ByName("params")) },
		"missing alpha":  func(m *dynamicpb.Message) { firstFrame(m).Clear(firstFrame(m).Descriptor().Fields().ByName("alpha")) },
		"31 seconds": func(m *dynamicpb.Message) {
			set(value(m, "params").Message(), "fps", protoreflect.ValueOfInt32(1))
			set(value(m, "params").Message(), "frames", protoreflect.ValueOfInt32(31))
			fs := value(value(m, "sprites").List().Get(0).Message(), "frames").List()
			for fs.Len() < 31 {
				fs.Append(protoreflect.ValueOfMessage(proto.Clone(fs.Get(0).Message().Interface()).ProtoReflect()))
			}
		},
		"17 sprites": func(m *dynamicpb.Message) {
			list := m.Mutable(m.Descriptor().Fields().ByName("sprites")).List()
			for list.Len() < 17 {
				list.Append(protoreflect.ValueOfMessage(proto.Clone(list.Get(0).Message().Interface()).ProtoReflect()))
			}
		},
		"33 images": func(m *dynamicpb.Message) {
			images := m.Mutable(m.Descriptor().Fields().ByName("images")).Map()
			b := images.Get(protoreflect.ValueOfString("frame.png").MapKey()).Bytes()
			for i := 0; i < 33; i++ {
				images.Set(protoreflect.ValueOfString(fmt.Sprintf("extra%d.png", i)).MapKey(), protoreflect.ValueOfBytes(b))
			}
		},
		"aggregate decoded pixels": func(m *dynamicpb.Message) {
			var b bytes.Buffer
			im := image.NewNRGBA(image.Rect(0, 0, 2048, 2048))
			for i := 3; i < len(im.Pix); i += 4 {
				im.Pix[i] = 255
			}
			if e := png.Encode(&b, im); e != nil {
				t.Fatal(e)
			}
			images := m.Mutable(m.Descriptor().Fields().ByName("images")).Map()
			for _, key := range []string{"frame.png", "extra.png"} {
				images.Set(protoreflect.ValueOfString(key).MapKey(), protoreflect.ValueOfBytes(b.Bytes()))
			}
			list := value(m, "sprites").List()
			extra := proto.Clone(list.Get(0).Message().Interface()).ProtoReflect()
			set(extra, "image_key", protoreflect.ValueOfString("extra.png"))
			list.Append(protoreflect.ValueOfMessage(extra))
		},
		"degenerate affine": func(m *dynamicpb.Message) {
			set(firstFrame(m), "transform", protoreflect.ValueOfMessage(child("Transform")))
		},
		"nonfinite affine": func(m *dynamicpb.Message) {
			tr := child("Transform")
			set(tr, "a", protoreflect.ValueOfFloat32(float32(math.Inf(1))))
			set(firstFrame(m), "transform", protoreflect.ValueOfMessage(tr))
		},
		"raw drawing budget": func(m *dynamicpb.Message) {
			tr := child("Transform")
			set(tr, "a", protoreflect.ValueOfFloat32(8))
			set(tr, "d", protoreflect.ValueOfFloat32(8))
			set(firstFrame(m), "transform", protoreflect.ValueOfMessage(tr))
			set(value(m, "params").Message(), "width", protoreflect.ValueOfFloat32(1000))
			set(value(m, "params").Message(), "height", protoreflect.ValueOfFloat32(1000))
			l := value(firstFrame(m), "layout").Message()
			set(l, "width", protoreflect.ValueOfFloat32(2000))
			set(l, "height", protoreflect.ValueOfFloat32(2000))
		},
		"clipped drawing budget": func(m *dynamicpb.Message) {
			set(value(m, "params").Message(), "width", protoreflect.ValueOfFloat32(1000))
			set(value(m, "params").Message(), "height", protoreflect.ValueOfFloat32(1000))
			sprites := value(m, "sprites").List()
			fs := value(sprites.Get(0).Message(), "frames").List()
			for i := 0; i < fs.Len(); i++ {
				layout := value(fs.Get(i).Message(), "layout").Message()
				set(layout, "width", protoreflect.ValueOfFloat32(1000))
				set(layout, "height", protoreflect.ValueOfFloat32(1000))
			}
			for sprites.Len() < 3 {
				sprites.Append(protoreflect.ValueOfMessage(proto.Clone(sprites.Get(0).Message().Interface()).ProtoReflect()))
			}
		},
		"4097 frame messages": func(m *dynamicpb.Message) {
			set(value(m, "params").Message(), "frames", protoreflect.ValueOfInt32(300))
			sprites := m.Mutable(m.Descriptor().Fields().ByName("sprites")).List()
			fs := sprites.Get(0).Message().Mutable(sprites.Get(0).Message().Descriptor().Fields().ByName("frames")).List()
			for fs.Len() < 300 {
				fs.Append(protoreflect.ValueOfMessage(proto.Clone(fs.Get(0).Message().Interface()).ProtoReflect()))
			}
			for sprites.Len() < 14 {
				sprites.Append(protoreflect.ValueOfMessage(proto.Clone(sprites.Get(0).Message().Interface()).ProtoReflect()))
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := fixture(t)
			mutate(m)
			if _, e := Validate(encode(t, m), false); e == nil {
				t.Fatal("out-of-profile movie accepted")
			}
		})
	}
	for _, alpha := range []uint8{255, 254} {
		m := fixture(t)
		im := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		for i := 0; i < len(im.Pix); i += 4 {
			im.Pix[i] = 255
			im.Pix[i+3] = alpha
		}
		var b bytes.Buffer
		_ = png.Encode(&b, im)
		m.Mutable(m.Descriptor().Fields().ByName("images")).Map().Set(protoreflect.ValueOfString("frame.png").MapKey(), protoreflect.ValueOfBytes(b.Bytes()))
		if _, e := Validate(encode(t, m), true); e == nil {
			t.Fatal("opaque or nearly opaque overlay accepted")
		}
	}
	// Raw wire duplicates and overflowing int32s must be rejected before decoding.
	m := fixture(t)
	raw, _ := proto.Marshal(m)
	images := value(m, "images").Map()
	entry := protowire.AppendBytes(protowire.AppendTag(nil, 1, protowire.BytesType), []byte("frame.png"))
	entry = protowire.AppendBytes(protowire.AppendTag(entry, 2, protowire.BytesType), images.Get(protoreflect.ValueOfString("frame.png").MapKey()).Bytes())
	duplicate := protowire.AppendBytes(protowire.AppendTag(bytes.Clone(raw), 3, protowire.BytesType), entry)
	if _, e := Validate(compress(t, duplicate), false); e == nil {
		t.Fatal("duplicate map key accepted")
	}
	p := value(m, "params").Message()
	p.Clear(p.Descriptor().Fields().ByName("fps"))
	p.SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, 3, protowire.VarintType), 1<<32))
	overflow, err := proto.Marshal(m)
	if err != nil || (&wireBudget{}).check(overflow, movieSchema, 0) == nil {
		t.Fatal("int32 overflow passed wire preflight")
	}
	if _, e := Validate(encode(t, m), false); e == nil {
		t.Fatal("int32 wire overflow accepted")
	}
}

func firstFrame(m *dynamicpb.Message) protoreflect.Message {
	return value(value(m, "sprites").List().Get(0).Message(), "frames").List().Get(0).Message()
}
