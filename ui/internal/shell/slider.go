package shell

import (
	"image"
	"image/color"

	"github.com/nebuloss/bourdon/ui/internal/console"
)

// sliderTrack is a slider drawn on the screen: the finger on its track
// sets a value between lo and hi.
type sliderTrack struct {
	r      image.Rectangle // the track
	lo, hi int
	set    func(int)
}

func (t sliderTrack) valueAt(x int) int {
	if t.r.Dx() <= 0 {
		return t.lo
	}
	f := float64(x-t.r.Min.X) / float64(t.r.Dx())
	return t.lo + int(max(0, min(1, f))*float64(t.hi-t.lo)+0.5)
}

// slider draws − [track] + and the value at the right of r. value is shown
// as text by format.
func (s *Shell) slider(r image.Rectangle, name string, value, lo, hi, step int, text func(int) string, set func(int)) {
	u := s.unit()
	if s.sv.dragging == name {
		value = s.sv.dragValue
	}
	cy := (r.Min.Y + r.Max.Y) / 2
	vw := u * 5 / 2
	d := u * 21 / 20
	valueR := image.Rect(r.Max.X-vw, r.Min.Y, r.Max.X, r.Max.Y)
	plusR := circle(image.Pt(valueR.Min.X-u/3-d/2, cy), d)
	minusR := circle(image.Pt(r.Max.X-u*12, cy), d)
	minusR = minusR.Add(image.Pt(max(0, r.Min.X-minusR.Min.X), 0))
	for _, b := range []struct {
		r    image.Rectangle
		name string
		text string
		v    int
	}{{minusR, name + "-", "\u2212", max(lo, value-step)}, {plusR, name + "+", "+", min(hi, value+step)}} {
		c := controlColour
		if s.isPressed(b.name) {
			c = controlPressed
		}
		s.round(b.r, d/2, c)
		s.text(s.titleFace, b.r, b.text, textColour, alignCentre)
		v := b.v
		s.addHit(b.name, b.r.Inset(-u/6), func() { set(v) })
	}
	thumb := u * 3 / 5
	track := image.Rect(minusR.Max.X+u/2+thumb/2, cy-u/10, plusR.Min.X-u/2-thumb/2, cy-u/10+u/5)
	s.round(track, track.Dy()/2, controlColour)
	t := sliderTrack{r: track, lo: lo, hi: hi, set: set}
	f := float64(max(lo, min(hi, value))-lo) / float64(max(1, hi-lo))
	x := track.Min.X + int(f*float64(track.Dx()))
	s.round(image.Rect(track.Min.X, track.Min.Y, x, track.Max.Y), track.Dy()/2, accentColour)
	th := circle(image.Pt(x, cy), thumb)
	if s.sv.dragging == name {
		s.round(th.Inset(-u/6), thumb, color.NRGBA{accentColour.R, accentColour.G, accentColour.B, 0x50})
	}
	s.round(th, thumb/2, accentColour)
	s.sv.sliders[name] = t
	// the whole track takes the finger, not just the thumb
	s.addHit(name, image.Rect(track.Min.X-thumb, r.Min.Y, track.Max.X+thumb, r.Max.Y), nil)
	s.text(s.bodyFace, valueR, text(value), textColour, alignRight)
}

// slidePointer moves the slider under the finger; it tells whether the
// finger is on one.
func (s *Shell) slidePointer(kind console.PointerKind, x int) bool {
	name := s.sv.dragging
	if kind == console.Down {
		t, ok := s.sv.sliders[s.sv.pressed]
		if !ok {
			return false
		}
		name, s.sv.dragging = s.sv.pressed, s.sv.pressed
		s.sv.dragValue = t.valueAt(x) + 1 // unlike any: the first one is set
		s.isDragging = true
	}
	t, ok := s.sv.sliders[name]
	if name == "" || !ok {
		return false
	}
	if v := t.valueAt(x); v != s.sv.dragValue {
		s.sv.dragValue = v
		t.set(v)
	}
	if kind == console.Up {
		s.sv.dragging = ""
	}
	s.drawMenu()
	return true
}
