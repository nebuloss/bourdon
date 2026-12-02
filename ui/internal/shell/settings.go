package shell

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"

	"github.com/nebuloss/bourdon/ui/internal/console"
	"github.com/nebuloss/bourdon/ui/internal/engine"
	"github.com/nebuloss/bourdon/ui/internal/theme"
)

// The settings screen: the sections on the left, the settings of the one
// chosen on the right, grouped in cards. A list of values (temperaments,
// audio devices) opens in place of the section, with a way back.

var (
	sidebarColour, paneColour, cardColour, controlColour, controlPressed color.RGBA
	accentColour, accentPressed, onAccentColour, selectedColour          color.RGBA
	onSelectedColour, lineColour, subTextColour, goodColour              color.RGBA
	meterColour, meterHotColour, meterClipColor, meterBgColour           color.RGBA
	swatchColours                                                        map[string]color.RGBA
)

// the values offered for the settings chosen among a few
var (
	sampleRates       = []int{44100, 48000, 96000}
	samplesPerBuffers = []int{64, 128, 256, 512, 1024}
)

// how long a keyboard shows as playing after its last key
const playedTime = 1500 * time.Millisecond

type section int

const (
	soundSection section = iota
	tuningSection
	keyboardsSection
	organSection
	displaySection
)

var sectionNames = [...]string{"Sound", "Tuning", "Keyboards", "Organ", "Display"}

// listItem is a value of a list.
type listItem struct {
	label, detail string
	isCurrent     bool
	choose        func()
}

// settingsList is a list of values shown in place of a section.
type settingsList struct {
	title string
	items []listItem
}

// hit is a part of the settings screen that does something when tapped.
type hit struct {
	name string
	r    image.Rectangle
	tap  func()
}

// settingsView is the state of the settings screen.
type settingsView struct {
	section section
	list    *settingsList
	offset  int // pixels the pane is scrolled
	height  int // of what the pane shows, scrolled or not
	side    image.Rectangle
	pane    image.Rectangle
	hits    []hit
	pressed string // the hit under the finger
	meter   image.Rectangle
	played  map[string]time.Time // MIDI device: last key
	// sliders drawn, and the one dragged with its value meanwhile
	sliders   map[string]sliderTrack
	dragging  string
	dragValue int
}

// loadSettings reads the settings from the engine, and turns the meters
// on the first time.
func (s *Shell) loadSettings() bool {
	if s.eng == nil {
		return false
	}
	settings, err := s.eng.Settings(false)
	if err != nil {
		s.setMessage(err.Error(), true)
		return false
	}
	if s.settings == nil {
		if err := s.eng.Set("meters", "1"); err != nil {
			s.Log("bourdon: %v", err)
		}
	}
	s.settings = settings
	return true
}

// openSettings shows the settings, on the section seen last.
func (s *Shell) openSettings() bool {
	if !s.loadSettings() {
		return false
	}
	s.sv = settingsView{section: s.sv.section, played: map[string]time.Time{}}
	return true
}

// stopSettings turns the meters off when the settings close, and stops
// waiting for a keyboard to assign (a key played later would assign it
// unseen).
func (s *Shell) stopSettings() {
	if s.settings != nil && s.eng != nil {
		if err := s.eng.Set("meters", "0"); err != nil {
			s.Log("bourdon: %v", err)
		}
		if s.settings.LearningManual >= 0 {
			if err := s.eng.Set("learnKeyboard", "-1"); err != nil {
				s.Log("bourdon: %v", err)
			}
		}
	}
	s.settings, s.meters = nil, nil
	s.sv.list = nil
}

// refreshSettings reads the settings again and redraws them.
func (s *Shell) refreshSettings() {
	if s.menu != settingsMenu || !s.loadSettings() {
		return
	}
	s.drawSettings()
}

// set changes a setting; the engine's settings event redraws them.
func (s *Shell) set(name, value string) {
	if err := s.eng.Set(name, value); err != nil {
		s.setMessage(err.Error(), true)
	}
}

func (s *Shell) setInt(name string, value int) { s.set(name, strconv.Itoa(value)) }

// stepper makes the minus and plus of a numeric setting.
func (s *Shell) stepperFuncs(name string, value, step, lo, hi int) (minus, plus func()) {
	return func() { s.setInt(name, max(lo, value-step)) },
		func() { s.setInt(name, min(hi, value+step)) }
}

