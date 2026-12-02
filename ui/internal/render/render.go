// Package render draws a panel scene like stock GrandOrgue does
// (GOGUIPanelWidget, GOBitmap, GODC), to check that a scene is complete
// and that it lays out like GrandOrgue.
//
// GrandOrgue draws a panel twice at scale 1:
//   - pass 1: every element over black; the result becomes the panel
//     background (BG);
//   - pass 2: starting from BG, every element again, where an image with
//     alpha is first composited over the BG pixels under it, then given
//     back its own alpha (GOBitmap::BuildBitmapFrom) and drawn over the
//     canvas.
//
// But GOBitmap keeps its pass 1 bitmap when its cache check says nothing
// changed: BuildTileBitmap compares the cached width with the new height
// and the reverse, so square tiles keep it; BuildScaledBitmap (manual keys)
// always does. Those are simply drawn twice. Texts are drawn in both passes.
package render

import (
	"image"
	"image/color"
	"image/draw"
	_ "image/png"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/nebuloss/bourdon/ui/internal/scene"
	"github.com/nebuloss/bourdon/ui/internal/textmeasure"
)

// Options select how closely the renderer copies GrandOrgue.
type Options struct {
	// Simple draws one alpha-blended pass instead of GrandOrgue's two.
	Simple bool
	// NoCache composites over BG in pass 2 for every image, as if
	// GOBitmap's cache check were right.
	NoCache bool
}

type Renderer struct {
	dir     string
	sc      *scene.Scene
	opts    Options
	images  map[int]*image.NRGBA
	faces   map[int]font.Face
	tiles   map[tileKey]*image.NRGBA
	scratch *image.RGBA
}

type tileKey struct {
	id, w, h int
	offset   scene.Point
}

// New makes a renderer for a scene written in dir (images read from
// there, once).
func New(dir string, sc *scene.Scene, opts Options) *Renderer {
	return &Renderer{dir: dir, sc: sc, opts: opts, images: map[int]*image.NRGBA{},
		faces: map[int]font.Face{}, tiles: map[tileKey]*image.NRGBA{}}
}

// NewWithImages makes a renderer for a scene whose images are in memory,
// indexed by image id.
func NewWithImages(sc *scene.Scene, images []*image.NRGBA, opts Options) *Renderer {
	r := New("", sc, opts)
	for id, img := range images {
		r.images[id] = img
	}
	return r
}

func (r *Renderer) image(id int) *image.NRGBA {
	if img, ok := r.images[id]; ok {
		return img
	}
	f, err := os.Open(filepath.Join(r.dir, r.sc.Images[id].File))
	if err != nil {
		panic(err)
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		panic(err)
	}
	img := image.NewNRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	r.images[id] = img
	return img
}

// Render draws a panel.
func (r *Renderer) Render(p *scene.Panel) *image.RGBA {
	canvas := image.NewRGBA(image.Rect(0, 0, p.Width, p.Height))
	r.Draw(canvas, p, canvas.Bounds())
	return canvas
}

// Bounds is the area an element draws on: its images and its text lines.
func Bounds(e *scene.Element) image.Rectangle {
	var b image.Rectangle
	for _, rects := range [][]scene.Rect{e.ElementRects(), e.TextRects()} {
		for _, rc := range rects {
			b = b.Union(image.Rect(rc.X(), rc.Y(), rc.X()+rc.W(), rc.Y()+rc.H()))
		}
	}
	return b
}

// Draw redraws the clip area of a panel canvas from the current state of
// its elements, giving what Render would give there.
func (r *Renderer) Draw(canvas *image.RGBA, p *scene.Panel, clip image.Rectangle) {
	clip = clip.Intersect(canvas.Bounds())
	if clip.Empty() {
		return
	}
	if r.scratch == nil || r.scratch.Rect != canvas.Rect {
		r.scratch = image.NewRGBA(canvas.Rect)
	}
	bg := r.scratch.SubImage(clip).(*image.RGBA)
	draw.Draw(bg, clip, image.NewUniform(color.Black), image.Point{}, draw.Src)
	var visible []*scene.Element
	for i := range p.Elements {
		if Bounds(&p.Elements[i]).Overlaps(clip) {
			visible = append(visible, &p.Elements[i])
		}
	}
	for _, e := range visible {
		r.element(bg, e, nil)
	}
	dst := canvas.SubImage(clip).(*image.RGBA)
	draw.Draw(dst, clip, bg, clip.Min, draw.Src)
	if r.opts.Simple {
		return
	}
	for _, e := range visible {
		r.element(dst, e, r.scratch)
	}
}

