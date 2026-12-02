package shell

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"os"
	"strings"
	"time"

	"github.com/nebuloss/bourdon/ui/internal/console"
	"github.com/nebuloss/bourdon/ui/internal/engine"
)

// Loading an organ shows a card over the screen: the organ, a progress
// bar, what is loading and a Cancel button. A large sample set takes
// minutes; cancelled or failed, no organ is left and the organ list opens.

type loading struct {
	name         string
	text         string
	value, max   int
	isCancelling bool
	mem          memory
	cancel       image.Rectangle
	isPressed    bool
}

// StartLoad loads an organ in the background (load is Engine.Load or
// LoadOrgan) and shows its panel when done.
func (s *Shell) StartLoad(name string, panel int, load func() error) {
	if s.eng == nil || s.isLoading {
		return
	}
	s.closeMenu()
	if s.message != "" {
		s.setMessage("", false)
	}
	s.isLoading = true
	s.ld = loading{name: name}
	s.drawBar()
	s.drawLoading()
	eng := s.eng
	isCleared := s.prefs.StartWith != "last"
	done := make(chan bool)
	go func() {
		start := time.Now()
		sc, imgs, err := Load(eng, func() error {
			if err := load(); err != nil {
				return err
			}
			// the console starts with its stops in, as after G.C.
			if isCleared {
				if err := eng.Set("generalCancel", "1"); err != nil {
					s.Log("bourdon: %v", err)
				}
			}
			return nil
		})
		close(done)
		s.Async(func() {
			s.isLoading = false
			isCancelled := s.ld.isCancelling
			s.ld = loading{}
			if key := s.loadingKey; key != "" {
				s.loadingKey = ""
				s.prefs.LoadingOrgan = ""
				if err == nil {
					s.prefs.LastOrgan = key
				}
				s.savePrefs()
			}
			if err != nil {
				s.Log("bourdon: %v", err)
				// the engine closed the organ shown before: none is left
				s.sc, s.view = nil, nil
				s.drawBar()
				s.openMenu(organMenu)
				if isCancelled {
					s.setMessage("Loading cancelled: choose an organ", false)
				} else {
					s.setMessage(loadErrorText(err), true)
				}
				return
			}
			s.Log("bourdon: %s loaded in %v", sc.Organ, time.Since(start).Round(time.Millisecond))
			s.SetScene(sc, imgs, panel)
			s.layoutView()
			s.drawBar()
		})
	}()
	go func() {
		tick := time.NewTicker(150 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				text, value, max, _ := eng.LoadProgress()
				mem := readMemory()
				s.Async(func() {
					if s.isLoading {
						s.ld.text, s.ld.value, s.ld.max, s.ld.mem = text, value, max, mem
						s.drawLoading()
					}
				})
			}
		}
	}()
}

func loadErrorText(err error) string {
	msg := err.Error()
	for {
		var u interface{ Unwrap() error }
		if !errors.As(err, &u) || u.Unwrap() == nil {
			break
		}
		err = u.Unwrap()
		msg = err.Error()
	}
	return "Could not load the organ: " + msg
}

// sampleName is a file being loaded, without its folders.
func sampleName(text string) string {
	text = strings.ReplaceAll(text, "\\", "/")
	if i := strings.LastIndex(text, "/"); i >= 0 {
		return text[i+1:]
	}
	return text
}

func (s *Shell) drawLoading() {
	if s.screen == nil || !s.isLoading {
		return
	}
	u := s.unit()
	saved := s.clip
	s.clip = s.content
	defer func() { s.clip = saved }()
	s.fillClipped(s.content, paneColour)
	w := min(s.content.Dx()-2*u, u*20)
	h := u * 8
	x := s.content.Min.X + (s.content.Dx()-w)/2
	y := s.content.Min.Y + (s.content.Dy()-h)/2
	card := image.Rect(x, y, x+w, y+h)
	s.round(card, u/3, cardColour)
	in := card.Inset(u * 2 / 3)
	line := func(f face, text string, c interface{ RGBA() (r, g, b, a uint32) }, top int) int {
		r := image.Rect(in.Min.X, top, in.Max.X, top+f.height())
		s.text(f, r, text, c, alignLeft)
		return r.Max.Y
	}
	top := line(s.smallFace, "LOADING", subTextColour, in.Min.Y)
	top = line(s.titleFace, s.ld.name, textColour, top+u/8)
	// the bar
	track := image.Rect(in.Min.X, top+u/2, in.Max.X, top+u/2+u/5)
	s.round(track, track.Dy()/2, controlColour)
	f := 0.0
	if s.ld.max > 0 {
		f = min(1, float64(s.ld.value)/float64(s.ld.max))
	}
	if fill := int(f * float64(track.Dx())); fill > 0 {
		s.round(image.Rect(track.Min.X, track.Min.Y, track.Min.X+max(fill, track.Dy()), track.Max.Y),
			track.Dy()/2, pressureColour(accentColour, s.ld.mem.fill()))
	}
	status := "Reading the organ\u2026"
	switch {
	case s.ld.isCancelling:
		status = "Cancelling\u2026"
	case s.ld.max > 0:
		status = fmt.Sprintf("%d%%  %s", int(f*100), sampleName(s.ld.text))
	}
	statusR := image.Rect(in.Min.X, track.Max.Y+u/3, in.Max.X, track.Max.Y+u/3+s.smallFace.height())
	// the button at the bottom right
	bh := u * 9 / 10
	bw := s.buttonWidth("Cancel")
	s.ld.cancel = image.Rect(in.Max.X-bw, in.Max.Y-bh, in.Max.X, in.Max.Y)
	statusR.Max.X = min(statusR.Max.X, in.Max.X)
	s.text(s.smallFace, statusR, status, subTextColour, alignLeft)
	// memory: what the console holds against what it could still take
	if m := s.ld.mem; m.total > 0 {
		memTop := statusR.Max.Y + u/2
		labelR := image.Rect(in.Min.X, memTop, in.Max.X, memTop+s.smallFace.height())
		c := color.Color(subTextColour)
		f := m.fill()
		if f > 0.85 {
			c = meterHotColour
		}
		s.text(s.smallFace, labelR, fmt.Sprintf("Memory  %s used, %s free (of %s)", gb(m.used), gb(m.free), gb(m.total)),
			c, alignLeft)
		bar := image.Rect(in.Min.X, labelR.Max.Y+u/6, in.Max.X, labelR.Max.Y+u/6+u/8)
		s.round(bar, bar.Dy()/2, controlColour)
		if w := int(f * float64(bar.Dx())); w > 0 {
			s.round(image.Rect(bar.Min.X, bar.Min.Y, bar.Min.X+max(w, bar.Dy()), bar.Max.Y), bar.Dy()/2,
				pressureColour(goodColour, f))
		}
	}
	c := controlColour
	if s.ld.isPressed {
		c = controlPressed
	}
	if s.ld.isCancelling {
		s.outline(s.ld.cancel, bh/2, 2, controlColour, cardColour)
		s.text(s.bodyFace, s.ld.cancel, "Cancel", dimTextColour, alignCentre)
	} else {
		s.round(s.ld.cancel, bh/2, c)
		s.text(s.bodyFace, s.ld.cancel, "Cancel", textColour, alignCentre)
	}
	s.Invalidate(s.content)
}

