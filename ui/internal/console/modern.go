package console

import (
	"image"
	"image/color"

	"github.com/nebuloss/bourdon/ui/internal/paint"
	"github.com/nebuloss/bourdon/ui/internal/scene"
	"github.com/nebuloss/bourdon/ui/internal/theme"
)

// The modern style: the panel's elements where the organ puts them, drawn
// flat at screen resolution instead of from the organ's pictures. Drawstops
// are discs coloured by what they are when drawn, pistons rounded buttons,
// manuals plain keys, swell pedals bars; wood and decorations are left out.

var (
	modernBackground, plateColour, knobColour, knobRingColour, knobTextColour color.RGBA
	deskTop, deskBottom, shadowColour                                         color.RGBA
	pistonColour, pistonRingColour, pistonTextColour                          color.RGBA
	labelColour, naturalColour, sharpColour, keyDownColour, sharpDownColour   color.RGBA
	trackColour, accentColour                                                 color.RGBA
	// drawn drawstops: a colour per kind of control, and the text on it
	engagedColours map[string][2]color.RGBA
	engagedDefault [2]color.RGBA
)

// ApplyScheme sets the colours of the modern style.
func ApplyScheme(sc theme.Scheme) {
	modernBackground = sc.DeskBackground
	deskTop, deskBottom, shadowColour = sc.DeskTop, sc.DeskBottom, sc.Shadow
	plateColour = sc.SurfaceContainerLowest
	// stops not drawn: tinted, so the console has colour at rest
	knobColour = sc.Knob
	knobRingColour = sc.KnobRing
	knobTextColour = sc.OnKnob
	pistonColour = sc.Piston
	pistonRingColour = sc.KnobRing
	pistonTextColour = sc.OnKnob
	labelColour = sc.OnSurfaceVariant
	naturalColour = sc.Natural
	sharpColour = sc.Sharp
	keyDownColour = sc.NaturalPressed
	sharpDownColour = sc.PrimaryContainer
	trackColour = sc.SurfaceContainerLowest
	accentColour = sc.Primary
	engagedColours = map[string][2]color.RGBA{
		"Stop":              {sc.Engaged, sc.OnEngaged},
		"Coupler":           {sc.EngagedCoupler, sc.OnEngaged},
		"DivisionalCoupler": {sc.EngagedCoupler, sc.OnEngaged},
		"Tremulant":         {sc.EngagedTremulant, sc.OnEngaged},
		"Switch":            {sc.Engaged, sc.OnEngaged}, // the demo's stops are switches
	}
	engagedDefault = [2]color.RGBA{sc.Engaged, sc.OnEngaged}
}

func init() { ApplyScheme(theme.New("")) }

// toScreen is a panel rect on the screen.
func (v *View) toScreen(r image.Rectangle) image.Rectangle {
	return image.Rect(
		v.dst.Min.X+int(float64(r.Min.X)*v.scale), v.dst.Min.Y+int(float64(r.Min.Y)*v.scale),
		v.dst.Min.X+int(float64(r.Max.X)*v.scale+0.999), v.dst.Min.Y+int(float64(r.Max.Y)*v.scale+0.999))
}

func rectOf(r scene.Rect) image.Rectangle { return image.Rect(r.X(), r.Y(), r.X()+r.W(), r.Y()+r.H()) }

// drawModern redraws a screen area from the elements under it.
func (v *View) drawModern(clip image.Rectangle) {
	if v.screen == nil {
		return
	}
	clip = clip.Intersect(v.screen.Rect)
	if clip.Empty() {
		return
	}
	paint.Fill(v.screen, clip, clip, modernBackground)
	// the desk: the panel with a margin, lit from above
	m := max(v.dst.Dx(), v.dst.Dy()) / 60
	paint.RoundGradient(v.screen, clip, v.dst.Inset(-m), m*2, deskTop, deskBottom)
	for i := range v.p.Elements {
		e := &v.p.Elements[i]
		if !v.modernBounds(e).Overlaps(clip) {
			continue
		}
		switch e.Kind {
		case "button":
			v.modernButton(clip, e)
		case "label":
			v.modernLabel(clip, e)
		case "enclosure":
			v.modernEnclosure(clip, e)
		case "manual":
			v.modernManual(clip, e)
		}
	}
	v.Invalidate(clip)
}

