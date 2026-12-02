package console_test

import (
	"image"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nebuloss/bourdon/ui/internal/console"
	"github.com/nebuloss/bourdon/ui/internal/engine"
	"github.com/nebuloss/bourdon/ui/internal/render"
)

// TestEngineClick plays the demo organ through the view as bourdon does,
// without Wayland: a touch on a drawstop goes to the engine, the engine
// answers with the element, the view redraws it on the screen image.
func TestEngineClick(t *testing.T) {
	organs, _ := filepath.Glob("/usr/share/GrandOrgue/packages/demo-*.orgue")
	if len(organs) == 0 {
		t.Skip("GrandOrgue's demo organ is not installed")
	}
	t.Setenv("HOME", t.TempDir())
	eng, err := engine.New("organ-test", "")
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if err := eng.Load(organs[0], false); err != nil {
		t.Fatal(err)
	}
	sc, err := eng.Scene()
	if err != nil {
		t.Fatal(err)
	}
	imgs, err := eng.Images(sc)
	if err != nil {
		t.Fatal(err)
	}
	p := &sc.Panels[0]
	stop := -1
	for i, e := range p.Elements {
		if e.Kind == "button" && e.Control != nil && e.Control.Type == "Switch" && !e.IsPiston {
			stop = i
			break
		}
	}
	if stop < 0 {
		t.Fatal("no drawstop on the main panel")
	}

	var mu sync.Mutex // the window lock of bourdon
	v := console.New(p, render.NewWithImages(sc, imgs, render.Options{}))
	var invalid image.Rectangle
	v.Invalidate = func(r image.Rectangle) { invalid = invalid.Union(r) }
	v.Send = func(kind console.PointerKind, x, y int) {
		kinds := map[console.PointerKind]engine.MouseKind{
			console.Down: engine.Press, console.Move: engine.Drag, console.Up: engine.Release}
		eng.Mouse(0, kinds[kind], x, y, 0)
	}
	screen := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	mu.Lock()
	v.Resize(screen)
	invalid = image.Rectangle{}
	mu.Unlock()

	updated := make(chan bool, 16)
	go eng.Watch(func(events []engine.Event, err error) bool {
		if err != nil {
			return false
		}
		mu.Lock()
		defer mu.Unlock()
		for _, ev := range events {
			if ev.Type == "element" && ev.Panel == 0 {
				v.UpdateElement(ev.Element)
				if ev.Element.Index == stop {
					updated <- ev.Element.ButtonState.IsEngaged
				}
			}
		}
		return true
	})

	// the drawstop's centre on the screen: the panel is fitted and centred
	e := p.Elements[stop]
	scale := min(1280/float64(p.Width), 720/float64(p.Height))
	offX := (1280 - float64(p.Width)*scale) / 2
	offY := (720 - float64(p.Height)*scale) / 2
	cx := float64(e.MouseRect.X()+e.MouseRect.W()/2)*scale + offX
	cy := float64(e.MouseRect.Y()+e.MouseRect.H()/2)*scale + offY
	before := append([]byte(nil), screen.Pix...)
	wasEngaged := e.ButtonState.IsEngaged

	mu.Lock()
	v.Pointer(console.Down, cx, cy)
	v.Pointer(console.Up, cx, cy)
	mu.Unlock()
	select {
	case isEngaged := <-updated:
		if isEngaged == wasEngaged {
			t.Errorf("%s still engaged=%v", e.Control.Name, isEngaged)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("%s: no answer from the engine", e.Control.Name)
	}

	mu.Lock()
	defer mu.Unlock()
	if !image.Pt(int(cx), int(cy)).In(invalid) {
		t.Errorf("invalidated %v, not the drawstop at %.0f,%.0f", invalid, cx, cy)
	}
	changed := 0
	for i := range before {
		if before[i] != screen.Pix[i] {
			changed++
		}
	}
	if changed == 0 {
		t.Error("the screen did not change")
	}
}
