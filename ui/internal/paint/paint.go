// Package paint draws the console's flat shapes and texts on RGBA images:
// anti-aliased rounded rects and circles, and texts fitted to a width.
package paint

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/nebuloss/bourdon/ui/internal/textmeasure"
)

// Round fills a rounded rect, anti-aliased, inside clip; a radius of half
// the height makes a pill, of half a square a circle.
func Round(dst *image.RGBA, clip, r image.Rectangle, radius int, c color.Color) {
	clip = clip.Intersect(r).Intersect(dst.Rect)
	if clip.Empty() {
		return
	}
	draw.DrawMask(dst, clip, image.NewUniform(c), image.Point{}, roundMask(r, radius), clip.Min.Sub(r.Min), draw.Over)
}

// roundMask is the coverage of a rounded rect, at the origin.
func roundMask(r image.Rectangle, radius int) *image.Alpha {
	w, h := float32(r.Dx()), float32(r.Dy())
	rad := float32(max(0, min(radius, r.Dx()/2, r.Dy()/2)))
	k := rad * 0.4477 // a quarter circle as a cubic: 1 - 0.5523
	z := vector.NewRasterizer(r.Dx(), r.Dy())
	z.MoveTo(rad, 0)
	z.LineTo(w-rad, 0)
	z.CubeTo(w-k, 0, w, k, w, rad)
	z.LineTo(w, h-rad)
	z.CubeTo(w, h-k, w-k, h, w-rad, h)
	z.LineTo(rad, h)
	z.CubeTo(k, h, 0, h-k, 0, h-rad)
	z.LineTo(0, rad)
	z.CubeTo(0, k, k, 0, rad, 0)
	z.ClosePath()
	mask := image.NewAlpha(image.Rect(0, 0, r.Dx(), r.Dy()))
	z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	return mask
}

// Circle is the square of a circle around a centre.
func Circle(centre image.Point, d int) image.Rectangle {
	return image.Rect(centre.X-d/2, centre.Y-d/2, centre.X-d/2+d, centre.Y-d/2+d)
}

// Fill fills a rect inside clip.
func Fill(dst *image.RGBA, clip, r image.Rectangle, c color.Color) {
	draw.Draw(dst, r.Intersect(clip), image.NewUniform(c), image.Point{}, draw.Src)
}

// Face is a font at a pixel size, with its metrics.
type Face struct {
	font.Face
	Ascent, Descent int
	Px              int // the size asked for
}

func (f Face) Height() int { return f.Ascent + f.Descent }

var (
	facesLock sync.Mutex
	parsed    = map[bool]*sfnt.Font{}
	faces     = map[[2]int]Face{}
)

// NewFace is the console's font at a size in pixels (cached).
func NewFace(px int) Face { return newFace(px, false) }

// NewBoldFace is its bold.
func NewBoldFace(px int) Face { return newFace(px, true) }

func newFace(px int, isBold bool) Face {
	facesLock.Lock()
	defer facesLock.Unlock()
	px = max(px, 4)
	key := [2]int{px, 0}
	if isBold {
		key[1] = 1
	}
	if f, ok := faces[key]; ok {
		return f
	}
	if parsed[isBold] == nil {
		family := textmeasure.DefaultFace
		if isBold {
			family += ":bold"
		}
		tf, err := textmeasure.LoadFace(family)
		if err != nil {
			panic(err)
		}
		p, err := opentype.Parse(tf.Data)
		if err != nil {
			panic(err)
		}
		parsed[isBold] = p
	}
	f, err := opentype.NewFace(parsed[isBold], &opentype.FaceOptions{Size: float64(px), DPI: 72,
		Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	}
	m := f.Metrics()
	face := Face{Face: f, Ascent: m.Ascent.Ceil(), Descent: m.Descent.Ceil(), Px: px}
	faces[key] = face
	return face
}

// Width is the advance of a text.
func Width(f Face, text string) int { return font.MeasureString(f, text).Ceil() }

// Wrap breaks a text into lines no wider than width, at spaces and at the
// line breaks it has; a word wider than width stays whole.
func Wrap(f Face, text string, width int) []string {
	var lines []string
	for _, para := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			switch {
			case line == "":
				line = word
			case Width(f, line+" "+word) <= width:
				line += " " + word
			default:
				lines = append(lines, line)
				line = word
			}
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// FitLines picks the largest size from maxPx down whose wrapped lines fit
// a box, and gives the face and lines.
func FitLines(text string, width, height, maxPx, minPx int) (Face, []string) {
	return fitLines(text, width, height, maxPx, minPx, false)
}

// FitBoldLines is FitLines in bold.
func FitBoldLines(text string, width, height, maxPx, minPx int) (Face, []string) {
	return fitLines(text, width, height, maxPx, minPx, true)
}

func fitLines(text string, width, height, maxPx, minPx int, isBold bool) (Face, []string) {
	for px := maxPx; ; px-- {
		f := newFace(px, isBold)
		lines := Wrap(f, text, width)
		fits := len(lines)*f.Height() <= height
		for _, l := range lines {
			fits = fits && Width(f, l) <= width
		}
		if fits || px <= minPx {
			return f, lines
		}
	}
}

// Lines draws lines centred in a rect, inside clip.
func Lines(dst *image.RGBA, clip, r image.Rectangle, f Face, lines []string, c color.Color) {
	sub := dst.SubImage(clip).(*image.RGBA)
	y := r.Min.Y + (r.Dy()-len(lines)*f.Height())/2 + f.Ascent
	for _, l := range lines {
		x := r.Min.X + (r.Dx()-Width(f, l))/2
		d := font.Drawer{Dst: sub, Src: image.NewUniform(c), Face: f, Dot: fixed.P(x, y)}
		d.DrawString(l)
		y += f.Height()
	}
}

// gradient is a vertical gradient from top to bottom over a rect.
type gradient struct {
	r           image.Rectangle
	top, bottom color.RGBA
}

func (g gradient) ColorModel() color.Model { return color.RGBAModel }
func (g gradient) Bounds() image.Rectangle { return image.Rect(-1e9, -1e9, 1e9, 1e9) }
func (g gradient) At(x, y int) color.Color {
	t := 0.0
	if g.r.Dy() > 1 {
		t = max(0, min(1, float64(y-g.r.Min.Y)/float64(g.r.Dy()-1)))
	}
	m := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
	return color.RGBA{m(g.top.R, g.bottom.R), m(g.top.G, g.bottom.G), m(g.top.B, g.bottom.B), 0xff}
}

// RoundGradient fills a rounded rect with a vertical gradient, inside clip.
func RoundGradient(dst *image.RGBA, clip, r image.Rectangle, radius int, top, bottom color.RGBA) {
	clip = clip.Intersect(r).Intersect(dst.Rect)
	if clip.Empty() {
		return
	}
	mask := roundMask(r, radius)
	draw.DrawMask(dst, clip, gradient{r, top, bottom}, clip.Min, mask, clip.Min.Sub(r.Min), draw.Over)
}
