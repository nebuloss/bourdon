package odf

import (
	"fmt"

	"github.com/nebuloss/bourdon/ui/internal/scene"
	"github.com/nebuloss/bourdon/ui/internal/textmeasure"
)

// Font is GOFont: wxNORMAL_FONT ("Sans" on GTK) with a face name that only
// sticks when the face exists (wxFont::SetFaceName fails otherwise).
type Font struct {
	Name   string
	Points int
	Face   string
}

func NewFont() Font { return Font{Face: textmeasure.DefaultFace} }

func (f *Font) SetName(name string) {
	if name != "" && textmeasure.Families()[name] {
		f.Name = name
		f.Face = name
	}
}

// panelText measures a text like GOGUISceneWriter::WriteText does with wx.
func (p *Panel) panelText(text string, rect scene.Rect, colour Colour, font Font,
	breakWidth int, isAlignTop bool) *scene.Text {
	face, err := textmeasure.LoadFace(font.Face)
	if err != nil {
		fail("%v", err)
	}
	points := int(float64(font.Points) * p.fontScale)
	return &scene.Text{Text: text, Rect: rect, Colour: colour.Hex(),
		Font: scene.Font{Name: font.Name, Points: font.Points, Face: font.Face,
			ScaledPoints: points},
		BreakWidth: breakWidth, IsAlignTop: isAlignTop,
		Lines: face.Lines(text, points, breakWidth)}
}

// rect is a mutable wxRect.
type rect struct{ x, y, w, h int }

func (r *rect) offset(dx, dy int) { r.x += dx; r.y += dy }
func (r rect) right() int         { return r.x + r.w - 1 }
func (r rect) bottom() int        { return r.y + r.h - 1 }
func (r rect) scene() scene.Rect  { return scene.Rect{r.x, r.y, r.w, r.h} }

// control is GOGUIControl: Load, then Layout, then its scene element.
type control interface {
	load(group string)
	layout()
	element() scene.Element
}

type base struct {
	p     *Panel
	r     *Reader
	m     *Metrics
	group string
	rect  rect
}

func (b *base) init(p *Panel)     { b.p, b.r, b.m = p, p.r, p.metrics }
func (b *base) load(group string) { b.group = group }
func (b *base) layout()           {}

func (b *base) header(kind string) scene.Element {
	return scene.Element{Kind: kind, Group: b.group, Rect: b.rect.scene()}
}

func tile(r rect, offset scene.Point, image int) scene.Tile {
	return scene.Tile{Rect: r.scene(), TileOffset: offset, Image: &image}
}

func wood(n int) string { return fmt.Sprintf(BitmapPrefix+"wood%02d", n) }

// HW1BackgroundControl is GOGUIHW1Background.
type HW1BackgroundControl struct {
	base
	tiles []scene.Tile
}

func (c *HW1BackgroundControl) layout() {
	m, l := c.m, c.p.layout
	c.tiles = nil
	add := func(r rect, num int) {
		if r.w > 0 && r.h > 0 {
			c.tiles = append(c.tiles, tile(r, scene.Point{}, c.p.cache.Load(wood(num), "")))
		}
	}
	add(rect{0, 0, l.centerX(), m.ScreenH}, m.DrawstopBg)
	right := l.centerX() + l.centerW
	add(rect{right, 0, m.ScreenW - right, m.ScreenH}, m.DrawstopBg)
	add(rect{l.centerX(), 0, l.centerW, m.ScreenH}, m.ConsoleBg)
	if m.PairCols {
		for i := 0; i < m.DrawstopCols>>2; i++ {
			for _, jambX := range []int{l.jambLeftX(), l.jambRightX()} {
				add(rect{i*(2*m.DrawstopW+18) + jambX - 5, l.jambLRY(), 2*m.DrawstopW + 10,
					l.jambLRHeight()}, m.InsetBg)
			}
		}
	}
	if m.TrimAboveExtraRows {
		add(rect{l.centerX(), l.centerY, l.centerW, 8}, m.KeyVertBg)
	}
	if h := l.jambTopHeight() + l.pistonTopHeight(); h != 0 {
		add(rect{l.centerX(), l.jambTop(), l.centerW, h}, m.KeyHorizBg)
	}
}

