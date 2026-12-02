// Package check compares panels: a rendering against a screenshot of
// stock GrandOrgue, and two scenes element by element.
package check

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"reflect"
	"strings"

	"github.com/nebuloss/bourdon/ui/internal/scene"
)

// PanelResult is the outcome of ComparePanel.
type PanelResult struct {
	Pixels, Differing, DifferingOutsideText int
	MaxDiff, MaxDiffOutsideText             int
	// non-text differing pixels per element index
	ByElement map[int]int
	Diff      *image.RGBA // differences amplified, texts in blue
	Rects     *image.RGBA // the reference with element and text rects
}

func diff(a, b color.RGBA) int {
	d := 0
	for _, v := range [][2]uint8{{a.R, b.R}, {a.G, b.G}, {a.B, b.B}} {
		x := int(v[0]) - int(v[1])
		if x < 0 {
			x = -x
		}
		d = max(d, x)
	}
	return d
}

func toRGBA(img image.Image) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			out.SetRGBA(x, y, color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), 255})
		}
	}
	return out
}

func inRects(x, y int, rects []scene.Rect) bool {
	for _, r := range rects {
		if x >= r.X() && x < r.X()+r.W() && y >= r.Y() && y < r.Y()+r.H() {
			return true
		}
	}
	return false
}

// ComparePanel compares a rendered panel with a reference screenshot. Only
// texts (their rects and line boxes) may differ by more than tolerance.
func ComparePanel(ref, ours image.Image, p *scene.Panel, tolerance int) (*PanelResult, error) {
	a, b := toRGBA(ref), toRGBA(ours)
	if a.Rect != b.Rect {
		return nil, fmt.Errorf("size mismatch: reference %v, rendered %v", a.Rect.Size(), b.Rect.Size())
	}
	var textRects []scene.Rect
	for i := range p.Elements {
		textRects = append(textRects, p.Elements[i].TextRects()...)
	}
	res := &PanelResult{Pixels: a.Rect.Dx() * a.Rect.Dy(), ByElement: map[int]int{},
		Diff: image.NewRGBA(a.Rect), Rects: image.NewRGBA(a.Rect)}
	copy(res.Rects.Pix, a.Pix)
	for y := 0; y < a.Rect.Dy(); y++ {
		for x := 0; x < a.Rect.Dx(); x++ {
			d := diff(a.RGBAAt(x, y), b.RGBAAt(x, y))
			isText := inRects(x, y, textRects)
			amp := uint8(min(255, d*16))
			vis := color.RGBA{amp, amp, amp, 255}
			if isText {
				vis.B = uint8(min(255, int(amp)+96))
			}
			res.Diff.SetRGBA(x, y, vis)
			res.MaxDiff = max(res.MaxDiff, d)
			if !isText {
				res.MaxDiffOutsideText = max(res.MaxDiffOutsideText, d)
			}
			if d <= tolerance {
				continue
			}
			res.Differing++
			if isText {
				continue
			}
			res.DifferingOutsideText++
			for i := range p.Elements {
				if inRects(x, y, p.Elements[i].ElementRects()) {
					res.ByElement[p.Elements[i].Index]++
				}
			}
		}
	}
	for i := range p.Elements {
		e := &p.Elements[i]
		if e.Kind == "background" || e.Kind == "manualBackground" {
			continue
		}
		for _, r := range e.ElementRects() {
			outline(res.Rects, r, color.RGBA{255, 0, 255, 255})
		}
		for _, r := range e.TextRects() {
			outline(res.Rects, r, color.RGBA{0, 255, 255, 255})
		}
	}
	return res, nil
}

func outline(img *image.RGBA, r scene.Rect, c color.RGBA) {
	for x := r.X(); x < r.X()+r.W(); x++ {
		img.SetRGBA(x, r.Y(), c)
		img.SetRGBA(x, r.Y()+r.H()-1, c)
	}
	for y := r.Y(); y < r.Y()+r.H(); y++ {
		img.SetRGBA(r.X(), y, c)
		img.SetRGBA(r.X()+r.W()-1, y, c)
	}
}

