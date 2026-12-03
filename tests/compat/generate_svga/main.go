// Generates synthetic, license-free interoperability fixtures and server previews.
package main

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"fmt"
	"github.com/Faysal9991/mega-backend/internal/modules/delivery/svga"
	"google.golang.org/protobuf/encoding/protowire"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func b(dst []byte, n protowire.Number, v []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(dst, n, protowire.BytesType), v)
}
func f(dst []byte, n protowire.Number, v float32) []byte {
	return protowire.AppendFixed32(protowire.AppendTag(dst, n, protowire.Fixed32Type), math.Float32bits(v))
}
func i(dst []byte, n protowire.Number, v uint64) []byte {
	return protowire.AppendVarint(protowire.AppendTag(dst, n, protowire.VarintType), v)
}
func movie(kind string) []byte {
	var encoded bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 4; y < 12; y++ {
		for x := 4; x < 12; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	if e := png.Encode(&encoded, img); e != nil {
		panic(e)
	}
	params := i(i(f(f(nil, 1, 16), 2, 16), 3, 10), 4, 3)
	m := b(b(nil, 1, []byte("2.0")), 2, params)
	if kind == "white" {
		for index, alpha := range []uint8{128, 64} {
			key := fmt.Sprintf("white%d.png", index)
			imageData := image.NewNRGBA(image.Rect(0, 0, 16, 16))
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x++ {
					imageData.SetNRGBA(x, y, color.NRGBA{255, 255, 255, alpha})
				}
			}
			var out bytes.Buffer
			if e := png.Encode(&out, imageData); e != nil {
				panic(e)
			}
			m = b(m, 3, b(b(nil, 1, []byte(key)), 2, out.Bytes()))
			s := b(nil, 1, []byte(key))
			for range 3 {
				s = b(s, 2, b(f(nil, 1, 1), 2, f(f(nil, 3, 16), 4, 16)))
			}
			m = b(m, 4, s)
		}
	} else {
		key := "frame.png"
		m = b(m, 3, b(b(nil, 1, []byte(key)), 2, encoded.Bytes()))
		sprite := b(nil, 1, []byte(key))
		for frame, alpha := range []float32{1, 0.5, 1} {
			layout := f(f(nil, 3, 16), 4, 16)
			item := b(f(nil, 1, alpha), 2, layout)
			if kind == "vehicle" {
				item = b(item, 3, f(f(f(nil, 1, 1), 4, 1), 5, float32(frame*2)))
			}
			sprite = b(sprite, 2, item)
		}
		m = b(m, 4, sprite)
	}
	var raw bytes.Buffer
	w := zlib.NewWriter(&raw)
	if _, e := w.Write(m); e != nil {
		panic(e)
	}
	if e := w.Close(); e != nil {
		panic(e)
	}
	return raw.Bytes()
}
func main() {
	if len(os.Args) != 2 {
		panic("fixture output directory required")
	}
	dir := os.Args[1]
	if e := os.MkdirAll(dir, 0755); e != nil {
		panic(e)
	}
	metadata := map[string]any{}
	for _, name := range []string{"overlay", "vehicle", "white"} {
		result, e := svga.Validate(movie(name), name == "overlay")
		if e != nil {
			panic(e)
		}
		for suffix, data := range map[string][]byte{".svga": result.Main, ".png": result.Preview} {
			if e = os.WriteFile(filepath.Join(dir, name+suffix), data, 0644); e != nil {
				panic(e)
			}
		}
		metadata[name] = map[string]any{"profile": svga.Profile, "frames": result.Frames, "fps": result.FPS, "width": result.Width, "height": result.Height, "overlay": result.Overlay}
	}
	data, e := json.MarshalIndent(metadata, "", "  ")
	if e != nil {
		panic(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "metadata.json"), append(data, '\n'), 0644); e != nil {
		panic(e)
	}
}