func (c *HW1BackgroundControl) element() scene.Element {
	e := c.header("background")
	e.Tiles = c.tiles
	return e
}

// ManualBackgroundControl is GOGUIManualBackground.
type ManualBackgroundControl struct {
	base
	number       int
	vrect, hrect rect
	vimg, himg   int
}

func (c *ManualBackgroundControl) layout() {
	m, l := c.m, c.p.layout
	info := l.info[c.number]
	c.rect = rect{info.x, info.y, info.width, info.height}
	c.vrect = rect{l.centerX(), info.y, l.centerW, info.height}
	h := m.ButtonH
	if c.number == 0 && m.ExtraPedalButtonRow {
		h = 2 * m.ButtonH
	}
	c.hrect = rect{l.centerX(), info.pistonY, l.centerW, h}
	c.vimg = c.p.cache.Load(wood(m.KeyVertBg), "")
	c.himg = c.p.cache.Load(wood(m.KeyHorizBg), "")
}

func (c *ManualBackgroundControl) element() scene.Element {
	e := c.header("manualBackground")
	e.ManualNumber = c.number
	e.Tiles = []scene.Tile{tile(c.vrect, scene.Point{}, c.vimg), tile(c.hrect, scene.Point{}, c.himg)}
	return e
}

// ImageControl is GOGUIImage.
type ImageControl struct {
	base
	image      int
	tileOffset scene.Point
}

func (c *ImageControl) load(g string) {
	c.base.load(g)
	r, m := c.r, c.m
	c.image = c.p.cache.Load(r.StringTrim(g, "Image", true, ""), r.StringTrim(g, "Mask", false, ""))
	iw, ih := c.p.cache.Size(c.image)
	c.rect = rect{r.Int(g, "PositionX", 0, m.ScreenW, false, 0),
		r.Int(g, "PositionY", 0, m.ScreenH, false, 0),
		r.Int(g, "Width", 1, m.ScreenW, false, iw),
		r.Int(g, "Height", 1, m.ScreenH, false, ih)}
	c.tileOffset = scene.Point{r.Int(g, "TileOffsetX", 0, iw-1, false, 0),
		r.Int(g, "TileOffsetY", 0, ih-1, false, 0)}
}

func (c *ImageControl) element() scene.Element {
	e := c.header("image")
	e.Tiles = []scene.Tile{tile(c.rect, c.tileOffset, c.image)}
	return e
}

// ButtonControl is GOGUIButton.
type ButtonControl struct {
	base
	button                   *Button
	isPiston, keyLabelOnLeft bool
	colour                   Colour
	text                     string
	row, col                 int
	on, off                  int
	tileOffset               scene.Point
	mouse, textRect          rect
	radius, textWidth        int
	font                     Font
}