func (r *Renderer) element(canvas *image.RGBA, e *scene.Element, bg *image.RGBA) {
	switch e.Kind {
	case "background", "manualBackground", "image":
		for _, t := range e.Tiles {
			r.tiled(canvas, t.Rect, t.TileOffset, t.Image, bg)
		}
	case "button":
		s := e.ButtonState
		id := e.ButtonImages.Off
		if s.IsDisplayInverted != s.IsEngaged {
			id = e.ButtonImages.On
		}
		r.tiled(canvas, e.Rect, e.TileOffset, &id, bg)
		r.text(canvas, e.Text)
	case "label":
		r.tiled(canvas, e.Rect, e.TileOffset, e.LabelImage, bg)
		r.text(canvas, e.Text)
	case "enclosure":
		n := len(e.EnclosureImgs)
		id := e.EnclosureImgs[(n-1)*e.EnclosureState.Value/e.EnclosureState.MaxValue]
		r.tiled(canvas, e.Rect, e.TileOffset, &id, bg)
		r.text(canvas, e.Text)
	case "manual":
		for _, k := range e.Keys {
			id := k.Images.Off
			if k.IsDown {
				id = k.Images.On
			}
			var keyBg *image.RGBA
			if r.opts.NoCache {
				keyBg = bg
			}
			r.blit(canvas, r.image(id), k.Rect.X(), k.Rect.Y(), r.sc.Images[id].HasAlpha, keyBg)
		}
	}
}

// tiled is GOBitmap::BuildTileBitmap then GODC::DrawBitmap: the source
// tiled over the rect from -offset over black, alpha copied as is.
func (r *Renderer) tiled(canvas *image.RGBA, rect scene.Rect, offset scene.Point, id *int, bg *image.RGBA) {
	if id == nil || rect.W() <= 0 || rect.H() <= 0 {
		return
	}
	key := tileKey{*id, rect.W(), rect.H(), offset}
	bitmap := r.tiles[key]
	if bitmap == nil {
		src := r.image(*id)
		sw, sh := src.Rect.Dx(), src.Rect.Dy()
		bitmap = image.NewNRGBA(image.Rect(0, 0, rect.W(), rect.H()))
		draw.Draw(bitmap, bitmap.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)
		for y := -offset[1]; y < rect.H(); y += sh {
			for x := -offset[0]; x < rect.W(); x += sw {
				draw.Draw(bitmap, image.Rect(x, y, x+sw, y+sh), src, image.Point{}, draw.Src)
			}
		}
		r.tiles[key] = bitmap
	}
	if !r.opts.NoCache && rect.W() == rect.H() {
		bg = nil
	}
	r.blit(canvas, bitmap, rect.X(), rect.Y(), r.sc.Images[*id].HasAlpha, bg)
}

// blit draws a bitmap at (x, y); in pass 2 an image with alpha is first
// composited over BG and given back its alpha.
func (r *Renderer) blit(canvas *image.RGBA, bitmap *image.NRGBA, x, y int, hasAlpha bool, bg *image.RGBA) {
	area := image.Rect(x, y, x+bitmap.Rect.Dx(), y+bitmap.Rect.Dy()).Intersect(canvas.Rect)
	for cy := area.Min.Y; cy < area.Max.Y; cy++ {
		for cx := area.Min.X; cx < area.Max.X; cx++ {
			s := bitmap.NRGBAAt(cx-x, cy-y)
			if bg != nil && hasAlpha {
				u := bg.RGBAAt(cx, cy)
				s = color.NRGBA{over(s.R, u.R, s.A), over(s.G, u.G, s.A), over(s.B, u.B, s.A), s.A}
			}
			d := canvas.RGBAAt(cx, cy)
			canvas.SetRGBA(cx, cy, color.RGBA{over(s.R, d.R, s.A), over(s.G, d.G, s.A),
				over(s.B, d.B, s.A), 255})
		}
	}
}

// over is "source over" on an opaque destination, rounded.
func over(src, dst, alpha uint8) uint8 {
	return uint8((int(src)*int(alpha) + int(dst)*(255-int(alpha)) + 127) / 255)
}

func (r *Renderer) face(points int) font.Face {
	if f, ok := r.faces[points]; ok {
		return f
	}
	tf, err := textmeasure.LoadFace(textmeasure.DefaultFace)
	if err != nil {
		panic(err)
	}
	parsed, err := opentype.Parse(tf.Data)
	if err != nil {
		panic(err)
	}
	f, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: float64(points),
		DPI: textmeasure.ScreenDPI, Hinting: font.HintingNone})
	if err != nil {
		panic(err)
	}
	r.faces[points] = f
	return f
}

// text is GODC::DrawText (wxDC::DrawLabel): lines centred in the block,
// glyphs at their shaped, rounded advances.
func (r *Renderer) text(canvas *image.RGBA, t *scene.Text) {
	if t == nil || t.BreakWidth == 0 || len(t.Lines) == 0 {
		return
	}
	x, y, blockWidth := t.LayoutOrigin()
	measure, err := textmeasure.LoadFace(textmeasure.DefaultFace)
	if err != nil {
		panic(err)
	}
	points := t.Font.ScaledPoints
	col := parseColour(t.Colour)
	d := font.Drawer{Dst: canvas, Src: image.NewUniform(col), Face: r.face(points)}
	for _, l := range t.Lines {
		pen := x + (blockWidth-l.Width)/2
		baseline := y + measure.Ascent(points)
		advances, clusters := measure.Advances(l.Text, points)
		runes := []rune(l.Text)
		for gi, a := range advances {
			end := len(runes)
			if gi+1 < len(clusters) {
				end = clusters[gi+1]
			}
			d.Dot = fixed.P(pen, baseline)
			d.DrawString(string(runes[clusters[gi]:end]))
			pen += a
		}
		y += t.Lines[len(t.Lines)-1].Height
	}
}

func parseColour(s string) color.RGBA {
	v, _ := strconv.ParseUint(s[1:], 16, 32)
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}
