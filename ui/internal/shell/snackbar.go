package shell

import (
	"image"
	"time"
)

// Messages show as a snackbar (Material): a card at the bottom of the
// screen for a few seconds, longer for an error; a tap dismisses it.

const (
	messageTime = 4 * time.Second
	errorTime   = 10 * time.Second
)

// setMessage shows a message, or hides the one shown (empty text).
func (s *Shell) setMessage(text string, isError bool) {
	if s.message != "" {
		s.hideSnack()
	}
	s.message, s.isError = text, isError
	s.messageID++
	if text == "" || s.screen == nil {
		return
	}
	s.drawSnack()
	id := s.messageID
	d := messageTime
	if isError {
		d = errorTime
	}
	time.AfterFunc(d, func() {
		s.Async(func() {
			if s.messageID == id {
				s.setMessage("", false)
			}
		})
	})
}

// snackRect is where the message shows.
func (s *Shell) snackRect() image.Rectangle {
	u := s.unit()
	w := min(textWidth(s.bodyFace, s.message)+u*2, s.content.Dx()*7/10)
	h := u * 6 / 5
	x := s.content.Min.X + (s.content.Dx()-w)/2
	y := s.content.Max.Y - u/2 - h
	return image.Rect(x, y, x+w, y+h)
}

func (s *Shell) drawSnack() {
	r := s.snackRect()
	saved := s.clip
	s.clip = s.screen.Rect
	bg, fg := textColour, paneColour // inverse surface
	if s.isError {
		bg, fg = errorColour, paneColour
	}
	s.round(r, s.unit()/4, bg)
	s.text(s.bodyFace, r.Inset(s.unit()/2), s.message, fg, alignCentre)
	s.clip = saved
	s.Invalidate(r)
}

// hideSnack redraws what the message covered.
func (s *Shell) hideSnack() {
	if s.screen == nil {
		return
	}
	r := s.snackRect()
	s.message = ""
	switch {
	case s.menu != noMenu:
		s.drawMenu()
	case s.view != nil:
		s.view.Redraw(r)
	default:
		s.fill(r, menuColour)
		s.Invalidate(r)
	}
}
