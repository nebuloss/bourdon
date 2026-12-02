package shell

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/nebuloss/bourdon/ui/internal/console"
)

// Loading an organ shows a card over the screen: the organ, a progress
// bar, what is loading and a Cancel button. A large sample set takes
// minutes; cancelled or failed, no organ is left and the organ list opens.

type loading struct {
	name         string
	text         string
	value, max   int
	isCancelling bool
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
				s.Async(func() {
					if s.isLoading {
						s.ld.text, s.ld.value, s.ld.max = text, value, max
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
	h := u * 7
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
			track.Dy()/2, accentColour)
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