// unit is the size everything on the screen is measured in: the height of
// the bar.
func (s *Shell) unit() int { return s.bar.Dy() }

func (s *Shell) addHit(name string, r image.Rectangle, tap func()) {
	if r = r.Intersect(s.clip); !r.Empty() {
		s.sv.hits = append(s.sv.hits, hit{name: name, r: r, tap: tap})
	}
}

// hitAt is the name of what is at a point, the last drawn on top.
func (s *Shell) hitAt(p image.Point) string {
	for i := len(s.sv.hits) - 1; i >= 0; i-- {
		if p.In(s.sv.hits[i].r) {
			return s.sv.hits[i].name
		}
	}
	return ""
}

func (s *Shell) isPressed(name string) bool { return name != "" && s.sv.pressed == name }

func (s *Shell) maxSettingsOffset() int { return max(0, s.sv.height-s.sv.pane.Dy()) }

// drawSettings draws the whole settings screen.
func (s *Shell) drawSettings() {
	if s.screen == nil || s.settings == nil {
		return
	}
	u := s.unit()
	c := s.content
	s.sv.side = image.Rect(c.Min.X, c.Min.Y, c.Min.X+max(u*6, c.Dx()*26/100), c.Max.Y)
	s.sv.pane = image.Rect(s.sv.side.Max.X, c.Min.Y, c.Max.X, c.Max.Y)
	s.sv.hits = s.sv.hits[:0]
	s.sv.meter = image.Rectangle{}
	s.sv.sliders = map[string]sliderTrack{}

	s.clip = s.sv.side
	s.drawSidebar()

	s.clip = s.sv.pane
	s.fillClipped(s.sv.pane, paneColour)
	m := u / 2
	p := &page{s: s, x0: s.sv.pane.Min.X + m, x1: s.sv.pane.Max.X - m,
		y: s.sv.pane.Min.Y + m - s.sv.offset}
	p.x1 = min(p.x1, p.x0+u*26) // lines that stay readable on a wide screen
	start := p.y
	switch {
	case s.sv.list != nil:
		s.drawList(p)
	case s.sv.section == soundSection:
		s.drawSound(p)
	case s.sv.section == keyboardsSection:
		s.drawKeyboards(p)
	case s.sv.section == tuningSection:
		s.drawTuning(p)
	case s.sv.section == organSection:
		s.drawOrgan(p)
	case s.sv.section == displaySection:
		s.drawDisplay(p)
	}
	s.sv.height = p.y - start + m
	s.clip = s.screen.Rect
	if s.sv.offset > s.maxSettingsOffset() {
		s.sv.offset = s.maxSettingsOffset()
		s.drawSettings()
		return
	}
	s.Invalidate(c)
}

func (s *Shell) drawSidebar() {
	u := s.unit()
	side := s.sv.side
	s.fillClipped(side, sidebarColour)
	m := u / 2
	s.text(s.titleFace, image.Rect(side.Min.X+m, side.Min.Y+m/2, side.Max.X-m, side.Min.Y+m/2+u*3/2),
		"Settings", textColour, alignLeft)
	y := side.Min.Y + m/2 + u*3/2 + m/2
	eh := u * 17 / 10
	for i, name := range sectionNames {
		r := image.Rect(side.Min.X+m/2, y, side.Max.X-m/2, y+eh)
		sec := section(i)
		hitName := "section:" + name
		switch {
		case s.isPressed(hitName):
			s.round(r, u/4, controlPressed)
		case sec == s.sv.section:
			s.round(r, u/4, selectedColour)
			s.round(image.Rect(r.Min.X, r.Min.Y+eh/4, r.Min.X+u/12, r.Max.Y-eh/4), u/24, accentColour)
		}
		in := image.Rect(r.Min.X+m, r.Min.Y, r.Max.X-m, r.Max.Y)
		th, sh := s.bodyFace.height(), s.smallFace.height()
		top := r.Min.Y + (eh-th-sh-u/10)/2
		nameColour := color.Color(textColour)
		if sec == s.sv.section {
			nameColour = onSelectedColour
		}
		s.text(s.bodyFace, image.Rect(in.Min.X, top, in.Max.X-u/2, top+th), name, nameColour, alignLeft)
		s.text(s.smallFace, image.Rect(in.Min.X, top+th+u/10, in.Max.X-u/2, top+th+u/10+sh),
			s.sectionSummary(sec), subTextColour, alignLeft)
		s.text(s.titleFace, image.Rect(in.Max.X-u/2, r.Min.Y, in.Max.X, r.Max.Y), "\u203a", subTextColour, alignRight)
		s.addHit(hitName, r, func() {
			s.sv.section, s.sv.list, s.sv.offset = sec, nil, 0
		})
		y += eh + u/6
	}
}