// layoutFacts is what must match between two scenes for an element, with
// image ids replaced by their source and mask.
func layoutFacts(e *scene.Element, names map[int]string) map[string]any {
	img := func(id int) string { return names[id] }
	imgp := func(id *int) string {
		if id == nil {
			return "none"
		}
		return names[*id]
	}
	f := map[string]any{"kind": e.Kind, "group": e.Group, "rect": e.Rect}
	switch e.Kind {
	case "background", "manualBackground", "image":
		var tiles []string
		for _, t := range e.Tiles {
			tiles = append(tiles, fmt.Sprint(t.Rect, t.TileOffset, imgp(t.Image)))
		}
		f["tiles"] = tiles
		if e.Kind == "manualBackground" {
			f["manualNumber"] = e.ManualNumber
		}
	case "button":
		f["isPiston"] = e.IsPiston
		f["tileOffset"] = e.TileOffset
		f["images"] = [2]string{img(e.ButtonImages.On), img(e.ButtonImages.Off)}
		f["mouseRect"] = e.MouseRect
		f["mouseRadius"] = e.MouseRadius
		f["state"] = e.ButtonState
	case "label":
		f["tileOffset"] = e.TileOffset
		f["image"] = imgp(e.LabelImage)
	case "enclosure":
		f["tileOffset"] = e.TileOffset
		var imgs []string
		for _, id := range e.EnclosureImgs {
			imgs = append(imgs, img(id))
		}
		f["images"] = imgs
		f["mouseRect"] = e.MouseRect
		f["mouseAxis"] = [2]int{e.MouseAxisStart, e.MouseAxisEnd}
		f["state"] = e.EnclosureState
	case "manual":
		f["manualNumber"] = e.ManualNumber
		var keys []string
		for _, k := range e.Keys {
			keys = append(keys, fmt.Sprint(k.MidiNumber, k.IsSharp, k.Rect, k.MouseRect,
				img(k.Images.On), img(k.Images.Off), k.IsDown))
		}
		f["keys"] = keys
	}
	if t := e.Text; t != nil {
		f["text"] = fmt.Sprintf("%q %v %s %dpt %s break %d top %v", t.Text, t.Rect,
			strings.ToLower(t.Colour), t.Font.Points, t.Font.Face, t.BreakWidth, t.IsAlignTop)
	}
	return f
}

func imageNames(s *scene.Scene) map[int]string {
	names := map[int]string{}
	for _, i := range s.Images {
		names[i.ID] = i.Source + "|" + i.Mask
	}
	return names
}

// CompareScenes compares the panels two scenes have in common (by name),
// element by element, and reports to w. It returns the number of layout
// differences. Text lines are compared separately (they come from font
// engines) and only reported.
func CompareScenes(expected, actual *scene.Scene, w io.Writer) int {
	en, an := imageNames(expected), imageNames(actual)
	byName := map[string]*scene.Panel{}
	for i := range actual.Panels {
		byName[actual.Panels[i].Name] = &actual.Panels[i]
	}
	nLayout, nBreaks, nExtents := 0, 0, 0
	for pi := range expected.Panels {
		ep := &expected.Panels[pi]
		ap := byName[ep.Name]
		if ap == nil {
			continue
		}
		fmt.Fprintf(w, "panel %d %s:\n", ep.Index, ep.Name)
		if ep.Width != ap.Width || ep.Height != ap.Height {
			fmt.Fprintf(w, "  size %dx%d != %dx%d\n", ep.Width, ep.Height, ap.Width, ap.Height)
			nLayout++
		}
		if len(ep.Elements) != len(ap.Elements) {
			fmt.Fprintf(w, "  %d elements != %d\n", len(ep.Elements), len(ap.Elements))
			nLayout++
		}
		n := min(len(ep.Elements), len(ap.Elements))
		for i := 0; i < n; i++ {
			ee, ae := &ep.Elements[i], &ap.Elements[i]
			fe, fa := layoutFacts(ee, en), layoutFacts(ae, an)
			for k, v := range fe {
				if !reflect.DeepEqual(v, fa[k]) {
					fmt.Fprintf(w, "  element %d %s %s: %s: %v != %v\n", ee.Index, ee.Kind, ee.Group, k, v, fa[k])
					nLayout++
				}
			}
			if ee.Text != nil && ae.Text != nil {
				var le, la []string
				for _, l := range ee.Text.Lines {
					le = append(le, l.Text)
				}
				for _, l := range ae.Text.Lines {
					la = append(la, l.Text)
				}
				switch {
				case !reflect.DeepEqual(le, la):
					nBreaks++
					fmt.Fprintf(w, "  element %d %s: line breaks %q != %q\n", ee.Index, ee.Group, le, la)
				case !reflect.DeepEqual(ee.Text.Lines, ae.Text.Lines):
					nExtents++
					fmt.Fprintf(w, "  element %d %s: line extents %v != %v\n", ee.Index, ee.Group,
						ee.Text.Lines, ae.Text.Lines)
				}
			}
		}
		fmt.Fprintf(w, "  compared %d elements\n", n)
	}
	fmt.Fprintf(w, "layout differences: %d; texts broken differently: %d; same breaks, other extents: %d\n",
		nLayout, nBreaks, nExtents)
	return nLayout
}