func (c *ButtonControl) load(g string) {
	c.base.load(g)
	r, m, b := c.r, c.m, c.button
	c.isPiston = r.Bool(g, "DisplayAsPiston", false, c.isPiston)
	c.colour = r.Colour(g, "DispLabelColour", false, "Dark Red")
	fontSize := r.FontSize(g, "DispLabelFontSize", "normal")
	fontName := r.StringTrim(g, "DispLabelFontName", false, "")
	c.text = r.String(g, "DispLabelText", false, b.Name)
	c.keyLabelOnLeft = r.Bool(g, "DispKeyLabelOnLeft", false, true)
	var baseName string
	if c.isPiston {
		def := 1
		if b.IsReadOnly {
			def = 3
		}
		baseName = fmt.Sprintf("piston%02d", r.Int(g, "DispImageNum", 1, 5, false, def))
		c.row = r.Int(g, "DispButtonRow", 0, 99+m.ExtraButtonRows, false, 1)
		c.col = r.Int(g, "DispButtonCol", 1, m.ButtonCols, false, 1)
	} else {
		def := 1
		if b.IsReadOnly {
			def = 4
		}
		baseName = fmt.Sprintf("drawstop%02d", r.Int(g, "DispImageNum", 1, 7, false, def))
		c.row = r.Int(g, "DispDrawstopRow", 1, 99+m.ExtraDrawstopRows, false, 1)
		maxCol := m.DrawstopCols
		if c.row > 99 {
			maxCol = m.ExtraDrawstopCols
		}
		c.col = r.Int(g, "DispDrawstopCol", 1, maxCol, false, 1)
	}
	onFile := r.StringTrim(g, "ImageOn", false, BitmapPrefix+baseName+"_on")
	offFile := r.StringTrim(g, "ImageOff", false, BitmapPrefix+baseName+"_off")
	onMask := r.StringTrim(g, "MaskOn", false, "")
	offMask := r.StringTrim(g, "MaskOff", false, onMask)
	c.on = c.p.cache.Load(onFile, onMask)
	c.off = c.p.cache.Load(offFile, offMask)
	iw, ih := c.p.cache.Size(c.on)
	c.rect = rect{r.Int(g, "PositionX", 0, m.ScreenW, false, -1),
		r.Int(g, "PositionY", 0, m.ScreenH, false, -1),
		r.Int(g, "Width", 1, m.ScreenW, false, iw),
		r.Int(g, "Height", 1, m.ScreenH, false, ih)}
	if w2, h2 := c.p.cache.Size(c.off); w2 != iw || h2 != ih {
		fail("bitmap size does not match for '%s'", g)
	}
	c.tileOffset = scene.Point{r.Int(g, "TileOffsetX", 0, iw-1, false, 0),
		r.Int(g, "TileOffsetY", 0, ih-1, false, 0)}
	bw, bh := c.rect.w, c.rect.h
	x := r.Int(g, "MouseRectLeft", 0, bw-1, false, 0)
	y := r.Int(g, "MouseRectTop", 0, bh-1, false, 0)
	w := r.Int(g, "MouseRectWidth", 1, bw-x, false, bw-x)
	h := r.Int(g, "MouseRectHeight", 1, bh-y, false, bh-y)
	c.mouse = rect{x, y, w, h}
	c.radius = r.Int(g, "MouseRadius", 0, max(w, h), false, min(w/2, h/2))
	x = r.Int(g, "TextRectLeft", 0, bw-1, false, 1)
	y = r.Int(g, "TextRectTop", 0, bh-1, false, 1)
	w = r.Int(g, "TextRectWidth", 1, bw-x, false, bw-x)
	h = r.Int(g, "TextRectHeight", 1, bh-y, false, bh-y)
	c.textRect = rect{x, y, w, h}
	def := w - 14
	if w < 50 {
		def = w - 4
	}
	c.textWidth = r.Int(g, "TextBreakWidth", 0, w, false, def)
	c.font = m.ControlLabelFont
	c.font.SetName(fontName)
	c.font.Points = fontSize
}

func (c *ButtonControl) layout() {
	var x, y int
	if c.isPiston {
		x, y = c.p.layout.pushbuttonPosition(c.row, c.col)
		if !c.keyLabelOnLeft {
			x -= 13
		}
	} else {
		x, y = c.p.layout.drawstopPosition(c.row, c.col)
	}
	if c.rect.x == -1 {
		c.rect.x = x
	}
	if c.rect.y == -1 {
		c.rect.y = y
	}
	c.textRect.offset(c.rect.x, c.rect.y)
	c.mouse.offset(c.rect.x, c.rect.y)
}

func (c *ButtonControl) element() scene.Element {
	b := c.button
	e := c.header("button")
	e.Control = b.Control()
	e.IsPiston = c.isPiston
	e.TileOffset = c.tileOffset
	e.ButtonImages = scene.OnOff{On: c.on, Off: c.off}
	e.MouseRect = c.mouse.scene()
	e.MouseRadius = c.radius
	e.ButtonState = scene.ButtonState{IsEngaged: b.IsEngaged(), IsDisplayInverted: b.IsInverted,
		IsReadOnly: b.IsReadOnly}
	e.Text = c.p.panelText(c.text, c.textRect.scene(), c.colour, c.font, c.textWidth, false)
	return e
}