// modernBounds is the screen area an element draws on in the modern style.
func (v *View) modernBounds(e *scene.Element) image.Rectangle {
	b := rectOf(e.Rect)
	if e.Text != nil {
		b = b.Union(rectOf(e.Text.Rect))
	}
	if e.Kind == "manual" {
		for _, k := range e.Keys {
			b = b.Union(rectOf(k.Rect))
		}
	}
	return v.toScreen(b).Inset(-4)
}

func elementText(e *scene.Element) string {
	if e.Text == nil || e.Text.BreakWidth == 0 {
		return ""
	}
	return e.Text.Text
}

func (v *View) modernButton(clip image.Rectangle, e *scene.Element) {
	r := v.toScreen(rectOf(e.Rect))
	isOn := e.ButtonState.IsEngaged != e.ButtonState.IsDisplayInverted
	fill, textColour := color.RGBA(knobColour), color.RGBA(knobTextColour)
	if isOn {
		pair, ok := engagedColours[e.Control.Type]
		if !ok || e.IsPiston {
			pair = engagedDefault
		}
		fill, textColour = pair[0], pair[1]
	}
	text := elementText(e)
	if e.IsPiston {
		if !isOn {
			fill, textColour = pistonColour, pistonTextColour
		}
		b := r.Inset(max(1, min(r.Dx(), r.Dy())/12))
		radius := b.Dy() / 3
		if !isOn {
			shadow := color.NRGBA{shadowColour.R, shadowColour.G, shadowColour.B, 0x70}
			paint.Round(v.screen, clip, b.Add(image.Pt(0, max(1, b.Dy()/12))), radius, shadow)
			paint.Round(v.screen, clip, b, radius, pistonRingColour)
			b = b.Inset(max(1, b.Dy()/24))
			radius = b.Dy() / 3
		}
		paint.Round(v.screen, clip, b, radius, fill)
		if text != "" {
			f, lines := paint.FitBoldLines(text, b.Dx()*85/100, b.Dy()*85/100, b.Dy()*48/100, 7)
			paint.Lines(v.screen, clip, b, f, lines, textColour)
		}
		return
	}
	d := min(r.Dx(), r.Dy()) * 96 / 100
	c := paint.Circle(image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2), d)
	if isOn {
		// a soft halo: the stop is drawn
		halo := color.NRGBA{fill.R, fill.G, fill.B, 0x60}
		paint.Round(v.screen, clip, c.Inset(-max(2, d/20)), d, halo)
		paint.Round(v.screen, clip, c, d/2, fill)
	} else {
		// a knob at rest stands out of the desk: a soft shadow under it
		shadow := color.NRGBA{shadowColour.R, shadowColour.G, shadowColour.B, 0x70}
		paint.Round(v.screen, clip, c.Add(image.Pt(0, max(1, d/24))), d/2, shadow)
		paint.Round(v.screen, clip, c, d/2, knobRingColour)
		paint.Round(v.screen, clip, c.Inset(max(1, d/22)), d/2, fill)
	}
	if text != "" {
		// the same size on every knob, smaller only for a long name
		f, lines := knobLines(text, d, v.knobTextPx)
		paint.Lines(v.screen, clip, c, f, lines, textColour)
	}
}

func (v *View) modernLabel(clip image.Rectangle, e *scene.Element) {
	text := elementText(e)
	if text == "" {
		return
	}
	r := v.toScreen(rectOf(e.Text.Rect))
	f, lines := paint.FitLines(text, r.Dx(), r.Dy(), max(8, r.Dy()*45/100), 6)
	paint.Lines(v.screen, clip, r, f, lines, labelColour)
}