func (s *Shell) temperamentTitle() string {
	st := s.settings
	for _, t := range st.Temperaments {
		if t.Name == st.Temperament && t.Title != "" {
			return t.Title
		}
	}
	return st.Temperament
}

func (s *Shell) audioDeviceName() string {
	st := s.settings
	if st.AudioDevice >= 0 && st.AudioDevice < len(st.AudioDevices) {
		return st.AudioDevices[st.AudioDevice].Name
	}
	return "Default device"
}

// audioState is the state of the sound, as words and a colour.
func (s *Shell) audioState() (string, color.Color) {
	st := s.settings
	switch {
	case !st.WithSound:
		return "Off (panels only)", subTextColour
	case st.IsPlaying:
		return "Playing", goodColour
	case st.IsAudioOpen:
		return "Open", textColour
	case st.AudioError != "":
		return st.AudioError, errorColour
	}
	return "Not open", subTextColour
}

func (s *Shell) sectionSummary(sec section) string {
	st := s.settings
	switch sec {
	case soundSection:
		state, _ := s.audioState()
		if st.IsLoaded {
			return fmt.Sprintf("%d dB, %s", st.Volume, strings.ToLower(state))
		}
		return state
	case tuningSection:
		if st.IsLoaded {
			if st.Transpose != 0 {
				return s.temperamentTitle() + ", transposed " + transposeText(st.Transpose)
			}
			return s.temperamentTitle()
		}
		return "Transpose " + transposeText(st.Transpose)
	case keyboardsSection:
		if !st.IsLoaded {
			return "No organ loaded"
		}
		if st.LearningManual >= 0 {
			return "Waiting for a key\u2026"
		}
		n := 0
		for _, m := range st.Manuals {
			if len(m.Keyboards) > 0 {
				n++
			}
		}
		return fmt.Sprintf("%d of %d manuals played", n, len(st.Manuals))
	case displaySection:
		return s.displaySummary()
	case organSection:
		switch {
		case !st.IsLoaded:
			return "No organ loaded"
		}
		return "Saved automatically"
	}
	return ""
}

func transposeText(v int) string {
	if v == 0 {
		return "none"
	}
	return fmt.Sprintf("%+d", v)
}

func releaseText(ms int) string {
	if ms == 0 {
		return "As recorded"
	}
	return fmt.Sprintf("%d ms", ms)
}

// page lays out the pane from top to bottom.
type page struct {
	s      *Shell
	x0, x1 int
	y      int
}

// title is the heading of a page, with a line under it.
func (p *page) title(text, sub string) {
	s, u := p.s, p.s.unit()
	h := s.titleFace.height() + u/4
	s.text(s.titleFace, image.Rect(p.x0, p.y, p.x1, p.y+h), text, textColour, alignLeft)
	p.y += h
	if sub != "" {
		h = s.smallFace.height() + u/8
		s.text(s.smallFace, image.Rect(p.x0, p.y, p.x1, p.y+h), sub, subTextColour, alignLeft)
		p.y += h
	}
	p.y += u / 2
}

// heading names a group of cards.
func (p *page) heading(text string) {
	s, u := p.s, p.s.unit()
	p.y += u / 4
	h := s.smallFace.height() + u/4
	s.text(s.smallFace, image.Rect(p.x0+u/4, p.y, p.x1, p.y+h), strings.ToUpper(text), subTextColour, alignLeft)
	p.y += h
}

// note is a line of explanation.
func (p *page) note(text string, c color.Color) {
	s, u := p.s, p.s.unit()
	h := s.bodyFace.height() + u/3
	s.text(s.bodyFace, image.Rect(p.x0+u/4, p.y, p.x1, p.y+h), text, c, alignLeft)
	p.y += h + u/4
}

