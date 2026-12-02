// Package shell is the console screen around a panel: a bar at the top
// with the organ and the panel shown, menus to pick another of either, a
// status line for the engine's messages, and the panel itself
// (console.View) below.
//
// All methods run on the window's goroutine (wl.Window.Run, or Do from
// another goroutine). Loading an organ runs in its own goroutine and comes
// back through Async.
package shell

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"sort"
	"strings"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/nebuloss/bourdon/ui/internal/console"
	"github.com/nebuloss/bourdon/ui/internal/engine"
	"github.com/nebuloss/bourdon/ui/internal/render"
	"github.com/nebuloss/bourdon/ui/internal/scene"
	"github.com/nebuloss/bourdon/ui/internal/textmeasure"
	"github.com/nebuloss/bourdon/ui/internal/theme"
)

// the colours, set from the theme (colours.go)
var (
	barColour, buttonColour, pressedColour, menuColour, currentColour color.RGBA
	textColour, dimTextColour, errorColour, separatorColor            color.RGBA
)

// a tap that moves less than this is not a drag
const tapSlop = 12

type menuKind int

const (
	noMenu menuKind = iota
	organMenu
	panelMenu
	settingsMenu
)

type menuItem struct {
	label     string
	detail    string // a line under the label
	isEnabled bool
	isCurrent bool
	choose    func()
}

// target is what a pointer press started on.
type target int

const (
	targetNone target = iota
	targetConsoleButton
	targetSnack
	targetOrganButton
	targetSettingsButton
	targetMenu
	targetPanel
)

// Shell is the console screen.
type Shell struct {
	eng       *engine.Engine // nil: a scene without engine (bourdon -odf)
	withSound bool
	// Async runs f on the window's goroutine later (wl.Window.Do).
	Async func(f func())
	// Invalidate is told which screen rects changed.
	Invalidate func(image.Rectangle)
	// Log receives what is worth a line in the journal.
	Log func(format string, args ...any)

	screen       *image.RGBA
	bar, content image.Rectangle
	// the tabs of the bar
	consoleButton, organButton, settingsButton image.Rectangle
	face                                       font.Face
	ascent, descent                            int
	// the settings screen draws in these sizes, clipped to clip
	titleFace, bodyFace, smallFace face
	clip                           image.Rectangle

	sc         *scene.Scene
	r          *render.Renderer
	generation uint64
	panel      int
	view       *console.View
	isLoading  bool
	isModified bool
	// automatic saving (autosave.go)
	SaveDelay time.Duration
	saveTimer *time.Timer
	// a stop moved: GrandOrgue does not count it as a change, but the
	// registration is kept when the organ starts as left
	isRegistrationChanged bool
	lastSaved             time.Time
	message               string
	isError               bool
	messageID             int // which message a timer hides

	menu        menuKind
	items       []menuItem
	pressed     target
	pressX      float64
	pressY      float64
	pressOffset int
	isDragging  bool

	ld         loading          // while an organ loads
	loadingKey string           // the organ of the engine list loading (organKey)
	settings   *engine.Settings // while the settings are shown
	meters     []float64
	sv         settingsView
	prefs      prefs
}

// New makes the screen for an engine (nil for a scene without one).
func New(eng *engine.Engine, withSound bool) *Shell {
	p := loadPrefs()
	applyScheme(theme.New(p.Colour))
	s := &Shell{eng: eng, withSound: withSound, prefs: p, SaveDelay: defaultSaveDelay,
		Async:      func(f func()) { f() },
		Invalidate: func(image.Rectangle) {},
		Log:        func(format string, args ...any) { fmt.Fprintf(os.Stderr, format+"\n", args...) }}
	if eng != nil && !p.MemoryDefaults {
		if err := eng.Set("losslessCompression", "1"); err == nil {
			s.prefs.MemoryDefaults = true
			s.savePrefs()
		}
	}
	return s
}

