// Package console shows one panel of a scene on a screen image and turns
// pointer input into actions on its elements.
//
// With the engine (Send set), pointer input goes to the engine in panel
// coordinates, GrandOrgue does the hit testing, and what changes comes
// back through UpdateElement. Without it, the view hit-tests like
// GrandOrgue (GOGUIPanel::HandleMousePress and the controls'
// HandleMousePress) and echoes actions locally: drawstops toggle, manual
// keys toggle (as a mouse click does in GrandOrgue), enclosures follow the
// mouse axis. Other buttons (generals, setter) only report their action.
package console

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"

	"github.com/nebuloss/bourdon/ui/internal/render"
	"github.com/nebuloss/bourdon/ui/internal/scene"
)

// View draws a panel scaled into a screen image.
type View struct {
	p        *scene.Panel
	r        *render.Renderer
	panelImg *image.RGBA
	screen   *image.RGBA
	// IsModern draws the panel flat (modern.go) instead of from the
	// organ's pictures; set it before Resize.
	IsModern bool
	// the lettering size of the knobs, as a share of their diameter
	knobTextPx float64
	// FixedScale, if not 0, replaces the fit-to-screen scale.
	FixedScale float64
	scale      float64
	dst        image.Rectangle // the scaled panel on the screen

	// Invalidate is told which screen rects changed.
	Invalidate func(image.Rectangle)
	// OnAction is told every local action (for the log).
	OnAction func(string)
	// Send, if set, receives the pointer input in panel coordinates
	// instead of the local hit testing.
	Send func(kind PointerKind, x, y int)

	// GOGUIMouseState: the element and index the pointer last acted on
	grabElement, grabIndex int
	isGrabbing             bool
	// GOGUIPanelWidget::m_PressedPoint: moves to the same point are skipped
	lastX, lastY int
}

// PointerKind is what the pointer does.
type PointerKind int

const (
	Down PointerKind = iota
	Move
	Up
)

func New(p *scene.Panel, r *render.Renderer) *View {
	return &View{p: p, r: r, Invalidate: func(image.Rectangle) {}, OnAction: func(string) {}}
}

// Resize lays the panel out on a new screen image and draws all of it. The
// image may be a sub-image: the panel is centred in its rect.
func (v *View) Resize(screen *image.RGBA) {
	v.screen = screen
	sw, sh := screen.Rect.Dx(), screen.Rect.Dy()
	v.scale = v.FixedScale
	if v.scale == 0 {
		v.scale = math.Min(float64(sw)/float64(v.p.Width), float64(sh)/float64(v.p.Height))
		if v.IsModern {
			v.scale *= 0.93 // a margin: the desk around the panel, then the background
		}
	}
	w := int(math.Round(float64(v.p.Width) * v.scale))
	h := int(math.Round(float64(v.p.Height) * v.scale))
	x, y := screen.Rect.Min.X+(sw-w)/2, screen.Rect.Min.Y+(sh-h)/2
	v.dst = image.Rect(x, y, x+w, y+h)
	if v.IsModern {
		v.knobTextPx = v.commonKnobTextPx()
		v.drawModern(screen.Rect)
		return
	}
	if v.panelImg == nil {
		v.panelImg = v.r.Render(v.p)
	}
	draw.Draw(screen, screen.Rect, image.NewUniform(color.Black), image.Point{}, draw.Src)
	v.present(v.panelImg.Rect)
	v.Invalidate(screen.Rect)
}

// present scales a rect of the panel image onto the screen.
func (v *View) present(r image.Rectangle) {
	if v.screen == nil || v.panelImg == nil {
		return
	}
	if v.scale == 1 {
		sr := r.Add(v.dst.Min).Intersect(v.dst)
		draw.Draw(v.screen, sr, v.panelImg, sr.Min.Sub(v.dst.Min), draw.Src)
		v.Invalidate(sr)
		return
	}
	// the kernel reaches 2 source pixels around
	r = r.Inset(-2).Intersect(v.panelImg.Rect)
	sr := image.Rect(
		v.dst.Min.X+int(math.Floor(float64(r.Min.X)*v.scale)),
		v.dst.Min.Y+int(math.Floor(float64(r.Min.Y)*v.scale)),
		v.dst.Min.X+int(math.Ceil(float64(r.Max.X)*v.scale)),
		v.dst.Min.Y+int(math.Ceil(float64(r.Max.Y)*v.scale))).Intersect(v.dst)
	xdraw.CatmullRom.Scale(v.screen.SubImage(sr).(*image.RGBA), v.dst, v.panelImg, v.panelImg.Rect, xdraw.Src, nil)
	v.Invalidate(sr)
}

// redraw redraws elements after a state change.
func (v *View) redraw(elements []*scene.Element) {
	for _, e := range elements {
		if v.IsModern {
			v.drawModern(v.modernBounds(e))
			continue
		}
		if v.panelImg == nil {
			continue
		}
		b := render.Bounds(e)
		v.r.Draw(v.panelImg, v.p, b)
		v.present(b)
	}
}

func contains(r scene.Rect, x, y int) bool {
	return x >= r.X() && y >= r.Y() && x < r.X()+r.W() && y < r.Y()+r.H()
}

// grab is GOGUIMouseState: acting twice on the same element and index
// while the pointer is down does nothing.
func (v *View) grab(element, index int) bool {
	if v.isGrabbing && v.grabElement == element && v.grabIndex == index {
		return false
	}
	v.isGrabbing, v.grabElement, v.grabIndex = true, element, index
	return true
}

