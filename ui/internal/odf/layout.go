package odf

// Metrics is GOGUIHW1DisplayMetrics: the HW1 grid of a panel.
type Metrics struct {
	ScreenW, ScreenH                                               int
	DrawstopBg, ConsoleBg, KeyHorizBg, KeyVertBg, InsetBg          int
	DrawstopCols, DrawstopRows                                     int
	ColsOffset, OuterColOffsetUp, PairCols                         bool
	ExtraDrawstopRows, ExtraDrawstopCols                           int
	ButtonCols, ExtraButtonRows                                    int
	ExtraPedalButtonRow, ExtraPedalButtonRowOffset                 bool
	ButtonsAboveManuals, TrimAboveManuals, TrimBelowManuals        bool
	TrimAboveExtraRows, ExtraRowsAboveButtons                      bool
	DrawstopW, DrawstopH, ButtonW, ButtonH                         int
	EnclosureW, EnclosureH, PedalH, PedalKeyW, ManualH, ManualKeyW int
	ControlLabelFont, GroupLabelFont                               Font
}

func readMetrics(r *Reader, group string) *Metrics {
	g := group
	if g == "" {
		g = "Organ"
	}
	m := &Metrics{}
	m.ScreenW = r.Size(g, "DispScreenSizeHoriz", 0)
	m.ScreenH = r.Size(g, "DispScreenSizeVert", 1)
	m.DrawstopBg = r.IntReq(g, "DispDrawstopBackgroundImageNum", 1, 64)
	m.ConsoleBg = r.IntReq(g, "DispConsoleBackgroundImageNum", 1, 64)
	m.KeyHorizBg = r.IntReq(g, "DispKeyHorizBackgroundImageNum", 1, 64)
	m.KeyVertBg = r.IntReq(g, "DispKeyVertBackgroundImageNum", 1, 64)
	m.InsetBg = r.IntReq(g, "DispDrawstopInsetBackgroundImageNum", 1, 64)
	controlFont := r.StringTrim(g, "DispControlLabelFont", true, "")
	r.StringTrim(g, "DispShortcutKeyLabelFont", true, "")
	r.Colour(g, "DispShortcutKeyLabelColour", true, "BLACK")
	groupFont := r.StringTrim(g, "DispGroupLabelFont", true, "")
	m.DrawstopCols = r.IntReq(g, "DispDrawstopCols", 2, 12)
	m.DrawstopRows = r.IntReq(g, "DispDrawstopRows", 1, 20)
	m.ColsOffset = r.Bool(g, "DispDrawstopColsOffset", true, false)
	// the 4th argument of these ReadBoolean calls is "required", not a
	// default: the key is required when the previous one is set
	m.OuterColOffsetUp = r.Bool(g, "DispDrawstopOuterColOffsetUp", m.ColsOffset, false)
	m.PairCols = r.Bool(g, "DispPairDrawstopCols", true, false)
	m.ExtraDrawstopRows = r.IntReq(g, "DispExtraDrawstopRows", 0, 99)
	m.ExtraDrawstopCols = r.IntReq(g, "DispExtraDrawstopCols", 0, 40)
	m.ButtonCols = r.IntReq(g, "DispButtonCols", 1, 32)
	m.ExtraButtonRows = r.IntReq(g, "DispExtraButtonRows", 0, 99)
	m.ExtraPedalButtonRow = r.Bool(g, "DispExtraPedalButtonRow", true, false)
	m.ExtraPedalButtonRowOffset = r.Bool(g, "DispExtraPedalButtonRowOffset", m.ExtraPedalButtonRow, false)
	r.Bool(g, "DispExtraPedalButtonRowOffsetRight", m.ExtraPedalButtonRow, false)
	m.ButtonsAboveManuals = r.Bool(g, "DispButtonsAboveManuals", true, false)
	m.TrimAboveManuals = r.Bool(g, "DispTrimAboveManuals", true, false)
	m.TrimBelowManuals = r.Bool(g, "DispTrimBelowManuals", true, false)
	m.TrimAboveExtraRows = r.Bool(g, "DispTrimAboveExtraRows", true, false)
	m.ExtraRowsAboveButtons = r.Bool(g, "DispExtraDrawstopRowsAboveExtraButtonRows", true, false)
	m.DrawstopW = r.Int(g, "DispDrawstopWidth", 1, 150, false, 78)
	m.DrawstopH = r.Int(g, "DispDrawstopHeight", 1, 150, false, 69)
	m.ButtonW = r.Int(g, "DispPistonWidth", 1, 150, false, 44)
	m.ButtonH = r.Int(g, "DispPistonHeight", 1, 150, false, 40)
	m.EnclosureW = r.Int(g, "DispEnclosureWidth", 1, 150, false, 52)
	m.EnclosureH = r.Int(g, "DispEnclosureHeight", 1, 150, false, 63)
	m.PedalH = r.Int(g, "DispPedalHeight", 1, 500, false, 40)
	m.PedalKeyW = r.Int(g, "DispPedalKeyWidth", 1, 500, false, 7)
	m.ManualH = r.Int(g, "DispManualHeight", 1, 500, false, 32)
	m.ManualKeyW = r.Int(g, "DispManualKeyWidth", 1, 500, false, 12)
	m.ControlLabelFont = NewFont()
	m.ControlLabelFont.SetName(controlFont)
	m.GroupLabelFont = NewFont()
	m.GroupLabelFont.SetName(groupFont)
	return m
}