// SetScene shows a scene: its first panel, or the one asked for.
func (s *Shell) SetScene(sc *scene.Scene, imgs []*image.NRGBA, panel int) {
	s.sc = sc
	s.r = render.NewWithImages(sc, imgs, render.Options{})
	if s.eng != nil {
		s.generation = s.eng.Generation()
	}
	s.isModified = false
	if panel < 0 || panel >= len(sc.Panels) {
		panel = 0
	}
	s.showPanel(panel)
}

func (s *Shell) showPanel(panel int) {
	if s.sc == nil || panel < 0 || panel >= len(s.sc.Panels) {
		return
	}
	s.panel = panel
	s.view = console.New(&s.sc.Panels[panel], s.r)
	s.view.IsModern = s.isModern()
	s.view.OnAction = func(a string) { s.Log("bourdon: action: %s", a) }
	if s.eng != nil {
		eng := s.eng
		kinds := map[console.PointerKind]engine.MouseKind{
			console.Down: engine.Press, console.Move: engine.Drag, console.Up: engine.Release}
		s.view.Send = func(kind console.PointerKind, x, y int) {
			eng.Mouse(panel, kinds[kind], x, y, 0)
		}
	}
	if s.screen != nil {
		s.layoutView()
		s.drawBar()
	}
}

func (s *Shell) layoutView() {
	if s.isLoading {
		s.drawLoading()
		return
	}
	if s.view == nil || s.menu != noMenu {
		return
	}
	s.view.Invalidate = func(r image.Rectangle) {
		// the panel redrew under the message: it goes on top again
		if s.message != "" && r.Overlaps(s.snackRect()) {
			s.drawSnack()
		}
		s.Invalidate(r)
	}
	s.view.Resize(s.screen.SubImage(s.content).(*image.RGBA))
}

// Resize lays the screen out on a new image and draws all of it.
func (s *Shell) Resize(screen *image.RGBA) {
	s.screen = screen
	r := screen.Rect
	barH := max(48, r.Dy()/18)
	s.bar = image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+barH)
	s.content = image.Rect(r.Min.X, s.bar.Max.Y, r.Max.X, r.Max.Y)
	gap := barH / 8
	// three tabs across the bar, the console's twice as wide (the organ
	// and the panel shown)
	unitW := (r.Dx() - 4*gap) / 4
	tab := func(x, w int) image.Rectangle { return image.Rect(x, s.bar.Min.Y+gap, x+w, s.bar.Max.Y-gap) }
	s.consoleButton = tab(r.Min.X+gap, 2*unitW)
	s.organButton = tab(s.consoleButton.Max.X+gap, unitW)
	s.settingsButton = tab(s.organButton.Max.X+gap, r.Max.X-gap-s.organButton.Max.X-gap)
	s.loadFace(float64(barH) * 0.4)
	s.titleFace = newFace(float64(barH) * 0.62)
	s.bodyFace = newFace(float64(barH) * 0.45)
	s.smallFace = newFace(float64(barH) * 0.34)
	s.clip = r
	draw.Draw(screen, s.content, image.NewUniform(color.Black), image.Point{}, draw.Src)
	s.drawBar()
	if s.menu != noMenu {
		s.drawMenu()
	} else {
		s.layoutView()
	}
	s.Invalidate(r)
}