// LabelControl is GOGUILabel. builtin is the setter label it shows, if any.
type LabelControl struct {
	base
	builtin      *scene.Control
	dispX, dispY int
	colour       Colour
	text         string
	image        *int
	font         Font
	tileOffset   scene.Point
	textRect     rect
	textWidth    int
}

func (c *LabelControl) load(g string) {
	c.base.load(g)
	r, m := c.r, c.m
	freeX := r.Bool(g, "FreeXPlacement", false, true)
	freeY := r.Bool(g, "FreeYPlacement", false, true)
	x, y := -1, -1
	if !freeX {
		col := r.Int(g, "DispDrawstopCol", 1, m.DrawstopCols, true, 1)
		span := r.Bool(g, "DispSpanDrawstopColToRight", true, false)
		i := m.DrawstopCols >> 1
		c.dispX = 0
		if span {
			c.dispX = 39
		}
		if col <= i {
			c.dispX = c.dispX + (col-1)*78 + 1
		} else {
			c.dispX = -(c.dispX + (col-1-i)*78 + 1)
		}
	} else {
		x = r.Int(g, "DispXpos", 0, m.ScreenW, false, 0)
	}
	if !freeY {
		c.dispY = 1
		if !r.Bool(g, "DispAtTopOfDrawstopCol", true, false) {
			c.dispY += -32
		}
	} else {
		y = r.Int(g, "DispYpos", 0, m.ScreenH, false, 0)
	}
	x = r.Int(g, "PositionX", 0, m.ScreenW, false, x)
	y = r.Int(g, "PositionY", 0, m.ScreenH, false, y)
	c.colour = r.Colour(g, "DispLabelColour", false, "BLACK")
	// with ODFCheck off (the default) the Name is read for setter labels
	// too; their content replaces it when drawn
	c.text = r.String(g, "Name", false, "")
	w := r.Int(g, "Width", 1, m.ScreenW, false, 0)
	h := r.Int(g, "Height", 1, m.ScreenH, false, 0)
	imageFile := r.StringTrim(g, "Image", false, "")
	imageNum := r.Int(g, "DispImageNum", 0, 15, false, 1)
	mask := r.StringTrim(g, "Mask", false, "")
	// InitBackgroundBitmap
	if imageFile == "" && imageNum != 0 {
		imageFile = fmt.Sprintf(BitmapPrefix+"label%02d", imageNum)
	}
	iw, ih := 80, 25
	if imageFile != "" {
		id := c.p.cache.Load(imageFile, mask)
		c.image = &id
		iw, ih = c.p.cache.Size(id)
	}
	if w == 0 {
		w = iw
	}
	if h == 0 {
		h = ih
	}
	c.rect = rect{x, y, w, h}
	c.font = m.GroupLabelFont
	c.font.SetName(r.StringTrim(g, "DispLabelFontName", false, ""))
	c.font.Points = r.FontSize(g, "DispLabelFontSize", "normal")
	c.tileOffset = scene.Point{r.Int(g, "TileOffsetX", 0, w-1, false, 0),
		r.Int(g, "TileOffsetY", 0, h-1, false, 0)}
	tx := r.Int(g, "TextRectLeft", 0, w-1, false, 1)
	ty := r.Int(g, "TextRectTop", 0, h-1, false, 1)
	tw := r.Int(g, "TextRectWidth", 1, w-tx, false, w-tx)
	th := r.Int(g, "TextRectHeight", 1, h-ty, false, h-ty)
	c.textRect = rect{tx, ty, tw, th}
	c.textWidth = r.Int(g, "TextBreakWidth", 0, tw, false, tw)
}