// Pointer handles a press, a move while pressed (GOGUIPanelWidget sends
// those as presses too) or a release, in screen coordinates.
func (v *View) Pointer(kind PointerKind, sx, sy float64) {
	x := int(math.Floor((sx - float64(v.dst.Min.X)) / v.scale))
	y := int(math.Floor((sy - float64(v.dst.Min.Y)) / v.scale))
	if kind == Move && x == v.lastX && y == v.lastY {
		return
	}
	v.lastX, v.lastY = x, y
	if v.Send != nil {
		v.Send(kind, x, y)
		return
	}
	if kind == Up {
		v.isGrabbing = false
		return
	}
	if kind == Down {
		v.isGrabbing = false
	}
	for i := range v.p.Elements {
		if v.press(i, x, y) {
			return
		}
	}
}

// UpdateElement replaces an element of the panel (by its index) and
// redraws it.
func (v *View) UpdateElement(e *scene.Element) {
	if e.Index < 0 || e.Index >= len(v.p.Elements) {
		return
	}
	if v.IsModern {
		old := v.modernBounds(&v.p.Elements[e.Index])
		v.p.Elements[e.Index] = *e
		if v.screen != nil {
			v.drawModern(old.Union(v.modernBounds(e)))
		}
		return
	}
	old := render.Bounds(&v.p.Elements[e.Index])
	v.p.Elements[e.Index] = *e
	if v.panelImg == nil {
		return
	}
	b := old.Union(render.Bounds(e))
	v.r.Draw(v.panelImg, v.p, b)
	v.present(b)
}

// press is the HandleMousePress of one element: whether it took the press.
func (v *View) press(i, x, y int) bool {
	e := &v.p.Elements[i]
	switch e.Kind {
	case "button":
		m := e.MouseRect
		if !contains(m, x, y) {
			return false
		}
		if r := e.MouseRadius; r != 0 {
			dx, dy := m.X()+r-x, m.Y()+r-y
			if dx*dx+dy*dy > r*r {
				return false
			}
		}
		if v.grab(i, 0) && !e.ButtonState.IsReadOnly {
			v.push(e)
		}
		return true
	case "enclosure":
		if !contains(e.Rect, x, y) || !contains(e.MouseRect, x, y) {
			return false
		}
		h, start, end := e.MouseRect.H(), e.MouseAxisStart, e.MouseAxisEnd
		y -= e.MouseRect.Y()
		value := 127
		if y <= start && start != 0 {
			value = 127 * y / start
		} else if y >= end && h-end != 0 {
			value = (h - y) * 127 / (h - end)
		}
		if v.grab(i, value) {
			v.OnAction(fmt.Sprintf("enclosure %s = %d", e.Control.Group, value))
			v.update(e.Control, func(o *scene.Element) { o.EnclosureState.Value = value })
		}
		return true
	case "manual":
		if !contains(e.Rect, x, y) {
			return false
		}
		for k := range e.Keys {
			if !contains(e.Keys[k].MouseRect, x, y) {
				continue
			}
			// a sharp key over this natural takes the press
			if k+1 < len(e.Keys) && e.Keys[k+1].IsSharp && contains(e.Keys[k+1].MouseRect, x, y) {
				continue
			}
			if v.grab(i, k) {
				midi := e.Keys[k].MidiNumber
				isDown := !e.Keys[k].IsDown
				v.OnAction(fmt.Sprintf("key %s %d %v", e.Control.Group, midi, isDown))
				v.update(e.Control, func(o *scene.Element) {
					for j := range o.Keys {
						if o.Keys[j].MidiNumber == midi {
							o.Keys[j].IsDown = isDown
						}
					}
				})
			}
			return true
		}
		return false
	}
	return false
}

var drawstopTypes = map[string]bool{"Stop": true, "Coupler": true, "Switch": true,
	"Tremulant": true, "DivisionalCoupler": true}

// push is GOButtonControl::Push, echoed locally for drawstops only.
func (v *View) push(e *scene.Element) {
	c := e.Control
	v.OnAction(fmt.Sprintf("push %s %s", c.Type, c.Group))
	if drawstopTypes[c.Type] {
		isEngaged := !e.ButtonState.IsEngaged
		v.update(c, func(o *scene.Element) { o.ButtonState.IsEngaged = isEngaged })
	}
}

// update changes every element that shows a control, and redraws them.
func (v *View) update(c *scene.Control, change func(*scene.Element)) {
	var changed []*scene.Element
	for i := range v.p.Elements {
		o := &v.p.Elements[i]
		if o.Control != nil && o.Control.Type == c.Type && o.Control.Group == c.Group {
			change(o)
			changed = append(changed, o)
		}
	}
	v.redraw(changed)
}

// ScreenPoint is where a panel point is on the screen.
func (v *View) ScreenPoint(x, y int) image.Point {
	return image.Pt(v.dst.Min.X+int(float64(x)*v.scale), v.dst.Min.Y+int(float64(y)*v.scale))
}

// Redraw draws a screen area again (something was drawn over it).
func (v *View) Redraw(r image.Rectangle) {
	if v.screen == nil {
		return
	}
	r = r.Intersect(v.screen.Rect)
	if v.IsModern {
		v.drawModern(r)
		return
	}
	draw.Draw(v.screen, r, image.NewUniform(color.Black), image.Point{}, draw.Src)
	v.Invalidate(r)
	pr := image.Rect(
		int(math.Floor(float64(r.Min.X-v.dst.Min.X)/v.scale)), int(math.Floor(float64(r.Min.Y-v.dst.Min.Y)/v.scale)),
		int(math.Ceil(float64(r.Max.X-v.dst.Min.X)/v.scale)), int(math.Ceil(float64(r.Max.Y-v.dst.Min.Y)/v.scale)))
	if v.panelImg != nil {
		v.present(pr.Intersect(v.panelImg.Rect))
	}
}