// loadingPointer is the finger on the loading screen: only Cancel acts.
func (s *Shell) loadingPointer(kind console.PointerKind, x, y float64) {
	p := image.Pt(int(x), int(y))
	on := p.In(s.ld.cancel.Inset(-s.unit()/6)) && !s.ld.isCancelling
	switch kind {
	case console.Down:
		s.ld.isPressed = on
	case console.Up:
		if s.ld.isPressed && on {
			s.ld.isCancelling = true
			s.eng.CancelLoad()
		}
		s.ld.isPressed = false
	default:
		return
	}
	s.drawLoading()
}

// organKey names an organ of the engine's list across restarts.
func organKey(o engine.Organ) string { return o.ArchiveID + "|" + o.ODFPath }

// StartupLoad loads the organ that loaded last. It loads nothing by itself
// when the last load stopped the console (out of memory: the list opens
// with a message), and on a first start with several organs to choose
// from (the list opens).
func (s *Shell) StartupLoad(panel int) {
	if s.eng == nil {
		return
	}
	organs, err := s.eng.Organs()
	if err != nil {
		s.setMessage(err.Error(), true)
		return
	}
	nameOf := func(key string) string {
		for _, o := range organs {
			if organKey(o) == key {
				return o.ChurchName
			}
		}
		return "An organ"
	}
	if crashed := s.prefs.LoadingOrgan; crashed != "" {
		s.prefs.LoadingOrgan = ""
		s.savePrefs()
		s.openMenu(organMenu)
		s.setMessage(nameOf(crashed)+" stopped the console while loading: too large for its memory?", true)
		return
	}
	var usable []engine.Organ
	for _, o := range organs {
		if o.IsUsable {
			usable = append(usable, o)
			if organKey(o) == s.prefs.LastOrgan {
				s.loadOrgan(o.Index, panel)
				return
			}
		}
	}
	if s.prefs.LastOrgan == "" && len(usable) == 1 {
		s.loadOrgan(usable[0].Index, panel)
		return
	}
	s.openMenu(organMenu)
}

// memory is the console's use of memory: what the process holds, and what
// the system can still give (/proc).
type memory struct{ used, free, total uint64 }

func readMemory() memory {
	var m memory
	if data, err := os.ReadFile("/proc/self/statm"); err == nil {
		var size, resident uint64
		if _, err := fmt.Sscan(string(data), &size, &resident); err == nil {
			m.used = resident * uint64(os.Getpagesize())
		}
	}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			var kb uint64
			if _, err := fmt.Sscanf(line, "MemAvailable: %d kB", &kb); err == nil {
				m.free = kb * 1024
			}
			if _, err := fmt.Sscanf(line, "MemTotal: %d kB", &kb); err == nil {
				m.total = kb * 1024
			}
		}
	}
	return m
}

// fill is the part of the memory it could have that the console holds (0
// when unknown).
func (m memory) fill() float64 {
	if m.total == 0 {
		return 0
	}
	return float64(m.used) / float64(max(1, m.used+m.free))
}

// pressureColour is calm while there is room, through amber to red as
// memory fills.
func pressureColour(calm color.RGBA, f float64) color.RGBA {
	switch {
	case f >= 0.9:
		return mix(meterHotColour, errorColour, min(1, (f-0.9)/0.1))
	case f > 0.6:
		return mix(calm, meterHotColour, (f-0.6)/0.3)
	}
	return calm
}

func gb(b uint64) string { return fmt.Sprintf("%.1f GB", float64(b)/(1<<30)) }
