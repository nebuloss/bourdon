package shell

import "strconv"

// The organ and panel menus: a list of cards over the content, in the
// style of the settings, the current one marked.

// pickerTitles are the headings of the menus.
var pickerTitles = map[menuKind][2]string{
	organMenu: {"Organs", "The organ to play, the last played first"},
	panelMenu: {"Panels", "What the screen shows of the organ"},
}

// drawPicker draws the organ or panel menu.
func (s *Shell) drawPicker() {
	if s.screen == nil {
		return
	}
	u := s.unit()
	s.sv.pane = s.content
	s.sv.hits = s.sv.hits[:0]
	s.clip = s.content
	s.fillClipped(s.content, paneColour)
	width := min(s.content.Dx()-u, u*24)
	x0 := s.content.Min.X + (s.content.Dx()-width)/2
	p := &page{s: s, x0: x0, x1: x0 + width, y: s.content.Min.Y + u/2 - s.sv.offset}
	start := p.y
	titles := pickerTitles[s.menu]
	p.title(titles[0], titles[1])
	rows := make([]row, len(s.items))
	for i, it := range s.items {
		value := ""
		if it.isCurrent {
			value = "\u2713"
		}
		rows[i] = row{label: it.label, help: it.detail, value: value, valueColour: accentColour,
			isCurrent: it.isCurrent, isChoice: true}
		if it.isEnabled && it.choose != nil {
			choose := it.choose
			rows[i].name = "pick:" + strconv.Itoa(i)
			rows[i].tap = func() {
				s.closeMenu()
				choose()
			}
		}
	}
	p.card(rows)
	s.sv.height = p.y - start + u/2
	s.clip = s.screen.Rect
	if s.sv.offset > s.maxSettingsOffset() {
		s.sv.offset = s.maxSettingsOffset()
		s.drawPicker()
		return
	}
	s.Invalidate(s.content)
}

// pickerOffset puts the current item of a menu in view.
func (s *Shell) pickerOffset() int {
	u := s.unit()
	top := u/2 + s.titleFace.height() + u/4 + s.smallFace.height() + u/8 + u/2
	for i, it := range s.items {
		if it.isCurrent {
			return max(0, top+i*u*16/10-s.content.Dy()/2)
		}
	}
	return 0
}

// panelName is how a panel is called on the console: the main panel
// carries the organ's name in GrandOrgue.
func (s *Shell) panelName(i int) string {
	if s.sc == nil || i < 0 || i >= len(s.sc.Panels) {
		return ""
	}
	name := s.sc.Panels[i].Name
	if i == 0 && (name == "" || name == s.sc.Organ) {
		return "Main console"
	}
	return name
}
