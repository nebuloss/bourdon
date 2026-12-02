package shell

import (
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/nebuloss/bourdon/ui/internal/paint"
	"github.com/nebuloss/bourdon/ui/internal/textmeasure"
)

// face is a font at a size, with its metrics.
type face struct {
	font.Face
	ascent, descent int
}

func (f face) height() int { return f.ascent + f.descent }

func newFace(px float64) face {
	tf, err := textmeasure.LoadFace(textmeasure.DefaultFace)
	if err != nil {
		panic(err)
	}
	parsed, err := opentype.Parse(tf.Data)
	if err != nil {
		panic(err)
	}
	f, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: px, DPI: 72,
		Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	}
	m := f.Metrics()
	return face{Face: f, ascent: m.Ascent.Ceil(), descent: m.Descent.Ceil()}
}

// align is where a text goes in its rect.
type align int

const (
	alignLeft align = iota
	alignCentre
	alignRight
)

// dst is the screen limited to the clip rect: nothing is drawn outside.
func (s *Shell) dst() *image.RGBA {
	return s.screen.SubImage(s.clip).(*image.RGBA)
}

func (s *Shell) fillClipped(r image.Rectangle, c color.Color) {
	draw.Draw(s.screen, r.Intersect(s.clip), image.NewUniform(c), image.Point{}, draw.Src)
}

func textWidth(f face, text string) int { return font.MeasureString(f, text).Ceil() }

// fitText shortens a text to a width, with an ellipsis.
func fitText(f face, text string, width int) string {
	if textWidth(f, text) <= width {
		return text
	}
	runes := []rune(text)
	for n := len(runes) - 1; n > 0; n-- {
		t := string(runes[:n]) + "\u2026"
		if textWidth(f, t) <= width {
			return t
		}
	}
	return ""
}

// text draws a text in a rect, vertically centred, shortened to fit.
func (s *Shell) text(f face, r image.Rectangle, text string, c color.Color, a align) {
	text = fitText(f, text, r.Dx())
	x := r.Min.X
	switch a {
	case alignCentre:
		x += (r.Dx() - textWidth(f, text)) / 2
	case alignRight:
		x = r.Max.X - textWidth(f, text)
	}
	y := r.Min.Y + (r.Dy()+f.ascent-f.descent)/2
	d := font.Drawer{Dst: s.dst(), Src: image.NewUniform(c), Face: f, Dot: fixed.P(x, y)}
	d.DrawString(text)
}

// round fills a rounded rect, anti-aliased; a radius of half the height
// makes a pill, of half a square a circle.
func (s *Shell) round(r image.Rectangle, radius int, c color.Color) {
	paint.Round(s.screen, s.clip, r, radius, c)
}

// outline draws a rounded rect with a border of width w.
func (s *Shell) outline(r image.Rectangle, radius, w int, border, inside color.Color) {
	s.round(r, radius, border)
	s.round(r.Inset(w), max(0, radius-w), inside)
}

func circle(centre image.Point, d int) image.Rectangle {
	return image.Rect(centre.X-d/2, centre.Y-d/2, centre.X-d/2+d, centre.Y-d/2+d)
}