// row is a setting in a card: its name and a line of help on the left,
// its control on the right. A row with tap opens something.
type row struct {
	label, help string
	value       string      // for rows that open a list: the current value
	valueColour color.Color // of the value, text colour if nil
	control     func(r image.Rectangle)
	name        string
	tap         func()
	isCurrent   bool
	isChoice    bool // a value of a list: no arrow
}

// card draws rows in a card.
func (p *page) card(rows []row) {
	s, u := p.s, p.s.unit()
	rh := u * 16 / 10
	card := image.Rect(p.x0, p.y, p.x1, p.y+rh*len(rows))
	s.round(card, u/4, cardColour)
	pad := u / 2
	for i, r := range rows {
		rr := image.Rect(card.Min.X, card.Min.Y+i*rh, card.Max.X, card.Min.Y+(i+1)*rh)
		if r.tap != nil {
			bg := color.Color(nil)
			switch {
			case s.isPressed(r.name):
				bg = controlPressed
			case r.isCurrent:
				bg = selectedColour
			}
			if bg != nil {
				// the corners of the card stay round
				inner := rr
				if i == 0 || i == len(rows)-1 {
					s.round(inner, u/4, bg)
					if i == 0 && len(rows) > 1 {
						s.fillClipped(image.Rect(inner.Min.X, inner.Max.Y-u/4, inner.Max.X, inner.Max.Y), bg)
					}
					if i == len(rows)-1 && len(rows) > 1 {
						s.fillClipped(image.Rect(inner.Min.X, inner.Min.Y, inner.Max.X, inner.Min.Y+u/4), bg)
					}
				} else {
					s.fillClipped(inner, bg)
				}
			}
			s.addHit(r.name, rr, r.tap)
		}
		if i > 0 {
			s.fillClipped(image.Rect(rr.Min.X+pad, rr.Min.Y, rr.Max.X-pad, rr.Min.Y+1), lineColour)
		}
		labelW := rr.Dx() * 2 / 5
		if r.control == nil {
			labelW = rr.Dx() * 3 / 5
		}
		left := image.Rect(rr.Min.X+pad, rr.Min.Y, rr.Min.X+labelW, rr.Max.Y)
		if r.help == "" {
			s.text(s.bodyFace, left, r.label, textColour, alignLeft)
		} else {
			th, sh := s.bodyFace.height(), s.smallFace.height()
			top := rr.Min.Y + (rh-th-sh-u/12)/2
			s.text(s.bodyFace, image.Rect(left.Min.X, top, left.Max.X, top+th), r.label, textColour, alignLeft)
			s.text(s.smallFace, image.Rect(left.Min.X, top+th+u/12, rr.Max.X-pad, top+th+u/12+sh),
				r.help, subTextColour, alignLeft)
		}
		right := image.Rect(rr.Min.X+labelW, rr.Min.Y, rr.Max.X-pad, rr.Max.Y)
		if r.value != "" {
			c := r.valueColour
			if c == nil {
				c = textColour
			}
			if r.tap != nil && !r.isChoice {
				s.text(s.titleFace, image.Rect(right.Max.X-u/2, rr.Min.Y, right.Max.X, rr.Max.Y),
					"\u203a", subTextColour, alignRight)
				right.Max.X -= u * 3 / 4
			}
			s.text(s.bodyFace, right, r.value, c, alignRight)
		}
		if r.control != nil {
			r.control(right)
		}
	}
	p.y = card.Max.Y + u/2
}

// stepper draws − value + at the right of a rect.
func (s *Shell) stepper(r image.Rectangle, name, value string, minus, plus func()) {
	u := s.unit()
	d := u * 21 / 20
	cy := (r.Min.Y + r.Max.Y) / 2
	vw := u * 3
	plusR := circle(image.Pt(r.Max.X-d/2, cy), d)
	minusR := circle(image.Pt(r.Max.X-d-vw-d/2, cy), d)
	for _, b := range []struct {
		r    image.Rectangle
		name string
		text string
		tap  func()
	}{{minusR, name + "-", "\u2212", minus}, {plusR, name + "+", "+", plus}} {
		c := controlColour
		if s.isPressed(b.name) {
			c = controlPressed
		}
		s.round(b.r, d/2, c)
		s.text(s.titleFace, b.r, b.text, textColour, alignCentre)
		// a finger is wider than the button
		s.addHit(b.name, b.r.Inset(-u/6), b.tap)
	}
	s.text(s.bodyFace, image.Rect(minusR.Max.X, r.Min.Y, plusR.Min.X, r.Max.Y), value, textColour, alignCentre)
}