// manualInfo is GOGUILayoutEngine::MANUAL_RENDER_INFO.
type manualInfo struct {
	width, height, y, x, keysY, pistonY int
}

// layoutManual is what the layout engine needs of a GOGUIManual.
type layoutManual interface{ sharps() []bool }

// Layout is GOGUILayoutEngine. Expressions C++ evaluates as unsigned
// before shifting go through u32.
type Layout struct {
	m                                   *Metrics
	manuals                             []layoutManual // nil: a placeholder
	enclosures                          []*EnclosureControl
	info                                []manualInfo
	hackY, enclosureY, centerY, centerW int
}

func u32(v int) int { return int(uint32(v)) }

func (l *Layout) jambLRHeight() int { return (l.m.DrawstopRows + 1) * l.m.DrawstopH }

func (l *Layout) jambLRY() int {
	off := 0
	if l.m.ColsOffset {
		off = l.m.DrawstopH / 2
	}
	return int(int32(uint32(l.m.ScreenH-l.jambLRHeight()-off))) / 2
}

func (l *Layout) jambLRWidth() int {
	w := l.m.DrawstopCols * l.m.DrawstopW / 2
	if l.m.PairCols {
		w += (l.m.DrawstopCols>>2)*(l.m.DrawstopW/4) - 8
	}
	return w
}

func (l *Layout) jambTopHeight() int   { return l.m.ExtraDrawstopRows * l.m.DrawstopH }
func (l *Layout) jambTopWidth() int    { return l.m.ExtraDrawstopCols * l.m.DrawstopW }
func (l *Layout) jambTopX() int        { return u32(l.m.ScreenW-l.jambTopWidth()) >> 1 }
func (l *Layout) pistonTopHeight() int { return l.m.ExtraButtonRows * l.m.ButtonH }
func (l *Layout) pistonWidth() int     { return l.m.ButtonCols * l.m.ButtonW }
func (l *Layout) pistonX() int         { return u32(l.m.ScreenW-l.pistonWidth()) >> 1 }
func (l *Layout) centerX() int         { return (l.m.ScreenW - l.centerW) >> 1 }
func (l *Layout) enclosuresWidth() int { return l.m.EnclosureW * len(l.enclosures) }

func (l *Layout) enclosureX(e *EnclosureControl) int {
	x := u32(l.m.ScreenW-l.enclosuresWidth()+6) >> 1
	for _, other := range l.enclosures {
		if other == e {
			return x
		}
		x += l.m.EnclosureW
	}
	fail("enclosure not found")
	return 0
}

func (l *Layout) jambLeftX() int {
	x := (l.centerX() - l.jambLRWidth()) >> 1
	if l.m.PairCols {
		x += 5
	}
	return x
}

func (l *Layout) jambRightX() int {
	x := l.jambLeftX() + l.centerX() + l.centerW
	if l.m.PairCols {
		x += 5
	}
	return x
}