func (c *LabelControl) layout() {
	l := c.p.layout
	if c.dispX >= 0 {
		c.dispX = l.jambLeftX() + c.dispX
	} else {
		c.dispX = l.jambRightX() - c.dispX
	}
	if c.dispY >= 0 {
		c.dispY = l.jambLRY() + 1
	} else {
		c.dispY = l.jambLRY() + 1 + l.jambLRHeight() - 32
	}
	if c.rect.x == -1 {
		c.rect.x = c.dispX
	}
	if c.rect.y == -1 {
		c.rect.y = c.dispY
	}
	c.textRect.offset(c.rect.x, c.rect.y)
}

func (c *LabelControl) element() scene.Element {
	e := c.header("label")
	e.Control = c.builtin
	e.TileOffset = c.tileOffset
	e.LabelImage = c.image
	text := c.text
	if c.builtin != nil {
		text = "" // the engine fills it in
	}
	e.Text = c.p.panelText(text, c.textRect.scene(), c.colour, c.font, c.textWidth, false)
	return e
}

// EnclosureControl is GOGUIEnclosure.
type EnclosureControl struct {
	base
	enclosure          *Enclosure
	images             []int
	tileOffset         scene.Point
	colour             Colour
	text               string
	textRect, mouse    rect
	textWidth          int
	axisStart, axisEnd int
	font               Font
}

func (c *EnclosureControl) load(g string) {
	c.base.load(g)
	r, m := c.r, c.m
	count := r.Int(g, "BitmapCount", 1, 128, false, 16)
	style := "ABCD"[r.Int(g, "EnclosureStyle", 1, 4, false, 1)-1]
	for i := 1; i <= count; i++ {
		name := r.StringTrim(g, fmt.Sprintf("Bitmap%03d", i), false,
			fmt.Sprintf(BitmapPrefix+"enclosure%c%02d", style, i-1))
		mask := r.StringTrim(g, fmt.Sprintf("Mask%03d", i), false, "")
		c.images = append(c.images, c.p.cache.Load(name, mask))
	}
	iw, ih := c.p.cache.Size(c.images[0])
	for _, id := range c.images {
		if w, h := c.p.cache.Size(id); w != iw || h != ih {
			fail("bitmap size does not match for '%s'", g)
		}
	}
	c.rect = rect{r.Int(g, "PositionX", 0, m.ScreenW, false, -1),
		r.Int(g, "PositionY", 0, m.ScreenH, false, -1),
		r.Int(g, "Width", 1, m.ScreenW, false, iw),
		r.Int(g, "Height", 1, m.ScreenH, false, ih)}
	c.tileOffset = scene.Point{r.Int(g, "TileOffsetX", 0, iw-1, false, 0),
		r.Int(g, "TileOffsetY", 0, ih-1, false, 0)}
	c.colour = r.Colour(g, "DispLabelColour", false, "White")
	fontSize := r.FontSize(g, "DispLabelFontSize", "7")
	fontName := r.StringTrim(g, "DispLabelFontName", false, "")
	c.text = r.String(g, "DispLabelText", false, c.enclosure.Name)
	bw, bh := c.rect.w, c.rect.h
	x := r.Int(g, "TextRectLeft", 0, bw-1, false, 0)
	y := r.Int(g, "TextRectTop", 0, bh-1, false, 0)
	w := r.Int(g, "TextRectWidth", 1, bw-x, false, bw-x)
	h := r.Int(g, "TextRectHeight", 1, bh-y, false, bh-y)
	c.textRect = rect{x, y, w, h}
	c.textWidth = r.Int(g, "TextBreakWidth", 0, w, false, w)
	x = r.Int(g, "MouseRectLeft", 0, bw-1, false, 0)
	y = r.Int(g, "MouseRectTop", 0, bh-1, false, 13)
	w = r.Int(g, "MouseRectWidth", 1, bw-x, false, bw-x)
	h = r.Int(g, "MouseRectHeight", 1, bh-y, false, bh-y-3)
	c.mouse = rect{x, y, w, h}
	c.axisStart = r.Int(g, "MouseAxisStart", 0, h, false, h/3)
	c.axisEnd = r.Int(g, "MouseAxisEnd", c.axisStart, h, false, h/3*2)
	// m_Font of GOGUIEnclosure is a default GOFont, not a metrics font
	c.font = NewFont()
	c.font.SetName(fontName)
	c.font.Points = fontSize
}