// swatches draws the colours to choose from, the current one ringed.
func (s *Shell) swatches(r image.Rectangle) {
	u := s.unit()
	d := u * 4 / 5
	gap := u / 3
	cy := (r.Min.Y + r.Max.Y) / 2
	x := r.Max.X - len(theme.Seeds)*d - (len(theme.Seeds)-1)*gap
	for _, seed := range theme.Seeds {
		c := circle(image.Pt(x+d/2, cy), d)
		name := seed.Name
		if name == s.prefs.Colour || (s.prefs.Colour == "" && name == theme.Seeds[0].Name) {
			s.round(c.Inset(-u/8), d, textColour)
			s.round(c.Inset(-u/16), d, cardColour)
		}
		s.round(c, d/2, swatchColours[name])
		s.addHit("colour:"+name, c.Inset(-u/8), func() { s.setColour(name) })
		x += d + gap
	}
}

// segments draws a choice among a few values as joined pills.
func (s *Shell) segments(r image.Rectangle, name string, labels []string, current int, choose func(int)) {
	u := s.unit()
	h := u * 9 / 10
	gap := u / 8
	w := 0
	for _, l := range labels {
		w = max(w, textWidth(s.bodyFace, l)+u*2/3)
	}
	x := r.Max.X - len(labels)*w - (len(labels)-1)*gap
	cy := (r.Min.Y + r.Max.Y) / 2
	for i, l := range labels {
		b := image.Rect(x, cy-h/2, x+w, cy-h/2+h)
		hitName := name + ":" + l
		c, tc := controlColour, color.Color(textColour)
		switch {
		case i == current:
			c, tc = selectedColour, onSelectedColour
		case s.isPressed(hitName):
			c = controlPressed
		}
		s.round(b, h/2, c)
		s.text(s.bodyFace, b, l, tc, alignCentre)
		s.addHit(hitName, b, func() { choose(i) })
		x += w + gap
	}
}

func (s *Shell) buttonWidth(text string) int { return textWidth(s.bodyFace, text) + s.unit()*6/5 }

// button draws a pill button ending at the right of r; it returns its
// rect. A primary button is the main thing to do.
func (s *Shell) button(r image.Rectangle, name, text string, isPrimary bool, tap func()) image.Rectangle {
	u := s.unit()
	h := u * 9 / 10
	w := s.buttonWidth(text)
	cy := (r.Min.Y + r.Max.Y) / 2
	b := image.Rect(r.Max.X-w, cy-h/2, r.Max.X, cy-h/2+h)
	c := controlColour
	switch {
	case isPrimary && s.isPressed(name):
		c = accentPressed
	case isPrimary:
		c = accentColour
	case s.isPressed(name):
		c = controlPressed
	}
	if tap == nil {
		c = cardColour
		s.outline(b, h/2, 2, controlColour, c)
		s.text(s.bodyFace, b, text, subTextColour, alignCentre)
		return b
	}
	s.round(b, h/2, c)
	tc := color.Color(textColour)
	if isPrimary {
		tc = onAccentColour
	}
	s.text(s.bodyFace, b, text, tc, alignCentre)
	s.addHit(name, b.Inset(-u/8), tap)
	return b
}

// midiName splits a MIDI device name into the device and the USB socket
// it is plugged into (empty when not USB).
func midiName(name string) (device, socket string) {
	for _, prefix := range []string{"alsa: ", "jack: "} {
		name = strings.TrimPrefix(name, prefix)
	}
	if i := strings.LastIndex(name, " usb-"); i >= 0 {
		return name[:i], name[i+len(" usb-"):]
	}
	return name, ""
}

func keyboardText(k engine.Keyboard) string {
	text := "Any keyboard"
	if k.Device != "any" {
		device, socket := midiName(k.Device)
		text = device
		if socket != "" {
			text += " (USB " + socket + ")"
		}
	}
	if k.Channel < 1 {
		return text + ", any channel"
	}
	return fmt.Sprintf("%s, channel %d", text, k.Channel)
}

func (s *Shell) isPlaying(device string) bool {
	t, ok := s.sv.played[device]
	return ok && time.Since(t) < playedTime
}

