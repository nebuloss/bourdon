package shell

import "time"

// Saving is automatic: a change to the organ (a stop, a combination, a
// keyboard, the volume...) is saved once nothing has changed for
// SaveDelay, so the console never asks to save and a power cut loses at
// most the last seconds. The console's own settings are saved at once.

// defaultSaveDelay leaves time for a series of changes (a registration)
// to end before the file is written.
const defaultSaveDelay = 3 * time.Second

// scheduleSave saves the organ settings after SaveDelay without change.
func (s *Shell) scheduleSave() {
	if s.eng == nil {
		return
	}
	if s.saveTimer != nil {
		s.saveTimer.Stop()
	}
	generation := s.generation
	s.saveTimer = time.AfterFunc(s.SaveDelay, func() {
		s.Async(func() {
			// an organ loaded since saved the other on closing
			if s.generation == generation && (s.isModified || s.isRegistrationChanged) && !s.isLoading {
				s.autoSave()
			}
		})
	})
}

func (s *Shell) autoSave() {
	if err := s.eng.Save(); err != nil {
		s.Log("bourdon: saving: %v", err)
		s.setMessage("Could not save the organ settings: "+err.Error(), true)
		return
	}
	s.isRegistrationChanged = false
	s.lastSaved = time.Now()
	s.refreshSettings()
}

// savedText says when the organ settings were last saved.
func (s *Shell) savedText() string {
	switch {
	case s.isModified:
		return "Saving in a moment\u2026"
	case s.lastSaved.IsZero():
		return "Up to date"
	case time.Since(s.lastSaved) < time.Minute:
		return "Saved just now"
	}
	return "Saved at " + s.lastSaved.Format("15:04")
}