func (s *Shell) loadFace(px float64) {
	tf, err := textmeasure.LoadFace(textmeasure.DefaultFace)
	if err != nil {
		panic(err)
	}
	parsed, err := opentype.Parse(tf.Data)
	if err != nil {
		panic(err)
	}
	s.face, err = opentype.NewFace(parsed, &opentype.FaceOptions{Size: px, DPI: 72,
		Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	}
	m := s.face.Metrics()
	s.ascent, s.descent = m.Ascent.Ceil(), m.Descent.Ceil()
}

// fit shortens a text to a width, with an ellipsis.
func (s *Shell) fit(text string, width int) string {
	if font.MeasureString(s.face, text).Ceil() <= width {
		return text
	}
	runes := []rune(text)
	for n := len(runes) - 1; n > 0; n-- {
		t := string(runes[:n]) + "\u2026"
		if font.MeasureString(s.face, t).Ceil() <= width {
			return t
		}
	}
	return ""
}

// label draws a text in a rect, vertically centred, from its left side
// with a margin (or centred when centre is set).
func (s *Shell) label(r image.Rectangle, text string, c color.Color, centre bool) {
	margin := r.Dy() / 3
	text = s.fit(text, r.Dx()-2*margin)
	x := r.Min.X + margin
	if centre {
		x = r.Min.X + (r.Dx()-font.MeasureString(s.face, text).Ceil())/2
	}
	y := r.Min.Y + (r.Dy()+s.ascent-s.descent)/2
	d := font.Drawer{Dst: s.screen, Src: image.NewUniform(c), Face: s.face, Dot: fixed.P(x, y)}
	d.DrawString(text)
}

func (s *Shell) fill(r image.Rectangle, c color.Color) {
	draw.Draw(s.screen, r, image.NewUniform(c), image.Point{}, draw.Src)
}

func (s *Shell) drawBar() {
	if s.screen == nil {
		return
	}
	s.fill(s.bar, barColour)
	s.fill(image.Rect(s.bar.Min.X, s.bar.Max.Y-1, s.bar.Max.X, s.bar.Max.Y), lineColour)
	organ, panel := "No organ loaded", ""
	if s.sc != nil {
		organ = s.sc.Organ
		panel = s.panelName(s.panel)
	}
	if s.isLoading {
		organ, panel = s.ld.name, ""
	}
	for _, b := range []struct {
		r         image.Rectangle
		t         target
		m         menuKind
		title     string
		detail    string
		isEnabled bool
	}{
		{s.consoleButton, targetConsoleButton, noMenu, "Console", consoleDetail(organ, panel), s.sc != nil},
		{s.organButton, targetOrganButton, organMenu, "Organs", "", s.eng != nil},
		{s.settingsButton, targetSettingsButton, settingsMenu, "Settings", "", s.eng != nil},
	} {
		isShown := s.menu == b.m || (b.m == noMenu && s.menu == panelMenu)
		s.drawTab(b.r, b.title, b.detail, s.pressed == b.t, isShown, b.isEnabled && !s.isLoading)
	}
	s.Invalidate(s.bar)
}

func (s *Shell) drawMenu() {
	if s.menu == settingsMenu {
		s.drawSettings()
	} else {
		s.drawPicker()
	}
	if s.message != "" {
		s.drawSnack()
	}
}

func (s *Shell) openMenu(kind menuKind) {
	s.items = nil
	switch kind {
	case organMenu:
		organs, err := s.eng.Organs()
		if err != nil {
			s.setMessage(err.Error(), true)
			return
		}
		sort.SliceStable(organs, func(i, j int) bool { return organs[i].LastUse > organs[j].LastUse })
		for _, o := range organs {
			label, detail := o.ChurchName, o.OrganBuilder
			if o.RecordingDetail != "" {
				detail = strings.TrimPrefix(detail+", "+o.RecordingDetail, ", ")
			}
			if !o.IsUsable {
				detail = "Missing: its files are gone"
			}
			index := o.Index
			s.items = append(s.items, menuItem{label: label, detail: detail, isEnabled: o.IsUsable,
				isCurrent: o.IsLoaded, choose: func() { s.LoadOrgan(index) }})
		}
		if len(s.items) == 0 {
			s.items = append(s.items, menuItem{label: "No organ installed"})
		}
	case panelMenu:
		for i := range s.sc.Panels {
			s.items = append(s.items, menuItem{label: s.panelName(i), isEnabled: true,
				isCurrent: i == s.panel, choose: func() { s.showPanel(i) }})
		}
	case settingsMenu:
		if !s.openSettings() {
			return
		}
	}
	s.menu = kind
	if kind != settingsMenu {
		s.sv = settingsView{offset: s.pickerOffset(), section: s.sv.section}
	}
	s.drawMenu()
	s.drawBar()
}

func (s *Shell) closeMenu() {
	if s.menu == noMenu {
		return
	}
	s.stopSettings()
	s.menu = noMenu
	s.items = nil
	s.fill(s.content, color.Black)
	s.Invalidate(s.content)
	s.layoutView()
	s.drawBar()
}

// LoadOrgan loads an organ of the engine's list in the background.
func (s *Shell) LoadOrgan(index int) { s.loadOrgan(index, 0) }

func (s *Shell) loadOrgan(index, panel int) {
	if s.eng == nil || s.isLoading {
		return
	}
	name, key := "Organ", ""
	if organs, err := s.eng.Organs(); err == nil {
		for _, o := range organs {
			if o.Index == index {
				name, key = o.ChurchName, organKey(o)
			}
		}
	}
	// written before: a load that kills the console is not retried
	s.prefs.LoadingOrgan = key
	s.savePrefs()
	s.loadingKey = key
	eng, withSound := s.eng, s.withSound
	s.StartLoad(name, panel, func() error { return eng.LoadOrgan(index, withSound) })
}

// Load runs load (Engine.Load or LoadOrgan) and returns the new scene and
// its images.
func Load(eng *engine.Engine, load func() error) (*scene.Scene, []*image.NRGBA, error) {
	if err := load(); err != nil {
		return nil, nil, err
	}
	sc, err := eng.Scene()
	if err != nil {
		return nil, nil, err
	}
	imgs, err := eng.Images(sc)
	if err != nil {
		return nil, nil, err
	}
	return sc, imgs, nil
}

// HandleEvents applies what the engine reports.
func (s *Shell) HandleEvents(events []engine.Event) {
	for _, ev := range events {
		switch ev.Type {
		case "element":
			if s.sc == nil || ev.Generation != s.generation || ev.Element == nil ||
				ev.Panel < 0 || ev.Panel >= len(s.sc.Panels) {
				continue
			}
			p := &s.sc.Panels[ev.Panel]
			i := ev.Element.Index
			if i < 0 || i >= len(p.Elements) {
				continue
			}
			if ev.Element.Kind == "button" && s.prefs.StartWith == "last" {
				s.isRegistrationChanged = true
				s.scheduleSave()
			}
			if ev.Panel == s.panel && s.view != nil && s.menu == noMenu {
				s.view.UpdateElement(ev.Element)
			} else {
				p.Elements[i] = *ev.Element
			}
		case "message":
			s.Log("bourdon: %s: %s %s", ev.Level, ev.Title, ev.Text)
			if ev.Level == "error" || ev.Level == "warning" {
				s.setMessage(ev.Text, ev.Level == "error")
			}
		case "modified":
			if ev.Generation == s.generation {
				s.isModified = ev.IsModified
				if ev.IsModified {
					s.scheduleSave()
				}
				s.drawBar()
			}
			s.refreshSettings()
		case "settings":
			s.refreshSettings()
		case "meters":
			s.updateMeters(ev.Values)
		case "keyboardAssigned":
			s.keyboardAssigned(ev)
		case "keyPlayed":
			s.keyPlayed(ev)
		case "command":
			s.Log("bourdon: command %s (ignored on the console)", ev.Name)
		}
	}
}

func (s *Shell) hit(x, y float64) target {
	p := image.Pt(int(x), int(y))
	switch {
	case s.message != "" && p.In(s.snackRect()):
		return targetSnack
	case p.In(s.consoleButton):
		return targetConsoleButton
	case p.In(s.organButton):
		return targetOrganButton
	case p.In(s.settingsButton):
		return targetSettingsButton
	case p.In(s.content) && s.menu != noMenu:
		return targetMenu
	case p.In(s.content):
		return targetPanel
	}
	return targetNone
}

// Pointer handles a press, a move while pressed or a release, in screen
// coordinates.
func (s *Shell) Pointer(kind console.PointerKind, x, y float64) {
	if s.screen == nil {
		return
	}
	if kind == console.Down {
		s.pressed = s.hit(x, y)
		s.pressX, s.pressY, s.pressOffset, s.isDragging = x, y, s.sv.offset, false
	}
	// the settings screen handles its own taps and drags
	if s.isLoading && s.pressed == targetPanel {
		s.loadingPointer(kind, x, y)
		if kind == console.Up {
			s.pressed = targetNone
		}
		return
	}
	if s.pressed == targetMenu && s.menu != noMenu {
		s.menuPointer(kind, x, y)
		if kind == console.Up {
			s.pressed = targetNone
		}
		return
	}
	switch kind {
	case console.Down:
		switch s.pressed {
		case targetPanel:
			if s.view != nil && !s.isLoading {
				s.view.Pointer(kind, x, y)
			}
		case targetConsoleButton, targetOrganButton, targetSettingsButton:
			s.drawBar()
		}
	case console.Move:
		switch s.pressed {
		case targetPanel:
			if s.view != nil && !s.isLoading {
				s.view.Pointer(kind, x, y)
			}
		}
	case console.Up:
		pressed := s.pressed
		s.pressed = targetNone
		released := s.hit(x, y)
		switch pressed {
		case targetSnack:
			if released == targetSnack {
				s.setMessage("", false)
			}
		case targetPanel:
			if s.view != nil {
				s.view.Pointer(kind, x, y)
			}
		case targetConsoleButton, targetOrganButton, targetSettingsButton:
			// a tab shows its screen; the tab already shown stays, but the
			// console's opens the list of panels (and closes it)
			kind := map[target]menuKind{targetConsoleButton: noMenu, targetOrganButton: organMenu,
				targetSettingsButton: settingsMenu}[pressed]
			if pressed == targetConsoleButton && s.menu == noMenu && s.sc != nil && len(s.sc.Panels) > 1 {
				kind = panelMenu
			}
			isEnabled := s.sc != nil
			if pressed == targetOrganButton || pressed == targetSettingsButton {
				isEnabled = s.eng != nil
			}
			switch {
			case released != pressed || s.isLoading || !isEnabled || s.menu == kind:
				s.drawBar()
			case kind == noMenu:
				s.closeMenu()
			default:
				s.closeMenu()
				s.openMenu(kind)
			}
		}
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// drawTab draws a tab of the bar: its title, and a detail after it (the
// panel shown, for the console). The tab shown is lit and underlined.
func (s *Shell) drawTab(r image.Rectangle, title, detail string, isPressed, isShown, isEnabled bool) {
	u := r.Dy()
	switch {
	case isPressed:
		s.round(r, u/2, controlPressed)
	case isShown:
		s.round(r, u/2, selectedColour)
	}
	tc, dc := color.Color(subTextColour), color.Color(dimTextColour)
	if isShown {
		tc, dc = onSelectedColour, onSelectedColour
	}
	if !isEnabled {
		tc, dc = dimTextColour, dimTextColour
	}
	f := face{Face: s.face, ascent: s.ascent, descent: s.descent}
	in := image.Rect(r.Min.X+u/3, r.Min.Y, r.Max.X-u/3, r.Max.Y)
	if detail == "" {
		s.text(f, in, title, tc, alignCentre)
		return
	}
	// the title and the detail after it, centred together
	gap := u / 3
	tw := textWidth(f, title)
	detail = fitText(f, detail, in.Dx()-tw-gap)
	x := in.Min.X + (in.Dx()-tw-gap-textWidth(f, detail))/2
	s.text(f, image.Rect(x, in.Min.Y, x+tw, in.Max.Y), title, tc, alignLeft)
	s.text(f, image.Rect(x+tw+gap, in.Min.Y, in.Max.X, in.Max.Y), detail, dc, alignLeft)
}

// consoleDetail is what the console tab says: the organ, the panel shown
// (the main one goes without saying) and the sign of its list.
func consoleDetail(organ, panel string) string {
	if panel == "" || panel == "Main console" {
		return organ + "  \u25be"
	}
	return organ + ", " + panel + "  \u25be"
}