func (s *Shell) drawKeyboards(p *page) {
	st := s.settings
	u := s.unit()
	p.title("Keyboards", "Which keyboard plays which manual")
	if !st.IsLoaded {
		p.note("Load an organ first: its manuals show here.", subTextColour)
	} else {
		p.note("Tap Assign, then play any key on the keyboard that should play that manual. It is kept automatically.", textColour)
		for _, m := range st.Manuals {
			s.manualCard(p, m)
		}
	}

	p.heading("Connected keyboards")
	var rows []row
	for _, in := range st.MidiInputs {
		device, socket := midiName(in.Name)
		if strings.HasPrefix(device, "Midi Through") {
			continue
		}
		help := "Not plugged into USB"
		if socket != "" {
			help = "USB socket " + socket
		}
		var plays []string
		for _, m := range st.Manuals {
			for _, k := range m.Keyboards {
				if k.Device == in.Name || k.Device == "any" {
					plays = append(plays, m.Name)
					break
				}
			}
		}
		value, valueColour := "Plays "+strings.Join(plays, ", "), color.Color(textColour)
		if len(plays) == 0 {
			value, valueColour = "Plays no manual", subTextColour
		}
		if !in.IsActive {
			value, valueColour = "Not receiving", errorColour
		}
		name := in.Name
		rows = append(rows, row{label: device, help: help, control: func(r image.Rectangle) {
			d := u / 3
			light := circle(image.Pt(r.Max.X-d/2, (r.Min.Y+r.Max.Y)/2), d)
			c := color.Color(controlColour)
			if s.isPlaying(name) {
				c = goodColour
			}
			s.round(light, d/2, c)
			s.text(s.bodyFace, image.Rect(r.Min.X, r.Min.Y, light.Min.X-u/3, r.Max.Y), value, valueColour, alignRight)
		}})
	}
	if len(rows) == 0 {
		rows = append(rows, row{label: "No MIDI keyboard found", help: "Plug one in, then come back here"})
	}
	p.card(rows)
	p.note("A light shows which keyboard is being played.", subTextColour)
}

// manualCard is a manual, the keyboards that play it, and what can be done.
func (s *Shell) manualCard(p *page, m engine.Manual) {
	st := s.settings
	u := s.unit()
	h := u * 2
	card := image.Rect(p.x0, p.y, p.x1, p.y+h)
	isLearning := st.LearningManual == m.Index
	if isLearning {
		s.outline(card, u/4, 3, accentColour, selectedColour)
	} else {
		s.round(card, u/4, cardColour)
	}
	pad := u / 2
	idx := strconv.Itoa(m.Index)
	// the buttons first: the texts take the room left
	right := image.Rect(card.Min.X, card.Min.Y, card.Max.X-pad, card.Max.Y)
	if isLearning {
		b := s.button(right, "cancel:"+idx, "Cancel", false, func() { s.set("learnKeyboard", "-1") })
		right.Max.X = b.Min.X - u/4
	} else {
		if len(m.Keyboards) > 0 {
			b := s.button(right, "clear:"+idx, "Remove", false, func() { s.set("clearKeyboards", idx) })
			right.Max.X = b.Min.X - u/4
		}
		b := s.button(right, "assign:"+idx, "Assign", true, func() { s.set("learnKeyboard", idx) })
		right.Max.X = b.Min.X - u/4
	}
	textR := image.Rect(card.Min.X+pad, card.Min.Y, right.Max.X-u/4, card.Max.Y)
	th, sh := s.bodyFace.height(), s.smallFace.height()
	top := card.Min.Y + (h-th-sh-u/8)/2
	s.text(s.bodyFace, image.Rect(textR.Min.X, top, textR.Max.X, top+th), m.Name, textColour, alignLeft)
	line := image.Rect(textR.Min.X, top+th+u/8, textR.Max.X, top+th+u/8+sh)
	switch {
	case isLearning:
		s.text(s.smallFace, line, "Now play a key on the keyboard for this manual\u2026", accentColour, alignLeft)
	case len(m.Keyboards) == 0:
		s.text(s.smallFace, line, "No keyboard plays it", subTextColour, alignLeft)
	default:
		texts := make([]string, len(m.Keyboards))
		isPlaying := false
		for i, k := range m.Keyboards {
			texts[i] = keyboardText(k)
			isPlaying = isPlaying || s.isPlaying(k.Device)
		}
		if isPlaying {
			d := sh / 2
			s.round(circle(image.Pt(line.Min.X+d/2, (line.Min.Y+line.Max.Y)/2), d), d/2, goodColour)
			line.Min.X += d + u/6
		}
		s.text(s.smallFace, line, strings.Join(texts, "; "), subTextColour, alignLeft)
	}
	p.y = card.Max.Y + u/4
}

