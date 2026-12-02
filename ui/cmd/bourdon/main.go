// Command bourdon is the organ console: it runs GrandOrgue's engine in
// this process (internal/engine) and shows the organ fullscreen on a
// Wayland compositor (cage on the console), drawn by the CPU into shared
// memory: a bar to pick the organ and the panel, and the panel, played with
// the mouse or touch.
//
//	bourdon [-panel N] [-sound] [-instance name] [organ]
//	bourdon -odf [-panel N] [-images dir] <organ>
//
// The organ is a .organ file or a .orgue package (installed like GrandOrgue
// does). Without one, the organ used last is loaded. The engine reads it and
// exports its panels; the UI lays out the texts, draws like stock
// GrandOrgue (internal/render), scales to the screen and sends pointer
// input to the engine, which answers with the elements to redraw. Without
// -sound only the panels are loaded: controls work, nothing plays. The
// organ's settings are saved when it is closed, if they changed.
//
// With -odf the scene is built from the ODF by the Go port (internal/odf)
// instead, without the engine, and actions are echoed locally and logged.
package main

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/nebuloss/bourdon/ui/internal/console"
	"github.com/nebuloss/bourdon/ui/internal/engine"
	"github.com/nebuloss/bourdon/ui/internal/odf"
	"github.com/nebuloss/bourdon/ui/internal/scene"
	"github.com/nebuloss/bourdon/ui/internal/shell"
	"github.com/nebuloss/bourdon/ui/internal/wl"
)

// survive is deferred by every event handler: a bug in the UI must not take
// the engine, and so the sound, down with it.
func survive() {
	if r := recover(); r != nil {
		fmt.Fprintf(os.Stderr, "bourdon: recovered: %v\n%s", r, debug.Stack())
	}
}

type handler struct{ s *shell.Shell }

func (h handler) Resize(img *image.RGBA) {
	defer survive()
	start := time.Now()
	h.s.Resize(img)
	fmt.Fprintf(os.Stderr, "bourdon: %dx%d drawn in %v\n", img.Rect.Dx(), img.Rect.Dy(), time.Since(start))
}

var pointerKinds = map[wl.PointerKind]console.PointerKind{
	wl.Down: console.Down, wl.Move: console.Move, wl.Up: console.Up}

func (h handler) Pointer(kind wl.PointerKind, x, y float64) {
	defer survive()
	h.s.Pointer(pointerKinds[kind], x, y)
}

type options struct {
	panel     int
	withSound bool
	instance  string
	useODF    bool
	imagesDir string
}

func main() {
	var o options
	flag.IntVar(&o.panel, "panel", 0, "panel shown first")
	flag.BoolVar(&o.withSound, "sound", false, "load the samples and open the audio and MIDI devices")
	flag.StringVar(&o.instance, "instance", "organ", "GrandOrgue instance (settings, cache)")
	flag.BoolVar(&o.useODF, "odf", false, "build the scene from the ODF without the engine")
	flag.StringVar(&o.imagesDir, "images", filepath.Join("grandorgue", "src", "images"),
		"GrandOrgue's src/images (with -odf)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: bourdon [options] [organ]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 1 || (o.useODF && flag.NArg() != 1) {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), o); err != nil {
		fmt.Fprintln(os.Stderr, "bourdon:", err)
		os.Exit(1)
	}
}

// lastOrgan is the usable organ of the engine's list used most recently.
func lastOrgan(eng *engine.Engine) (int, string, error) {
	organs, err := eng.Organs()
	if err != nil {
		return -1, "", err
	}
	sort.SliceStable(organs, func(i, j int) bool { return organs[i].LastUse > organs[j].LastUse })
	for _, o := range organs {
		if o.IsUsable {
			return o.Index, o.ChurchName, nil
		}
	}
	return -1, "", nil
}

func run(organ string, o options) error {
	var (
		sc       *scene.Scene
		imgs     []*image.NRGBA
		eng      *engine.Engine
		load     func() error
		loadName string
		err      error
	)
	if o.useODF {
		var cache *odf.ImageCache
		if sc, cache, err = odf.Build(organ, o.imagesDir); err != nil {
			return err
		}
		imgs = make([]*image.NRGBA, len(cache.Images))
		for i, img := range cache.Images {
			imgs[i] = img.Image
		}
	} else {
		if eng, err = engine.New(o.instance, ""); err != nil {
			return err
		}
		defer eng.Close()
		// the organ loads once the window shows, with its progress
		if organ != "" {
			loadName = strings.TrimSuffix(filepath.Base(organ), filepath.Ext(organ))
			load = func() error { return eng.Load(organ, o.withSound) }
		} else if index, name, err := lastOrgan(eng); err != nil {
			return err
		} else if index >= 0 {
			loadName = name
			load = func() error { return eng.LoadOrgan(index, o.withSound) }
		}
	}

	s := shell.New(eng, o.withSound)
	if sc != nil {
		s.SetScene(sc, imgs, o.panel)
	}
	title := "Organ"
	if sc != nil {
		title = sc.Organ
	}
	win, err := wl.Open(title, 1280, 720, handler{s})
	if err != nil {
		return err
	}
	defer win.Close()
	s.Invalidate = win.Invalidate
	s.Async = func(f func()) {
		win.Do(func() {
			defer survive()
			f()
		})
	}
	if eng != nil {
		go watch(eng, s)
	}
	if load != nil {
		s.StartLoad(loadName, o.panel, load)
	}
	// SIGTERM (systemd, cage going away): close the organ properly, which
	// saves its settings
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		sig := <-signals
		fmt.Fprintln(os.Stderr, "bourdon:", sig)
		if eng != nil {
			eng.Close()
		}
		os.Exit(0)
	}()
	// the compositor going away (EOF) is a normal end: the organ closes
	if err := win.Run(); err != nil && !errors.Is(err, os.ErrClosed) && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// watch applies the engine's events to the screen until the engine closes.
func watch(eng *engine.Engine, s *shell.Shell) {
	err := eng.Watch(func(events []engine.Event, err error) bool {
		if err != nil {
			fmt.Fprintln(os.Stderr, "bourdon:", err)
			return true
		}
		s.Async(func() { s.HandleEvents(events) })
		return true
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "bourdon: engine events:", err)
	}
}