func (l *Layout) jambTop() int {
	if l.m.TrimAboveExtraRows {
		return l.centerY + 8
	}
	return l.centerY
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// drawstopPosition is GetDrawstopBlitPosition.
func (l *Layout) drawstopPosition(row, col int) (int, int) {
	m := l.m
	if row > 99 {
		x := l.jambTopX() + (col-1)*m.DrawstopW + 6
		y := l.jambTop() + (row-100)*m.DrawstopH + 2
		if !m.ExtraRowsAboveButtons {
			y += m.ExtraButtonRows * m.ButtonH
		}
		return x, y
	}
	i := m.DrawstopCols >> 1
	var x int
	if col <= i {
		x = l.jambLeftX() + (col-1)*m.DrawstopW + 6
	} else {
		x = l.jambRightX() + (col-1-i)*m.DrawstopW + 6
	}
	y := l.jambLRY() + (row-1)*m.DrawstopH + 32
	if m.PairCols {
		x += (((col - 1) % i) >> 1) * (m.DrawstopW / 4)
	}
	if col <= i {
		i = col
	} else {
		i = m.DrawstopCols - col + 1
	}
	if m.ColsOffset && (i&1)^b2i(m.OuterColOffsetUp) != 0 {
		y += m.DrawstopH / 2
	}
	return x, y
}

// pushbuttonPosition is GetPushbuttonBlitPosition.
func (l *Layout) pushbuttonPosition(row, col int) (int, int) {
	m := l.m
	x := l.pistonX() + (col-1)*m.ButtonW + 6
	if row > 99 {
		y := l.jambTop() + (row-100)*m.ButtonH + 5
		if m.ExtraRowsAboveButtons {
			y += m.ExtraDrawstopRows * m.DrawstopH
		}
		return x, y
	}
	i := row
	if i == 99 {
		i = 0
	}
	var y int
	if i >= len(l.manuals) {
		y = l.hackY - (i+1-len(l.manuals))*(m.ManualH+m.ButtonH) + m.ManualH + 5
	} else {
		y = l.info[i].pistonY + 5
	}
	if m.ExtraPedalButtonRow && row == 0 {
		y += m.ButtonH
	}
	if m.ExtraPedalButtonRowOffset && row == 99 {
		x -= m.ButtonW/2 + 2
	}
	return x, y
}

// update is GOGUILayoutEngine::Update.
func (l *Layout) update() {
	m := l.m
	if len(l.manuals) == 0 {
		l.manuals = append(l.manuals, nil)
	}
	l.info = make([]manualInfo, len(l.manuals))
	l.centerY = m.ScreenH - m.PedalH
	l.centerW = max(l.jambTopWidth(), l.pistonWidth())
	for i, manual := range l.manuals {
		info := &l.info[i]
		if i == 0 && manual != nil {
			info.height = m.PedalH
			info.keysY = l.centerY
			info.y = l.centerY
			l.centerY -= m.PedalH
			if m.ExtraPedalButtonRow {
				l.centerY -= m.ButtonH
			}
			info.pistonY = l.centerY
			l.centerW = max(l.centerW, l.enclosuresWidth())
			l.centerY -= 12 + m.EnclosureH
			l.enclosureY = l.centerY
			l.centerY -= 12
		}
		if i == 0 && manual == nil && len(l.enclosures) > 0 {
			l.centerY -= 12 + m.EnclosureH
			l.enclosureY = l.centerY
			l.centerY -= 12
		}
		if manual == nil {
			continue
		}
		if i > 0 {
			if !m.ButtonsAboveManuals {
				l.centerY -= m.ButtonH
				info.pistonY = l.centerY
			}
			info.height = m.ManualH
			if m.TrimBelowManuals && i == 1 {
				info.height += 8
				l.centerY -= 8
			}
			l.centerY -= m.ManualH
			info.keysY = l.centerY
			if m.TrimAboveManuals && i+1 == len(l.manuals) {
				l.centerY -= 8
				info.height += 8
			}
			if m.ButtonsAboveManuals {
				l.centerY -= m.ButtonH
				info.pistonY = l.centerY
			}
			info.y = l.centerY
		}
		info.width = 1
		sharps := manual.sharps()
		if i > 0 {
			for _, isSharp := range sharps {
				if !isSharp {
					info.width += m.ManualKeyW
				}
			}
		} else {
			for j, isSharp := range sharps {
				info.width += m.PedalKeyW
				if j > 0 && !sharps[j-1] && !isSharp {
					info.width += m.PedalKeyW
				}
			}
		}
		info.x = u32(m.ScreenW-info.width) >> 1
		info.width += 16
		if info.width > l.centerW {
			l.centerW = info.width
		}
	}
	l.hackY = l.centerY
	if l.centerW+l.jambLRWidth()*2 < m.ScreenW {
		l.centerW += (m.ScreenW - l.centerW - l.jambLRWidth()*2) / 3
	}
	l.centerY -= l.pistonTopHeight() + l.jambTopHeight()
	if m.TrimAboveExtraRows {
		l.centerY -= 8
	}
}