func (c *EnclosureControl) layout() {
	if c.rect.x == -1 {
		c.rect.x = c.p.layout.enclosureX(c)
	}
	if c.rect.y == -1 {
		c.rect.y = c.p.layout.enclosureY
	}
	c.textRect.offset(c.rect.x, c.rect.y)
	c.mouse.offset(c.rect.x, c.rect.y)
}

func (c *EnclosureControl) element() scene.Element {
	e := c.header("enclosure")
	e.Control = c.enclosure.Control()
	e.TileOffset = c.tileOffset
	e.EnclosureImgs = c.images
	e.MouseRect = c.mouse.scene()
	e.MouseAxisStart = c.axisStart
	e.MouseAxisEnd = c.axisEnd
	e.EnclosureState = scene.EnclosureState{Value: c.enclosure.Value, MaxValue: 127}
	e.Text = c.p.panelText(c.text, c.textRect.scene(), c.colour, c.font, c.textWidth, true)
	return e
}

var keyNames = []string{"C", "Cis", "D", "Dis", "E", "F", "Fis", "G", "Gis", "A", "Ais", "B"}

func isSharpNote(note int) bool {
	return !((note%12 < 5 && note&1 == 0) || (note%12 >= 5 && note&1 == 1))
}

type key struct {
	midi        int
	isSharp     bool
	rect, mouse rect
	on, off     int
}

// ManualControl is GOGUIManual.
type ManualControl struct {
	base
	manual       *Manual
	number       int
	keys         []key
	leftX, leftY int
}

func (c *ManualControl) sharps() []bool {
	out := make([]bool, len(c.keys))
	for i, k := range c.keys {
		out[i] = k.isSharp
	}
	return out
}