func rateText(v int) string {
	if v%1000 == 0 {
		return fmt.Sprintf("%d kHz", v/1000)
	}
	return fmt.Sprintf("%.1f kHz", float64(v)/1000)
}

// choice lays out values with the current one added when it is not one
// of them.
func choice(values []int, current int) ([]int, int) {
	for i, v := range values {
		if v == current {
			return values, i
		}
	}
	return append(append([]int(nil), values...), current), len(values)
}

// drawList draws a list of values with a way back to its section.
func (s *Shell) drawList(p *page) {
	u := s.unit()
	l := s.sv.list
	back := image.Rect(p.x0, p.y, p.x1, p.y+u)
	text := "\u2039  " + sectionNames[s.sv.section]
	b := image.Rect(back.Min.X, back.Min.Y, back.Min.X+s.buttonWidth(text), back.Max.Y)
	c := controlColour
	if s.isPressed("back") {
		c = controlPressed
	}
	s.round(b, b.Dy()/2, c)
	s.text(s.bodyFace, b, text, textColour, alignCentre)
	s.addHit("back", b.Inset(-u/8), func() { s.sv.list, s.sv.offset = nil, 0 })
	p.y += u + u/2
	p.title(l.title, "")
	rows := make([]row, len(l.items))
	for i, it := range l.items {
		value := ""
		if it.isCurrent {
			value = "\u2713"
		}
		choose := it.choose
		rows[i] = row{label: it.label, help: it.detail, name: "item:" + it.label, isCurrent: it.isCurrent, isChoice: true,
			value: value, valueColour: accentColour, tap: func() {
				choose()
				s.sv.list, s.sv.offset = nil, 0
			}}
	}
	p.card(rows)
}

// openList shows a list of values, its current one in view.
func (s *Shell) openList(title string, items []listItem) {
	s.sv.list = &settingsList{title: title, items: items}
	s.sv.offset = 0
	u := s.unit()
	for i, it := range items {
		if it.isCurrent {
			top := u/2 + u + u/2 + s.titleFace.height() + u/4 + u/2 + i*u*16/10
			s.sv.offset = max(0, top-s.sv.pane.Dy()/2)
		}
	}
}

func (s *Shell) openTemperaments() {
	var items []listItem
	for _, t := range s.settings.Temperaments {
		label := t.Title
		if label == "" {
			label = t.Name
		}
		name := t.Name
		items = append(items, listItem{label: label, detail: t.Group, isCurrent: t.Name == s.settings.Temperament,
			choose: func() { s.set("temperament", name) }})
	}
	s.openList("Temperament", items)
}

func (s *Shell) openAudioDevices() {
	settings, err := s.eng.Settings(true) // probe again: a device may have come
	if err != nil {
		s.setMessage(err.Error(), true)
		return
	}
	s.settings = settings
	items := []listItem{{label: "Default device", detail: "The system chooses",
		isCurrent: settings.AudioDevice < 0, choose: func() { s.set("audioDevice", "-1") }}}
	for _, d := range settings.AudioDevices {
		index := strconv.Itoa(d.Index)
		items = append(items, listItem{label: d.Name, detail: fmt.Sprintf("%s, %d channels", d.Port, d.Channels),
			isCurrent: d.Index == settings.AudioDevice, choose: func() { s.set("audioDevice", index) }})
	}
	s.openList("Output", items)
}