func (v *View) modernEnclosure(clip image.Rectangle, e *scene.Element) {
	r := v.toScreen(rectOf(e.Rect))
	text := elementText(e)
	textH := 0
	if text != "" {
		textH = r.Dy() / 5
	}
	w := max(6, min(r.Dx()*40/100, r.Dy()/4))
	track := image.Rect((r.Min.X+r.Max.X)/2-w/2, r.Min.Y+w/2, (r.Min.X+r.Max.X)/2-w/2+w, r.Max.Y-textH-w/2)
	paint.Round(v.screen, clip, track, w/2, trackColour)
	st := e.EnclosureState
	if st.MaxValue > 0 && track.Dy() > w {
		h := w + (track.Dy()-w)*st.Value/st.MaxValue
		paint.Round(v.screen, clip, image.Rect(track.Min.X, track.Max.Y-h, track.Max.X, track.Max.Y), w/2, accentColour)
	}
	if text != "" {
		tr := image.Rect(r.Min.X-r.Dx()/4, r.Max.Y-textH, r.Max.X+r.Dx()/4, r.Max.Y)
		f, lines := paint.FitLines(text, tr.Dx(), tr.Dy(), tr.Dy()*80/100, 6)
		paint.Lines(v.screen, clip, tr, f, lines, labelColour)
	}
}

func (v *View) modernManual(clip image.Rectangle, e *scene.Element) {
	var keys image.Rectangle
	for _, k := range e.Keys {
		keys = keys.Union(v.toScreen(rectOf(k.Rect)))
	}
	if keys.Empty() {
		return
	}
	pad := max(2, keys.Dy()/14)
	paint.Round(v.screen, clip, keys.Inset(-pad), pad*2, plateColour)
	for _, isSharp := range []bool{false, true} {
		for _, k := range e.Keys {
			if k.IsSharp != isSharp {
				continue
			}
			r := v.toScreen(rectOf(k.Rect))
			gap := max(1, r.Dx()/14)
			r = image.Rect(r.Min.X+gap/2, r.Min.Y, r.Max.X-(gap+1)/2, r.Max.Y)
			c := naturalColour
			switch {
			case isSharp && k.IsDown:
				c = sharpDownColour
			case isSharp:
				c = sharpColour
			case k.IsDown:
				c = keyDownColour
			}
			// round at the front only
			radius := max(1, r.Dx()/4)
			paint.Round(v.screen, clip, r, radius, c)
			paint.Fill(v.screen, clip, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+radius), c)
		}
	}
}

// knobBox is the room for a name in a knob of diameter d: inside the
// circle, the ring and its margin.
func knobBox(d int) (w, h int) { return d * 84 / 100, d * 70 / 100 }

// knobLines fits a name in a knob at a share of its diameter, smaller when
// it does not fit; it never spills out.
func knobLines(text string, d int, share float64) (paint.Face, []string) {
	w, h := knobBox(d)
	return paint.FitBoldLines(text, w, h, max(6, int(float64(d)*share)), 5)
}

// commonKnobTextPx is the lettering size of the knobs: the largest at
// which every name fits, but not below a readable floor (the few longer
// names are then made smaller on their own).
func (v *View) commonKnobTextPx() float64 {
	const most, floor = 0.22, 0.185
	share := most
	for i := range v.p.Elements {
		e := &v.p.Elements[i]
		text := elementText(e)
		if e.Kind != "button" || e.IsPiston || text == "" {
			continue
		}
		r := v.toScreen(rectOf(e.Rect))
		d := min(r.Dx(), r.Dy()) * 96 / 100
		if d <= 0 {
			continue
		}
		f, _ := knobLines(text, d, most)
		share = min(share, float64(f.Px)/float64(d))
	}
	return max(floor, share)
}
