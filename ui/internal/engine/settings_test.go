package engine

import (
	"testing"
	"time"
)

func TestSettings(t *testing.T) {
	organ := demoOrgan(t)
	e, err := New("organ-test-settings", "")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Load(organ, false); err != nil {
		t.Fatal(err)
	}
	s, err := e.Settings(false)
	if err != nil {
		t.Fatal(err)
	}
	if !s.IsLoaded || len(s.Temperaments) == 0 || s.Polyphony == 0 || s.SampleRate == 0 {
		t.Fatalf("incomplete settings: %+v", s)
	}
	settingsEvents := make(chan bool, 64)
	go e.Watch(func(events []Event, err error) bool {
		for _, ev := range events {
			if ev.Type == "settings" {
				settingsEvents <- true
			}
		}
		return err == nil
	})

	temperament := s.Temperaments[len(s.Temperaments)-1].Name
	for _, c := range []struct{ name, value string }{
		{"volume", "-7"}, {"transpose", "2"}, {"releaseLength", "300"},
		{"polyphony", "1234"}, {"setterPosition", "5"}, {"temperament", temperament},
	} {
		if err := e.Set(c.name, c.value); err != nil {
			t.Errorf("%s=%s: %v", c.name, c.value, err)
		}
	}
	for _, bad := range []struct{ name, value string }{
		{"volume", "99"}, {"transpose", "x"}, {"releaseLength", "33"},
		{"temperament", "no such"}, {"audioDevice", "9999"}, {"nothing", "1"},
	} {
		if err := e.Set(bad.name, bad.value); err == nil {
			t.Errorf("%s=%s accepted", bad.name, bad.value)
		}
	}
	select {
	case <-settingsEvents:
	case <-time.After(5 * time.Second):
		t.Error("no settings event")
	}
	s, err = e.Settings(false)
	if err != nil {
		t.Fatal(err)
	}
	if s.Volume != -7 || s.Transpose != 2 || s.ReleaseLength != 300 || s.Polyphony != 1234 ||
		s.SetterPosition != 5 || s.Temperament != temperament || !s.IsModified {
		t.Errorf("settings not applied: %+v", s)
	}

	// the organ's settings come back with it
	if err := e.Load(organ, false); err != nil {
		t.Fatal(err)
	}
	s, _ = e.Settings(false)
	if s.Volume != -7 || s.ReleaseLength != 300 || s.Temperament != temperament || s.Transpose != 2 {
		t.Errorf("not kept across a reload: %+v", s)
	}
}
