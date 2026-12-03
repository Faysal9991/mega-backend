package svga

import (
	"image"
	"image/color"
	"math"
)

func (f frame) rawBounds() image.Rectangle {
	xs := []float64{f.tx, f.a*f.width + f.tx, f.c*f.height + f.tx, f.a*f.width + f.c*f.height + f.tx}
	ys := []float64{f.ty, f.b*f.width + f.ty, f.d*f.height + f.ty, f.b*f.width + f.d*f.height + f.ty}
	loX, hiX, loY, hiY := xs[0], xs[0], ys[0], ys[0]
	for i := 1; i < 4; i++ {
		loX = math.Min(loX, xs[i])
		hiX = math.Max(hiX, xs[i])
		loY = math.Min(loY, ys[i])
		hiY = math.Max(hiY, ys[i])
	}
	return image.Rect(int(math.Floor(loX)), int(math.Floor(loY)), int(math.Ceil(hiX)), int(math.Ceil(hiY)))
}
func (f frame) bounds(w, h int) image.Rectangle {
	return f.rawBounds().Intersect(image.Rect(0, 0, w, h))
}

func render(layers []layer, images map[string]image.Image, index, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for _, l := range layers {
		f := l.frames[index]
		source := images[l.key]
		bounds := f.bounds(w, h)
		det := f.a*f.d - f.b*f.c
		opacity := int(f.alpha * 255)
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				dx, dy := float64(x)+0.5-f.tx, float64(y)+0.5-f.ty
				u, v := (f.d*dx-f.c*dy)/det, (-f.b*dx+f.a*dy)/det
				if u < 0 || v < 0 || u >= f.width || v >= f.height {
					continue
				}
				sx, sy := source.Bounds().Min.X+int(u/f.width*float64(source.Bounds().Dx())), source.Bounds().Min.Y+int(v/f.height*float64(source.Bounds().Dy()))
				s := color.NRGBAModel.Convert(source.At(sx, sy)).(color.NRGBA)
				d := out.NRGBAAt(x, y)
				sa, da := int(s.A)*opacity/255, int(d.A)
				alphaNumerator := sa*255 + da*(255-sa)
				if alphaNumerator == 0 {
					continue
				}
				a := (alphaNumerator + 127) / 255
				blend := func(sc, dc uint8) uint8 {
					return uint8((int(sc)*sa*255 + int(dc)*da*(255-sa) + alphaNumerator/2) / alphaNumerator)
				}
				out.SetNRGBA(x, y, color.NRGBA{R: blend(s.R, d.R), G: blend(s.G, d.G), B: blend(s.B, d.B), A: uint8(a)})
			}
		}
	}
	return out
}
func alphaCounts(img *image.NRGBA) (visible, clear, transparent int) {
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			a := img.NRGBAAt(x, y).A
			if a > 0 {
				visible++
			}
			if a <= 127 {
				clear++
			}
			if a < 255 {
				transparent++
			}
		}
	}
	return
}
func thumbnail(source *image.NRGBA) *image.NRGBA {
	w, h := source.Bounds().Dx(), source.Bounds().Dy()
	if w <= 256 && h <= 256 {
		return source
	}
	if w >= h {
		h = max(1, 256*h/w)
		w = 256
	} else {
		w = max(1, 256*w/h)
		h = 256
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.SetNRGBA(x, y, source.NRGBAAt(x*source.Bounds().Dx()/w, y*source.Bounds().Dy()/h))
		}
	}
	return out
}
func imageAlpha(img image.Image) bool {
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a < 65535 {
				return true
			}
		}
	}
	return false
}
