package shell

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nebuloss/bourdon/ui/internal/console"
	"github.com/nebuloss/bourdon/ui/internal/engine"
)

// harness runs a shell on a screen image the way bourdon does, with a
// mutex for the window's goroutine.
type harness struct {
	t      *testing.T
	mu     sync.Mutex
	s      *Shell
	eng    *engine.Engine
	screen *image.RGBA
	moved  chan bool
}

func newHarness(t *testing.T) *harness {
	organs, _ := filepath.Glob("/usr/share/GrandOrgue/packages/demo-*.orgue")
	if len(organs) == 0 {
		t.Skip("GrandOrgue's demo organ is not installed")
	}
	t.Setenv("HOME", t.TempDir())
	eng, err := engine.New("organ-test-shell", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Close)
	sc, imgs, err := Load(eng, func() error { return eng.Load(organs[0], false) })
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, eng: eng, screen: image.NewRGBA(image.Rect(0, 0, 1280, 720)),
		moved: make(chan bool, 64)}
	h.s = New(eng, false)
	h.s.Log = t.Logf
	h.s.Async = func(f func()) {
		h.mu.Lock()
		f()
		h.mu.Unlock()
		select {
		case h.moved <- true:
		default:
		}
	}
	h.s.SetScene(sc, imgs, 0)
	h.s.Resize(h.screen)
	go eng.Watch(func(events []engine.Event, err error) bool {
		if err != nil {
			return false
		}
		h.s.Async(func() { h.s.HandleEvents(events) })
		return true
	})
	return h
}

func (h *harness) tap(p image.Point) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.s.Pointer(console.Down, float64(p.X), float64(p.Y))
	h.s.Pointer(console.Up, float64(p.X), float64(p.Y))
}

func centre(r image.Rectangle) image.Point {
	return image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2)
}

func (h *harness) state() (menu menuKind, items []menuItem, panel int, isLoading bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.s.menu, h.s.items, h.s.panel, h.s.isLoading
}

func TestPanelMenu(t *testing.T) {
	h := newHarness(t)
	h.tap(centre(h.s.consoleButton)) // on the console: its panels
	menu, items, _, _ := h.state()
	if menu != panelMenu || len(items) != len(h.s.sc.Panels) {
		t.Fatalf("menu %v with %d items, want the %d panels", menu, len(items), len(h.s.sc.Panels))
	}
	if !items[0].isCurrent {
		t.Error("the main panel is not marked current")
	}
	h.tapHit("pick:1")
	menu, _, panel, _ := h.state()
	if menu != noMenu || panel != 1 {
		t.Fatalf("after choosing row 1: menu %v, panel %d", menu, panel)
	}
	// the console tab opens the panels, a second tap goes back
	h.tap(centre(h.s.consoleButton))
	h.tap(centre(h.s.consoleButton))
	if menu, _, _, _ := h.state(); menu != noMenu {
		t.Error("a second tap did not close the panels")
	}
	h.tap(centre(h.s.consoleButton))
	h.tap(centre(h.s.settingsButton))
	h.tap(centre(h.s.settingsButton))
	if menu, _, _, _ := h.state(); menu != settingsMenu {
		t.Error("a second tap on the settings tab left them")
	}
	h.tap(centre(h.s.settingsButton))
	if menu, _, _, _ := h.state(); menu != settingsMenu {
		t.Error("the settings tab did not switch from the panels")
	}
	h.tap(centre(h.s.consoleButton))
	if menu, _, _, _ := h.state(); menu != noMenu {
		t.Error("the console tab did not go back to the panel")
	}
}