// menuPointer handles the finger on the settings and menus: a tap does what is
// under it, a drag scrolls the pane.
func (s *Shell) menuPointer(kind console.PointerKind, x, y float64) {
	p := image.Pt(int(x), int(y))
	switch kind {
	case console.Down:
		s.sv.pressed = s.hitAt(p)
		s.pressOffset = s.sv.offset
		if s.slidePointer(kind, p.X) {
			return
		}
		s.drawMenu()
	case console.Move:
		if s.sv.dragging != "" {
			s.slidePointer(kind, p.X)
			return
		}
		if !p.In(s.sv.pane) && !s.isDragging {
			return
		}
		if !s.isDragging && abs(y-s.pressY) < tapSlop {
			return
		}
		s.isDragging = true
		s.sv.pressed = ""
		offset := min(s.maxSettingsOffset(), max(0, s.pressOffset-int(y-s.pressY)))
		if offset != s.sv.offset {
			s.sv.offset = offset
			s.drawMenu()
		}
	case console.Up:
		if s.sv.dragging != "" {
			s.sv.pressed = ""
			s.slidePointer(kind, p.X)
			return
		}
		name := s.sv.pressed
		s.sv.pressed = ""
		if !s.isDragging && name != "" && s.hitAt(p) == name {
			for _, h := range s.sv.hits {
				if h.name == name {
					if h.tap != nil {
						h.tap()
					}
					break
				}
			}
		}
		if s.menu != noMenu {
			s.drawMenu()
		}
	}
}

// drawMeters draws the output levels as bars, the polyphony use first.
func (s *Shell) drawMeters(r image.Rectangle) {
	u := s.unit()
	gap := max(2, u/15)
	if len(s.meters) == 0 {
		s.round(r, u/8, meterBgColour)
		return
	}
	n := len(s.meters)
	h := (r.Dy() - (n-1)*gap) / n
	for i, v := range s.meters {
		bar := image.Rect(r.Min.X, r.Min.Y+i*(h+gap), r.Max.X, r.Min.Y+i*(h+gap)+h)
		s.fillClipped(bar, meterBgColour)
		w := int(float64(bar.Dx()) * min(1, max(0, v)))
		c := meterColour
		switch {
		case v >= 1:
			c = meterClipColor
		case v >= 0.8:
			c = meterHotColour
		}
		if i == 0 {
			c = accentColour // polyphony use
		}
		s.fillClipped(image.Rect(bar.Min.X, bar.Min.Y, bar.Min.X+w, bar.Max.Y), c)
	}
}

// updateMeters redraws the level meter with new values.
func (s *Shell) updateMeters(values []float64) {
	s.meters = values
	if s.menu != settingsMenu || s.sv.meter.Empty() {
		return
	}
	s.clip = s.sv.pane
	s.drawMeters(s.sv.meter)
	s.clip = s.screen.Rect
	s.Invalidate(s.sv.meter.Intersect(s.sv.pane))
}

// keyPlayed lights the keyboard that played a key, for a moment.
func (s *Shell) keyPlayed(ev engine.Event) {
	if s.menu != settingsMenu || s.sv.played == nil {
		return
	}
	s.sv.played[ev.Device] = time.Now()
	if s.sv.section != keyboardsSection || s.sv.list != nil {
		return
	}
	s.drawSettings()
	time.AfterFunc(playedTime+50*time.Millisecond, func() {
		s.Async(func() {
			if s.menu == settingsMenu && s.sv.section == keyboardsSection {
				s.drawSettings()
			}
		})
	})
}

// keyboardAssigned tells which keyboard now plays a manual.
func (s *Shell) keyboardAssigned(ev engine.Event) {
	name := fmt.Sprintf("manual %d", ev.Manual)
	if s.settings != nil {
		for _, m := range s.settings.Manuals {
			if m.Index == ev.Manual {
				name = m.Name
			}
		}
	}
	s.setMessage(keyboardText(engine.Keyboard{Device: ev.Device, Channel: ev.Channel})+
		" now plays "+name, false)
}

// Settings gives the settings shown, for tests (nil when closed).
func (s *Shell) Settings() *engine.Settings { return s.settings }

func (s *Shell) drawDisplay(p *page) {
	p.title("Display", "How the console looks")
	style := 0
	if !s.isModern() {
		style = 1
	}
	p.card([]row{
		{label: "Colour", help: "The colour of the whole console", control: s.swatches},
		{label: "Panel style", help: "Modern: flat and clear. Classic: the organ's own pictures",
			control: func(r image.Rectangle) {
				s.segments(r, "panelStyle", []string{"Modern", "Classic"}, style, func(i int) {
					s.setPanelStyle([]string{"modern", "classic"}[i])
				})
			}},
	})
}

func (s *Shell) displaySummary() string {
	title := theme.Seeds[0].Title
	for _, seed := range theme.Seeds {
		if seed.Name == s.prefs.Colour {
			title = seed.Title
		}
	}
	if s.isModern() {
		return title + ", modern panels"
	}
	return title + ", classic panels"
}
