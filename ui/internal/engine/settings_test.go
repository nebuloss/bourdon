package engine

import (
	"os"
	"path/filepath"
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

// TestMemorySettings sets how samples are kept in memory and reads it back.
func TestMemorySettings(t *testing.T) {
	isolate(t)
	e, err := New("organ-test-memory", "")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Set("bitsPerSample", "16"); err != nil {
		t.Fatal(err)
	}
	if err := e.Set("losslessCompression", "1"); err != nil {
		t.Fatal(err)
	}
	if err := e.Set("bitsPerSample", "17"); err == nil {
		t.Error("17 bits accepted")
	}
	s, err := e.Settings(false)
	if err != nil {
		t.Fatal(err)
	}
	if s.BitsPerSample != 16 || !s.LosslessCompression {
		t.Errorf("bits %d, compression %v", s.BitsPerSample, s.LosslessCompression)
	}
}

// TestPackageFolder finds an organ package dropped into the user's
// "Organ packages" folder in the organ list.
func TestPackageFolder(t *testing.T) {
	organ := demoOrgan(t)
	home := os.Getenv("HOME")
	dir := filepath.Join(home, "Documents", "GrandOrgue", "Organ packages")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(organ)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dropped.orgue"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	e, err := New("organ-test-folder", "")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	organs, err := e.Organs()
	if err != nil {
		t.Fatal(err)
	}
	if len(organs) == 0 {
		t.Fatal("the dropped package is not in the organ list")
	}
	t.Logf("%d organs, first %q", len(organs), organs[0].ChurchName)
}
