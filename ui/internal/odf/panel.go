package odf

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/nebuloss/bourdon/ui/internal/scene"
	"github.com/nebuloss/bourdon/ui/internal/textmeasure"
)

// Panel is GOGUIPanel.
type Panel struct {
	organ       *Organ
	r           *Reader
	cache       *ImageCache
	fontScale   float64
	metrics     *Metrics
	layout      *Layout
	controls    []control
	nBackground int
	name        string
	groupName   string
}

func (p *Panel) add(c control, group string) {
	c.load(group)
	p.controls = append(p.controls, c)
}

// addBackground is LoadBackgroundControl: background controls are drawn
// first, in the order they were loaded.
func (p *Panel) addBackground(c control, group string) {
	c.load(group)
	p.controls = append(p.controls[:p.nBackground], append([]control{c}, p.controls[p.nBackground:]...)...)
	p.nBackground++
}

func (p *Panel) newButton(b *Button, isPiston bool) *ButtonControl {
	c := &ButtonControl{button: b, isPiston: isPiston}
	c.init(p)
	return c
}

func (p *Panel) newLabel(builtin *scene.Control) *LabelControl {
	c := &LabelControl{builtin: builtin}
	c.init(p)
	return c
}

// newEnclosure registers the enclosure with the layout, as the
// GOGUIEnclosure constructor does.
func (p *Panel) newEnclosure(e *Enclosure) *EnclosureControl {
	c := &EnclosureControl{enclosure: e}
	c.init(p)
	p.layout.enclosures = append(p.layout.enclosures, c)
	return c
}

// addManual adds a manual and its background; the background takes the
// manual number the manual is about to get (GetManualNumber).
func (p *Panel) addManual(m *Manual, group string, backgroundNumber int) {
	bg := &ManualBackgroundControl{number: backgroundNumber}
	bg.init(p)
	p.addBackground(bg, group)
	c := &ManualControl{manual: m, number: len(p.layout.manuals)}
	c.init(p)
	p.layout.manuals = append(p.layout.manuals, c)
	p.add(c, group)
}

func (p *Panel) addButton(b *Button, prefix string, index int, isPiston bool) {
	if b != nil && b.IsDisplayed {
		p.add(p.newButton(b, isPiston), fmt.Sprintf("%s%03d", prefix, index))
	}
}

func (p *Panel) addManualButton(b *Button, manualGroup, prefix string, index int, isPiston bool) {
	number := p.r.IntReq(manualGroup, fmt.Sprintf("%s%03d", prefix, index), 1, 999)
	p.addButton(b, prefix, number, isPiston)
}

// createElement is GOGUIPanel::CreateGUIElement.
func (p *Panel) createElement(g string) control {
	typ := p.r.String(g, "Type", true, "")
	if b := p.organ.BuiltinButton(typ); b != nil {
		return p.newButton(b, b.IsPiston)
	}
	if l := p.organ.BuiltinLabel(typ); l != nil {
		return p.newLabel(l)
	}
	if e := p.organ.BuiltinEnclosure(typ); e != nil {
		return p.newEnclosure(e)
	}
	fail("Unknown SetterElement in section %s", g)
	return nil
}

func (p *Panel) manualIndex(g, key string) *Manual {
	o := p.organ
	return o.Manuals[p.r.IntReq(g, key, o.FirstManual, len(o.Manuals)-1)]
}

func pick(r *Reader, g, key string, items []*Button) *Button {
	return items[r.IntReq(g, key, 1, len(items))-1]
}

