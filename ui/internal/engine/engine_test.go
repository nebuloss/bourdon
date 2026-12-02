package engine

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/nebuloss/bourdon/ui/internal/scene"
)

func demoOrgan(t *testing.T) string {
	matches, _ := filepath.Glob("/usr/share/GrandOrgue/packages/demo-*.orgue")
	if len(matches) == 0 {
		t.Skip("GrandOrgue's demo organ is not installed")
	}
	isolate(t)
	return matches[0]
}

func findStop(p *scene.Panel) *scene.Element {
	for i := range p.Elements {
		e := &p.Elements[i]
		if e.Kind == "button" && e.Control != nil && !e.IsPiston &&
			(e.Control.Type == "Stop" || e.Control.Type == "Switch") {
			return e
		}
	}
	return nil
}

// TestToggleStop loads the demo without sound, clicks a drawstop of the
// main panel and waits for the engine to report it engaged.
func TestToggleStop(t *testing.T) {
	organ := demoOrgan(t)
	e, err := New("organ-test", "")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Load(organ, false); err != nil {
		t.Fatal(err)
	}
	sc, err := e.Scene()
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.Panels) == 0 || len(sc.Images) == 0 {
		t.Fatalf("empty scene: %d panels, %d images", len(sc.Panels), len(sc.Images))
	}
	if _, err := e.Images(sc); err != nil {
		t.Fatal(err)
	}
	stop := findStop(&sc.Panels[0])
	if stop == nil {
		t.Fatal("no stop on the main panel")
	}
	if stop.Text == nil || len(stop.Text.Lines) == 0 {
		t.Errorf("stop %s: text not laid out", stop.Control.Name)
	}
	wasEngaged := stop.ButtonState.IsEngaged

	got := make(chan *scene.Element, 16)
	go e.Watch(func(events []Event, err error) bool {
		if err != nil {
			t.Error(err)
			return false
		}
		for _, ev := range events {
			if ev.Type == "element" && ev.Panel == 0 && ev.Element.Index == stop.Index {
				got <- ev.Element
			}
		}
		return true
	})

	m := stop.MouseRect
	x, y := m.X()+m.W()/2, m.Y()+m.H()/2
	if r := stop.MouseRadius; r != 0 {
		x, y = m.X()+r, m.Y()+r
	}
	e.Mouse(0, Press, x, y, 0)
	e.Mouse(0, Release, x, y, 0)
	select {
	case el := <-got:
		if el.ButtonState.IsEngaged == wasEngaged {
			t.Errorf("stop %s: engaged %v after a click, was %v", stop.Control.Name,
				el.ButtonState.IsEngaged, wasEngaged)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("stop %s: no event after a click", stop.Control.Name)
	}

	sc2, err := e.Scene()
	if err != nil {
		t.Fatal(err)
	}
	if sc2.Panels[0].Elements[stop.Index].ButtonState.IsEngaged == wasEngaged {
		t.Error("the next scene does not show the change")
	}
}

// click presses and releases the middle of a button.
func click(e *Engine, panel int, b *scene.Element) {
	m := b.MouseRect
	x, y := m.X()+m.W()/2, m.Y()+m.H()/2
	if r := b.MouseRadius; r != 0 {
		x, y = m.X()+r, m.Y()+r
	}
	e.Mouse(panel, Press, x, y, 0)
	e.Mouse(panel, Release, x, y, 0)
}

// TestSettingsKept toggles a drawstop, saves, closes the engine and checks
// the organ comes back with it, from the organ list. (A drawstop alone does
// not mark the organ modified in GrandOrgue: closing would not save it.)
func TestSettingsKept(t *testing.T) {
	organ := demoOrgan(t)
	e, err := New("organ-test-save", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Load(organ, false); err != nil {
		e.Close()
		t.Fatal(err)
	}
	sc, err := e.Scene()
	if err != nil {
		e.Close()
		t.Fatal(err)
	}
	stop := findStop(&sc.Panels[0])
	changed := make(chan bool, 16)
	go e.Watch(func(events []Event, err error) bool {
		for _, ev := range events {
			if ev.Type == "element" && ev.Panel == 0 && ev.Element.Index == stop.Index {
				changed <- true
			}
		}
		return err == nil
	})
	click(e, 0, stop)
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("no event after a click")
	}
	if err := e.Save(); err != nil {
		t.Error(err)
	}
	want := !stop.ButtonState.IsEngaged
	e.Close()

	e, err = New("organ-test-save", "")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	organs, err := e.Organs()
	if err != nil {
		t.Fatal(err)
	}
	index := -1
	for _, o := range organs {
		if o.ChurchName == sc.Organ && o.IsUsable {
			index = o.Index
		}
	}
	if index < 0 {
		t.Fatalf("%s not in the organ list %+v", sc.Organ, organs)
	}
	if err := e.LoadOrgan(index, false); err != nil {
		t.Fatal(err)
	}
	sc2, err := e.Scene()
	if err != nil {
		t.Fatal(err)
	}
	if got := sc2.Panels[0].Elements[stop.Index].ButtonState.IsEngaged; got != want {
		t.Errorf("%s engaged=%v after a restart, want %v", stop.Control.Name, got, want)
	}

	// an engaged drawstop of an organ loaded without sound can be pushed off
	got := make(chan bool, 16)
	go e.Watch(func(events []Event, err error) bool {
		for _, ev := range events {
			if ev.Type == "element" && ev.Panel == 0 && ev.Element.Index == stop.Index {
				got <- ev.Element.ButtonState.IsEngaged
			}
		}
		return err == nil
	})
	click(e, 0, &sc2.Panels[0].Elements[stop.Index])
	select {
	case isEngaged := <-got:
		if isEngaged == want {
			t.Errorf("still engaged=%v after a second click", isEngaged)
		}
	case <-time.After(5 * time.Second):
		t.Error("no event after the second click")
	}
	organs, _ = e.Organs()
	if !organs[index].IsLoaded {
		t.Errorf("organ %d not marked loaded", index)
	}
}

// isolate gives the engine a home of its own: GrandOrgue keeps its
// settings, organ list and saved organ states there.
func isolate(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
}