func TestOrganMenu(t *testing.T) {
	h := newHarness(t)
	h.tap(centre(h.s.organButton))
	menu, items, _, _ := h.state()
	if menu != organMenu {
		t.Fatalf("menu %v, want the organs", menu)
	}
	current := -1
	for i, it := range items {
		if it.isCurrent {
			current = i
		}
	}
	if current < 0 {
		t.Fatalf("the loaded organ is not in the menu: %+v", items)
	}
	h.mu.Lock()
	gen := h.s.generation
	h.mu.Unlock()
	h.tapHit("pick:" + strconv.Itoa(current))
	deadline := time.After(20 * time.Second)
	for {
		if _, _, _, isLoading := h.state(); !isLoading {
			break
		}
		select {
		case <-h.moved:
		case <-deadline:
			t.Fatal("the organ did not load again")
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.s.generation == gen || h.s.sc == nil || h.s.view == nil {
		t.Errorf("not reloaded: generation %d (was %d)", h.s.generation, gen)
	}
}

func TestDrawstop(t *testing.T) {
	h := newHarness(t)
	p := &h.s.sc.Panels[0]
	stop := -1
	for i, e := range p.Elements {
		if e.Kind == "button" && e.Control != nil && e.Control.Type == "Switch" && !e.IsPiston {
			stop = i
			break
		}
	}
	if stop < 0 {
		t.Fatal("no drawstop")
	}
	h.mu.Lock()
	e := p.Elements[stop]
	was := e.ButtonState.IsEngaged
	pt := h.s.view.ScreenPoint(e.MouseRect.X()+e.MouseRect.W()/2, e.MouseRect.Y()+e.MouseRect.H()/2)
	before := append([]byte(nil), h.screen.Pix...)
	h.mu.Unlock()
	h.tap(pt)
	deadline := time.After(5 * time.Second)
	for {
		h.mu.Lock()
		now := p.Elements[stop].ButtonState.IsEngaged
		h.mu.Unlock()
		if now != was {
			break
		}
		select {
		case <-h.moved:
		case <-deadline:
			t.Fatal("the drawstop did not change")
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	changed := 0
	for i := range before {
		if before[i] != h.screen.Pix[i] {
			changed++
		}
	}
	if changed == 0 {
		t.Error("the screen did not change")
	}
}

// TestShots writes the screen with each menu open to $ORGAN_SHOTS, to look
// at.
func TestShots(t *testing.T) {
	dir := os.Getenv("ORGAN_SHOTS")
	if dir == "" {
		t.Skip("ORGAN_SHOTS not set")
	}
	h := newHarness(t)
	// the console screen
	h.mu.Lock()
	h.screen = image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	h.s.Resize(h.screen)
	h.mu.Unlock()
	save := func(name string) {
		h.mu.Lock()
		defer h.mu.Unlock()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, h.screen); err != nil {
			t.Fatal(err)
		}
	}
	save("main.png")
	h.tap(centre(h.s.consoleButton))
	save("panels.png")
	h.mu.Lock()
	h.s.Pointer(console.Down, 5, float64(h.s.content.Max.Y-5))
	h.mu.Unlock()
	save("panels-pressed.png")
	h.mu.Lock()
	h.s.Pointer(console.Up, 5, float64(h.s.content.Max.Y-5))
	h.mu.Unlock()
	h.tap(centre(h.s.organButton))
	save("organs.png")
	h.tap(centre(h.s.settingsButton))
	for _, name := range sectionNames {
		h.tapHit("section:" + name)
		save("settings-" + strings.ReplaceAll(strings.ToLower(name), " ", "-") + ".png")
	}
	h.tapHit("section:Tuning")
	h.tapHit("temperament")
	save("temperaments.png")
	h.tap(centre(h.s.consoleButton))
	// some stops of each kind drawn
	h.mu.Lock()
	drawn := map[string]int{}
	for i := range h.s.sc.Panels[0].Elements {
		e := &h.s.sc.Panels[0].Elements[i]
		if e.Kind == "button" && e.Control != nil && !e.IsPiston && drawn[e.Control.Type] < 3 {
			e.ButtonState.IsEngaged = true
			drawn[e.Control.Type]++
		}
	}
	h.s.showPanel(0)
	h.mu.Unlock()
	for _, seed := range []string{"orange", "blue", "green", "brown"} {
		h.mu.Lock()
		h.s.setColour(seed)
		h.mu.Unlock()
		save("main-" + seed + ".png")
	}
	h.mu.Lock()
	h.s.showPanel(14)
	h.mu.Unlock()
	save("setter.png")
}

// waitFor waits until cond holds, under the lock.
func (h *harness) waitFor(what string, cond func() bool) {
	h.t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		h.mu.Lock()
		ok := cond()
		h.mu.Unlock()
		if ok {
			return
		}
		select {
		case <-h.moved:
		case <-time.After(50 * time.Millisecond):
		case <-deadline:
			h.t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// tapHit taps the middle of a part of the settings screen.
func (h *harness) tapHit(name string) {
	h.t.Helper()
	h.mu.Lock()
	var r image.Rectangle
	for _, hit := range h.s.sv.hits {
		if hit.name == name {
			r = hit.r
		}
	}
	h.mu.Unlock()
	if r.Empty() {
		h.t.Fatalf("nothing called %q on the screen", name)
	}
	h.tap(centre(r))
}

func (h *harness) hasHit(name string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, hit := range h.s.sv.hits {
		if hit.name == name {
			return true
		}
	}
	return false
}

func TestSettingsScreen(t *testing.T) {
	h := newHarness(t)
	h.tap(centre(h.s.settingsButton))
	if menu, _, _, _ := h.state(); menu != settingsMenu {
		t.Fatalf("menu %v, want the settings", menu)
	}
	h.tapHit("section:Sound")
	volume := h.s.Settings().Volume
	h.tapHit("volume+")
	h.waitFor("the volume to go up", func() bool {
		return h.s.Settings() != nil && h.s.Settings().Volume == volume+1
	})
	// drag the slider to its left end: the lowest volume
	h.mu.Lock()
	track := h.s.sv.sliders["volume"].r
	mid := image.Pt((track.Min.X+track.Max.X)/2, (track.Min.Y+track.Max.Y)/2)
	h.s.Pointer(console.Down, float64(mid.X), float64(mid.Y))
	for x := mid.X; x > track.Min.X-200; x -= 20 {
		h.s.Pointer(console.Move, float64(x), float64(mid.Y+3))
	}
	h.s.Pointer(console.Up, float64(track.Min.X-200), float64(mid.Y))
	h.mu.Unlock()
	h.waitFor("the volume at the slider's low end", func() bool {
		return h.s.Settings() != nil && h.s.Settings().Volume == -40
	})

	h.tapHit("section:Tuning")
	h.tapHit("temperament")
	if h.s.sv.list == nil {
		t.Fatal("no list of temperaments")
	}
	// scroll to the end by dragging, then choose the last one
	h.mu.Lock()
	start := centre(h.s.sv.pane)
	h.s.Pointer(console.Down, float64(start.X), float64(start.Y))
	for y := start.Y; y > start.Y-20000; y -= 100 {
		h.s.Pointer(console.Move, float64(start.X), float64(y))
	}
	h.s.Pointer(console.Up, float64(start.X), float64(start.Y-20000))
	last := h.s.sv.list.items[len(h.s.sv.list.items)-1].label
	h.mu.Unlock()
	h.tapHit("item:" + last)
	h.waitFor("the sound section back with the temperament", func() bool {
		st := h.s.Settings()
		return h.s.sv.list == nil && st != nil &&
			st.Temperament == st.Temperaments[len(st.Temperaments)-1].Name
	})

	h.tapHit("section:Sound")
	if h.s.sv.section != soundSection || !h.hasHit("audioDevice") {
		t.Errorf("section %v, want the sound with its output", h.s.sv.section)
	}

	// the console tab closes them
	h.tap(centre(h.s.consoleButton))
	if menu, _, _, _ := h.state(); menu != noMenu {
		t.Errorf("menu %v after closing", menu)
	}
}

func TestKeyboardSettings(t *testing.T) {
	h := newHarness(t)
	h.tap(centre(h.s.settingsButton))
	h.tapHit("section:Keyboards")
	st := h.s.Settings()
	if st == nil || len(st.Manuals) == 0 {
		t.Fatal("no manuals in the settings")
	}
	index := strconv.Itoa(st.Manuals[0].Index)
	h.tapHit("assign:" + index)
	h.waitFor("the manual waiting for a key", func() bool {
		st := h.s.Settings()
		return st != nil && st.LearningManual == st.Manuals[0].Index && h.s.sv.section == keyboardsSection
	})
	if !h.hasHit("cancel:" + index) {
		t.Error("no way to stop waiting")
	}
	// leaving the settings stops waiting
	h.tap(centre(h.s.consoleButton))
	h.waitFor("no manual waiting", func() bool {
		st, err := h.eng.Settings(false)
		return err == nil && st.LearningManual == -1
	})
}

// TestAutoSave changes an organ setting and waits for it to be saved
// without anything else done.
func TestAutoSave(t *testing.T) {
	h := newHarness(t)
	h.mu.Lock()
	h.s.SaveDelay = 300 * time.Millisecond
	h.mu.Unlock()
	h.tap(centre(h.s.settingsButton))
	h.tapHit("section:Sound")
	h.tapHit("volume+")
	h.waitFor("the change to be seen", func() bool { return h.s.isModified })
	h.waitFor("the change to be saved", func() bool {
		return !h.s.isModified && !h.s.lastSaved.IsZero()
	})
	st, err := h.eng.Settings(false)
	if err != nil || st.IsModified {
		t.Errorf("the engine still has changes to save: %v", err)
	}
}

// TestLoadScreen loads the demo with its samples, sees the progress on the
// loading card and cancels it: no organ is left and the list of organs
// shows.
func TestLoadScreen(t *testing.T) {
	h := newHarness(t)
	organs, _ := filepath.Glob("/usr/share/GrandOrgue/packages/demo-*.orgue")
	h.mu.Lock()
	h.s.StartLoad("Demo", 0, func() error { return h.eng.Load(organs[0], true) })
	h.mu.Unlock()
	h.waitFor("progress", func() bool { return h.s.ld.max > 0 && h.s.ld.value > 0 })
	if dir := os.Getenv("ORGAN_SHOTS"); dir != "" {
		h.mu.Lock()
		f, err := os.Create(filepath.Join(dir, "loading.png"))
		if err == nil {
			png.Encode(f, h.screen)
			f.Close()
		}
		h.mu.Unlock()
	}
	h.mu.Lock()
	cancel := h.s.ld.cancel
	h.mu.Unlock()
	h.tap(centre(cancel))
	h.waitFor("the load to end", func() bool { return !h.s.isLoading })
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.s.sc != nil || h.s.menu != organMenu {
		t.Errorf("after cancelling: scene %v, menu %v; want none and the organs", h.s.sc != nil, h.s.menu)
	}
}

// TestStartCleared draws a stop, reloads the organ and finds every stop
// off (the default start), then reloads it as left.
func TestStartCleared(t *testing.T) {
	h := newHarness(t)
	organs, _ := filepath.Glob("/usr/share/GrandOrgue/packages/demo-*.orgue")
	drawn := func() int {
		n := 0
		for _, e := range h.s.sc.Panels[0].Elements {
			if e.Kind == "button" && e.Control != nil && e.Control.Type == "Switch" && !e.IsPiston && e.ButtonState.IsEngaged {
				n++
			}
		}
		return n
	}
	reload := func() {
		h.mu.Lock()
		h.s.StartLoad("Demo", 0, func() error { return h.eng.Load(organs[0], false) })
		h.mu.Unlock()
		h.waitFor("the organ loaded", func() bool { return !h.s.isLoading && h.s.sc != nil })
	}
	// draw two stops that are off
	h.mu.Lock()
	pushed := 0
	for _, e := range h.s.sc.Panels[0].Elements {
		if pushed < 2 && e.Kind == "button" && e.Control != nil && e.Control.Type == "Switch" && !e.IsPiston && !e.ButtonState.IsEngaged {
			x, y := e.MouseRect.X()+e.MouseRect.W()/2, e.MouseRect.Y()+e.MouseRect.H()/2
			h.eng.Mouse(0, engine.Press, x, y, 0)
			h.eng.Mouse(0, engine.Release, x, y, 0)
			pushed++
		}
	}
	start := drawn()
	h.mu.Unlock()
	h.waitFor("two stops drawn", func() bool { return drawn() == start+2 })
	h.mu.Lock()
	before := drawn()
	h.mu.Unlock()
	h.mu.Lock()
	h.s.prefs.StartWith = "last"
	h.mu.Unlock()
	reload()
	h.mu.Lock()
	if n := drawn(); n != before {
		t.Errorf("as left: %d stops drawn, want %d", n, before)
	}
	h.s.prefs.StartWith = "cleared"
	h.mu.Unlock()
	reload()
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := drawn(); n > 1 { // the blower may stay on
		t.Errorf("cleared: %d stops still drawn", n)
	}
}

// TestStartupLoad loads the organ that loaded last, and not one whose
// load stopped the console.
func TestStartupLoad(t *testing.T) {
	h := newHarness(t)
	organs, err := h.eng.Organs()
	if err != nil || len(organs) == 0 {
		t.Fatalf("organs %v: %v", organs, err)
	}
	key := organKey(organs[0])

	h.mu.Lock()
	h.s.prefs.LoadingOrgan = key
	h.s.StartupLoad(0)
	menu, isLoading, msg := h.s.menu, h.s.isLoading, h.s.message
	h.mu.Unlock()
	if menu != organMenu || isLoading || msg == "" {
		t.Errorf("after a crash: menu %v, loading %v, message %q; want the organ list and a message", menu, isLoading, msg)
	}

	h.mu.Lock()
	h.s.closeMenu()
	h.s.prefs.LastOrgan = key
	h.s.StartupLoad(0)
	h.mu.Unlock()
	h.waitFor("the last organ loaded", func() bool { return !h.s.isLoading && h.s.sc != nil })
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.s.prefs.LoadingOrgan != "" || h.s.prefs.LastOrgan != key {
		t.Errorf("prefs after the load: loading %q, last %q", h.s.prefs.LoadingOrgan, h.s.prefs.LastOrgan)
	}
}