func (c *ManualControl) load(g string) {
	c.base.load(g)
	r, m, man := c.r, c.m, c.manual
	kind := "Manual"
	if c.number == 0 {
		kind = "Pedal"
	}
	if r.Bool(g, "DispKeyColourInverted", false, false) {
		kind += "Inverted"
	}
	if r.Bool(g, "DispKeyColourWooden", false, false) && c.number != 0 {
		kind += "Wood"
	}
	first := r.Int(g, "DisplayFirstNote", 0, 127, false, man.FirstMidi)
	n := r.Int(g, "DisplayKeys", 1, man.NKeys, false, man.NKeys)
	notes := make([]int, n)
	c.keys = make([]key, n)
	for i := range c.keys {
		c.keys[i].midi = r.Int(g, fmt.Sprintf("DisplayKey%03d", i+1), 0, 127, false, i+first)
		notes[i] = r.Int(g, fmt.Sprintf("DisplayKey%03dNote", i+1), 0, 127, false, i+first)
		c.keys[i].isSharp = isSharpNote(notes[i])
	}
	x, y, top, left, right, bottom := 0, 0, 0, 0, 0, 1
	for i := range c.keys {
		k := &c.keys[i]
		baseName := keyNames[notes[i]%12]
		if i == 0 {
			baseName = "First" + baseName
		} else if i+1 == n {
			baseName = "Last" + baseName
		}
		prevSharp := i > 0 && c.keys[i-1].isSharp
		nextSharp := i+1 < n && c.keys[i+1].isSharp
		var shape string
		switch {
		case c.number == 0 && k.isSharp:
			shape = "Sharp"
		case c.number == 0:
			shape = "Natural"
		case k.isSharp:
			shape = "Sharp"
		case !prevSharp && nextSharp:
			shape = "C"
		case prevSharp && nextSharp:
			shape = "D"
		case prevSharp && !nextSharp:
			shape = "E"
		default:
			shape = "Natural"
		}
		num := r.Int(g, "DispImageNum", 1, 2, false, 1)
		offFile := fmt.Sprintf("%s%s%02dOff_%s", BitmapPrefix, kind, num, shape)
		onFile := fmt.Sprintf("%s%s%02dOn_%s", BitmapPrefix, kind, num, shape)
		onFile = r.StringTrim(g, "ImageOn_"+baseName, false, onFile)
		offFile = r.StringTrim(g, "ImageOff_"+baseName, false, offFile)
		onMask := r.StringTrim(g, "MaskOn_"+baseName, false, "")
		offMask := r.StringTrim(g, "MaskOff_"+baseName, false, onMask)
		kk := fmt.Sprintf("Key%03d", i+1)
		onFile = r.StringTrim(g, kk+"ImageOn", false, onFile)
		offFile = r.StringTrim(g, kk+"ImageOff", false, offFile)
		onMask = r.StringTrim(g, kk+"MaskOn", false, onMask)
		offMask = r.StringTrim(g, kk+"MaskOff", false, offMask)
		k.on = c.p.cache.Load(onFile, onMask)
		k.off = c.p.cache.Load(offFile, offMask)
		iw, ih := c.p.cache.Size(k.on)
		if w2, h2 := c.p.cache.Size(k.off); w2 != iw || h2 != ih {
			fail("bitmap size does not match for '%s'", g)
		}
		width, offset, yoffset := iw, 0, 0
		if k.isSharp && c.number != 0 {
			width = 0
			offset = -(iw / 2)
		} else if c.number == 0 && !nextSharp && !k.isSharp {
			width *= 2
		}
		width = r.Int(g, "Width_"+baseName, 0, 500, false, width)
		offset = r.Int(g, "Offset_"+baseName, -500, 500, false, offset)
		yoffset = r.Int(g, "YOffset_"+baseName, -500, 500, false, yoffset)
		width = r.Int(g, kk+"Width", 0, 500, false, width)
		offset = r.Int(g, kk+"Offset", -500, 500, false, offset)
		yoffset = r.Int(g, kk+"YOffset", -500, 500, false, yoffset)
		k.rect = rect{x + offset, y + yoffset, iw, ih}
		mx := r.Int(g, kk+"MouseRectLeft", 0, iw-1, false, 0)
		my := r.Int(g, kk+"MouseRectTop", 0, ih-1, false, 0)
		mw := r.Int(g, kk+"MouseRectWidth", 1, iw-mx, false, iw-mx)
		mh := r.Int(g, kk+"MouseRectHeight", 1, ih-my, false, ih-my)
		k.mouse = rect{k.rect.x + mx, k.rect.y + my, mw, mh}
		top = min(top, k.rect.y)
		left = min(left, k.rect.x)
		bottom = max(bottom, k.rect.bottom())
		right = max(right, k.rect.right())
		x += width
	}
	c.leftX = r.Int(g, "PositionX", 0, m.ScreenW, false, -1)
	c.leftY = r.Int(g, "PositionY", 0, m.ScreenH, false, -1)
	c.rect = rect{left, top, right - left + 1, bottom - top + 1}
}

func (c *ManualControl) layout() {
	info := c.p.layout.info[c.number]
	if c.leftX == -1 {
		c.leftX = info.x + 1
	}
	if c.leftY == -1 {
		c.leftY = info.keysY
	}
	c.rect.offset(c.leftX, c.leftY)
	for i := range c.keys {
		c.keys[i].rect.offset(c.leftX, c.leftY)
		c.keys[i].mouse.offset(c.leftX, c.leftY)
	}
}

func (c *ManualControl) element() scene.Element {
	e := c.header("manual")
	e.Control = c.manual.Control()
	e.ManualNumber = c.number
	for _, k := range c.keys {
		e.Keys = append(e.Keys, scene.Key{MidiNumber: k.midi, IsSharp: k.isSharp,
			Rect: k.rect.scene(), MouseRect: k.mouse.scene(),
			Images: scene.OnOff{On: k.on, Off: k.off}})
	}
	return e
}