// load is GOGUIPanel::Load, then Layout.
func (p *Panel) load(group string) {
	r, o := p.r, p.organ
	isNewFormat := r.Int("Panel000", "NumberOfGUIElements", 0, 999, false, -1) >= 0
	var panelGroup, prefix string
	isMain := group == ""
	if isMain {
		p.name = o.Name
		if isNewFormat {
			panelGroup, prefix = "Panel000", "Panel000"
			p.name = r.String(panelGroup, "Name", false, p.name)
		} else {
			panelGroup, prefix = "Organ", ""
		}
	} else {
		panelGroup, prefix = group, group
		p.name = r.StringNotEmpty(panelGroup, "Name", true)
		p.groupName = r.String(panelGroup, "Group", false, "")
	}
	p.metrics = readMetrics(r, panelGroup)
	p.layout = &Layout{m: p.metrics}
	if !r.Bool(panelGroup, "HasPedals", true, false) {
		p.layout.manuals = append(p.layout.manuals, nil)
	}
	bg := &HW1BackgroundControl{}
	bg.init(p)
	p.addBackground(bg, "---")
	for i := 0; i < r.Int(panelGroup, "NumberOfImages", 0, 999, false, 0); i++ {
		c := &ImageControl{}
		c.init(p)
		p.add(c, fmt.Sprintf("%sImage%03d", prefix, i+1))
	}

	if isMain {
		for i, e := range o.Enclosures {
			if e.IsDisplayed(isNewFormat) {
				p.add(p.newEnclosure(e), fmt.Sprintf("Enclosure%03d", i+1))
			}
		}
		if !isNewFormat {
			for i := 0; i < r.Int(panelGroup, "NumberOfSetterElements", 0, 999, false, 0); i++ {
				g := fmt.Sprintf("SetterElement%03d", i+1)
				p.add(p.createElement(g), g)
			}
		}
		for i, b := range o.Tremulants {
			p.addButton(b, "Tremulant", i+1, false)
		}
		for i, b := range o.DivisionalCouplers {
			p.addButton(b, "DivisionalCoupler", i+1, false)
		}
		for i, b := range o.Generals {
			p.addButton(b, "General", i+1, true)
		}
		for i, b := range o.Pistons {
			p.addButton(b, "ReversiblePiston", i+1, true)
		}
		for i, b := range o.Switches {
			p.addButton(b, "Switch", i+1, false)
		}
		for _, m := range o.Manuals[o.FirstManual:] {
			if m.IsDisplayed {
				p.addManual(m, m.Group, len(p.layout.manuals))
			}
			for j, b := range m.Couplers {
				p.addManualButton(b, m.Group, "Coupler", j+1, false)
			}
			for j, b := range m.Stops {
				p.addManualButton(b, m.Group, "Stop", j+1, false)
			}
			for j, b := range m.Divs {
				p.addManualButton(b, m.Group, "Divisional", j+1, true)
			}
		}
	} else if !isNewFormat {
		p.loadOldFormatPanel(panelGroup, prefix)
	}

	if !isNewFormat {
		for i := 0; i < r.IntReq(panelGroup, "NumberOfLabels", 0, 999); i++ {
			p.add(p.newLabel(nil), fmt.Sprintf("%sLabel%03d", prefix, i+1))
		}
	}
	if isNewFormat {
		for i := 0; i < r.Int(panelGroup, "NumberOfGUIElements", 0, 999, false, 0); i++ {
			p.loadElement(fmt.Sprintf("%sElement%03d", panelGroup, i+1))
		}
	}

	p.layout.update()
	for _, c := range p.controls {
		c.layout()
	}
}

func (p *Panel) loadElement(g string) {
	r, o := p.r, p.organ
	switch typ := r.String(g, "Type", true, ""); typ {
	case "Divisional":
		p.add(p.newButton(pick(r, g, "Divisional", p.manualIndex(g, "Manual").Divs), true), g)
	case "Enclosure":
		e := o.Enclosures[r.IntReq(g, "Enclosure", 1, len(o.Enclosures))-1]
		p.add(p.newEnclosure(e), g)
	case "Tremulant":
		p.add(p.newButton(pick(r, g, "Tremulant", o.Tremulants), false), g)
	case "DivisionalCoupler":
		p.add(p.newButton(pick(r, g, "DivisionalCoupler", o.DivisionalCouplers), false), g)
	case "General":
		p.add(p.newButton(pick(r, g, "General", o.Generals), true), g)
	case "ReversiblePiston":
		p.add(p.newButton(pick(r, g, "ReversiblePiston", o.Pistons), true), g)
	case "Switch":
		p.add(p.newButton(pick(r, g, "Switch", o.Switches), false), g)
	case "Coupler":
		p.add(p.newButton(pick(r, g, "Coupler", p.manualIndex(g, "Manual").Couplers), false), g)
	case "Stop":
		p.add(p.newButton(pick(r, g, "Stop", p.manualIndex(g, "Manual").Stops), false), g)
	case "Label":
		p.add(p.newLabel(nil), g)
	case "Manual":
		p.addManual(p.manualIndex(g, "Manual"), g, len(p.layout.manuals))
	default:
		p.add(p.createElement(g), g)
	}
}

// loadOldFormatPanel is the non-main panel part of GOGUIPanel::Load for
// old-format ODFs.
func (p *Panel) loadOldFormatPanel(pg, prefix string) {
	r, o := p.r, p.organ
	refs := func(countKey, itemKey string, n int, add func(i int, g string)) {
		for i := 0; i < r.IntReq(pg, countKey, 0, n); i++ {
			k := r.IntReq(pg, fmt.Sprintf("%s%03d", itemKey, i+1), 1, n)
			add(k-1, fmt.Sprintf("%s%s%03d", prefix, itemKey, k))
		}
	}
	refs("NumberOfEnclosures", "Enclosure", len(o.Enclosures), func(i int, g string) {
		p.add(p.newEnclosure(o.Enclosures[i]), g)
	})
	for i := 0; i < r.Int(pg, "NumberOfSetterElements", 0, 999, false, 0); i++ {
		g := fmt.Sprintf("%sSetterElement%03d", prefix, i+1)
		p.add(p.createElement(g), g)
	}
	buttons := func(countKey, itemKey string, items []*Button, isPiston bool) {
		refs(countKey, itemKey, len(items), func(i int, g string) {
			p.add(p.newButton(items[i], isPiston), g)
		})
	}
	buttons("NumberOfTremulants", "Tremulant", o.Tremulants, false)
	buttons("NumberOfDivisionalCouplers", "DivisionalCoupler", o.DivisionalCouplers, false)
	buttons("NumberOfGenerals", "General", o.Generals, true)
	buttons("NumberOfReversiblePistons", "ReversiblePiston", o.Pistons, true)
	for i := 0; i < r.Int(pg, "NumberOfSwitches", 0, len(o.Switches), false, 0); i++ {
		k := r.IntReq(pg, fmt.Sprintf("Switch%03d", i+1), 1, len(o.Switches))
		p.add(p.newButton(o.Switches[k-1], false), fmt.Sprintf("%sSwitch%03d", prefix, k))
	}
	first := 1
	if r.Bool(pg, "HasPedals", true, false) {
		first = 0
	}
	for i := first; i <= r.IntReq(pg, "NumberOfManuals", 0, len(o.Manuals)-1); i++ {
		m := p.manualIndex(pg, fmt.Sprintf("Manual%03d", i))
		// the background takes the loop index here (sic)
		p.addManual(m, fmt.Sprintf("%sManual%03d", prefix, m.Number), i)
	}
	for _, kind := range []struct {
		name     string
		items    func(*Manual) []*Button
		isPiston bool
	}{
		{"Coupler", func(m *Manual) []*Button { return m.Couplers }, false},
		{"Stop", func(m *Manual) []*Button { return m.Stops }, false},
		{"Divisional", func(m *Manual) []*Button { return m.Divs }, true},
	} {
		for j := 0; j < r.IntReq(pg, "NumberOf"+kind.name+"s", 0, 999); j++ {
			m := p.manualIndex(pg, fmt.Sprintf("%s%03dManual", kind.name, j+1))
			items := kind.items(m)
			k := r.IntReq(pg, fmt.Sprintf("%s%03d", kind.name, j+1), 1, len(items))
			p.add(p.newButton(items[k-1], kind.isPiston), fmt.Sprintf("%s%s%03d", prefix, kind.name, j+1))
		}
	}
}

func (p *Panel) scene(index int) scene.Panel {
	sp := scene.Panel{Index: index, Name: p.name, GroupName: p.groupName,
		Width: p.metrics.ScreenW, Height: p.metrics.ScreenH, IsOpenAtStart: index == 0}
	for i, c := range p.controls {
		e := c.element()
		e.Index = i
		sp.Elements = append(sp.Elements, e)
	}
	return sp
}

// Build reads an organ (.organ or .orgue) and returns the scene of the
// panels its ODF defines (the main panel and Panel001..NumberOfPanels),
// with the images it refers to. imagesDir is GrandOrgue's src/images.
func Build(organPath, imagesDir string) (sc *scene.Scene, cache *ImageCache, err error) {
	files, err := OpenFiles(organPath)
	if err != nil {
		return nil, nil, err
	}
	defer files.Close()
	defer func() {
		if rec := recover(); rec != nil {
			odfErr, ok := rec.(*Error)
			if !ok {
				panic(rec)
			}
			err = odfErr
		}
	}()
	data, err := files.Read(files.Organ)
	if err != nil {
		return nil, nil, err
	}
	r := ParseODF(data)
	organ := LoadOrgan(r, LoadBuiltins())
	face, err := textmeasure.LoadFace(textmeasure.DefaultFace)
	if err != nil {
		return nil, nil, err
	}
	cache = NewImageCache(files, imagesDir)
	sc = &scene.Scene{Format: scene.Format, Organ: organ.Name, FontScale: face.FontScale()}
	for i := 0; i <= organ.NPanels; i++ {
		p := &Panel{organ: organ, r: r, cache: cache, fontScale: sc.FontScale}
		group := ""
		if i > 0 {
			group = fmt.Sprintf("Panel%03d", i)
		}
		p.load(group)
		sc.Panels = append(sc.Panels, p.scene(i))
	}
	for i, img := range cache.Images {
		b := img.Image.Bounds()
		sc.Images = append(sc.Images, scene.ImageInfo{ID: i, Source: img.Source, Mask: img.Mask,
			IsBuiltIn: len(img.Source) > len(BitmapPrefix) && img.Source[:len(BitmapPrefix)] == BitmapPrefix,
			Width:     b.Dx(), Height: b.Dy(), HasAlpha: img.HasAlpha,
			File: fmt.Sprintf("images/%04d.png", i)})
	}
	return sc, cache, nil
}

// Write builds the scene of an organ into dir (scene.json and images/).
func Write(organPath, imagesDir, dir string) (*scene.Scene, error) {
	sc, cache, err := Build(organPath, imagesDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		return nil, err
	}
	for i, img := range cache.Images {
		if err := img.SavePNG(filepath.Join(dir, sc.Images[i].File)); err != nil {
			return nil, err
		}
	}
	return sc, sc.Save(dir)
}
