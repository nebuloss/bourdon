// Package engine runs GrandOrgue's engine (the fork's GrandOrgueEngine
// library, grandorgue/src/grandorgue/engine/goengine.h) inside this
// process: it loads organs, exports their panels as scenes, plays them and
// reports what changes.
//
// The library is GPL-2.0-or-later and so is every program linking it.
package engine

/*
#cgo CFLAGS: -I${SRCDIR}/../../../grandorgue/src/grandorgue/engine
#cgo LDFLAGS: -L${SRCDIR}/../../../grandorgue/build/lib -lGrandOrgueEngine -Wl,-rpath,${SRCDIR}/../../../grandorgue/build/lib
#include <stdlib.h>
#include "goengine.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"sync"
	"syscall"
	"unsafe"

	"github.com/nebuloss/bourdon/ui/internal/scene"
	"github.com/nebuloss/bourdon/ui/internal/textmeasure"
)

// MouseKind is what the pointer does on a panel.
type MouseKind int

const (
	// Press is the left button going down: it ends the previous gesture.
	Press MouseKind = C.GO_ENGINE_MOUSE_PRESS
	// Drag is a move with the left button down.
	Drag       MouseKind = C.GO_ENGINE_MOUSE_DRAG
	Release    MouseKind = C.GO_ENGINE_MOUSE_RELEASE
	RightPress MouseKind = C.GO_ENGINE_MOUSE_RIGHT_PRESS
	Scroll     MouseKind = C.GO_ENGINE_MOUSE_SCROLL
)

// Event is one entry of go_engine_events().
type Event struct {
	Type string `json:"type"` // element, message, command, modified, settings, meters, keyboardAssigned, keyPlayed

	// element: an element to redraw, as in the scene
	Panel   int            `json:"panel"`
	Element *scene.Element `json:"element"`

	// message
	Level string `json:"level"`
	Title string `json:"title"`
	Text  string `json:"text"`

	// command
	Name string `json:"name"`

	// modified: the organ settings changed or were saved
	IsModified bool `json:"isModified"`

	// meters: polyphony use then output levels, 0 to 1 (full)
	Values []float64 `json:"values"`

	// keyboardAssigned: a keyboard now plays a manual (channel 1 to 16);
	// keyPlayed: a keyboard played a note (Device and Channel)
	Manual  int    `json:"manual"`
	Device  string `json:"device"`
	Channel int    `json:"channel"`

	// Generation is the organ load the event belongs to (see
	// Engine.Generation): events of an organ closed since are stale.
	Generation uint64 `json:"-"`
}

// Organ is an organ GrandOrgue knows: an installed package or an organ
// loaded before.
type Organ struct {
	Index           int    `json:"index"`
	ChurchName      string `json:"churchName"`
	OrganBuilder    string `json:"organBuilder"`
	RecordingDetail string `json:"recordingDetail"`
	Path            string `json:"path"`
	ODFPath         string `json:"odfPath"`
	ArchiveID       string `json:"archiveId"`
	LastUse         int64  `json:"lastUse"` // seconds since the epoch
	IsUsable        bool   `json:"isUsable"`
	IsLoaded        bool   `json:"isLoaded"`
}

// Engine is a running engine. Its methods may be called from any
// goroutine.
type Engine struct {
	mu    sync.RWMutex // write-locked to close
	e     *C.go_engine
	watch *os.File
	// loadMu is write-locked while an organ loads; gen counts the loads
	loadMu    sync.RWMutex
	gen       uint64
	fsMu      sync.Mutex
	fontScale float64
}

var errClosed = errors.New("engine: closed")

func takeError(err *C.char) error {
	if err == nil {
		return errors.New("unknown error")
	}
	defer C.go_engine_free(unsafe.Pointer(err))
	return errors.New(C.GoString(err))
}

// New starts the engine. instance keeps its settings apart from other
// GrandOrgue instances (GrandOrgue --instance); configFile replaces the
// default settings file (--config). Both may be empty.
func New(instance, configFile string) (*Engine, error) {
	cInstance, cConfig := C.CString(instance), C.CString(configFile)
	defer C.free(unsafe.Pointer(cInstance))
	defer C.free(unsafe.Pointer(cConfig))
	var cErr *C.char
	e := C.go_engine_new(cInstance, cConfig, &cErr)
	if e == nil {
		return nil, fmt.Errorf("engine: %w", takeError(cErr))
	}
	return &Engine{e: e}, nil
}

// Close stops the sound, closes the organ and stops the engine.
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.watch != nil {
		e.watch.Close()
		e.watch = nil
	}
	if e.e != nil {
		C.go_engine_destroy(e.e)
		e.e = nil
	}
}

// Load loads an organ (.organ or .orgue), closing the current one. Without
// sound only its panels are loaded.
func (e *Engine) Load(path string, withSound bool) error {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e == nil {
		return errClosed
	}
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	var cErr *C.char
	sound := C.int(0)
	if withSound {
		sound = 1
	}
	e.loadMu.Lock()
	defer e.loadMu.Unlock()
	e.gen++
	if C.go_engine_load(e.e, cPath, sound, &cErr) == 0 {
		return fmt.Errorf("loading %s: %w", path, takeError(cErr))
	}
	return nil
}

// Organs lists the organs GrandOrgue knows.
func (e *Engine) Organs() ([]Organ, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e == nil {
		return nil, errClosed
	}
	cOrgans := C.go_engine_organs(e.e)
	if cOrgans == nil {
		return nil, errors.New("engine: out of memory")
	}
	defer C.go_engine_free(unsafe.Pointer(cOrgans))
	var organs []Organ
	if err := json.Unmarshal([]byte(C.GoString(cOrgans)), &organs); err != nil {
		return nil, fmt.Errorf("engine organs: %w", err)
	}
	return organs, nil
}

// LoadOrgan loads an organ of the list, as Load does.
func (e *Engine) LoadOrgan(index int, withSound bool) error {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e == nil {
		return errClosed
	}
	var cErr *C.char
	sound := C.int(0)
	if withSound {
		sound = 1
	}
	e.loadMu.Lock()
	defer e.loadMu.Unlock()
	e.gen++
	if C.go_engine_load_organ(e.e, C.uint(index), sound, &cErr) == 0 {
		return fmt.Errorf("loading organ %d: %w", index, takeError(cErr))
	}
	return nil
}

// LoadProgress is the progress of the load going on (Load or LoadOrgan
// in another goroutine): what loads, value out of max, and whether a load
// goes on.
func (e *Engine) LoadProgress() (text string, value, max int, isLoading bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e == nil {
		return "", 0, 0, false
	}
	var v, m C.long
	var cText *C.char
	isLoading = C.go_engine_load_progress(e.e, &v, &m, &cText) != 0
	if cText != nil {
		text = C.GoString(cText)
		C.go_engine_free(unsafe.Pointer(cText))
	}
	return text, int(v), int(m), isLoading
}

// CancelLoad stops the load going on: it fails, and no organ is loaded.
func (e *Engine) CancelLoad() {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e != nil {
		C.go_engine_cancel_load(e.e)
	}
}

// Save saves the settings of the loaded organ. Closing it (Load,
// LoadOrgan, Close) saves them too when they changed.
func (e *Engine) Save() error {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e == nil {
		return errClosed
	}
	var cErr *C.char
	if C.go_engine_save(e.e, &cErr) == 0 {
		return fmt.Errorf("engine: %w", takeError(cErr))
	}
	return nil
}

// Scene returns the panels of the loaded organ, texts laid out.
func (e *Engine) Scene() (*scene.Scene, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e == nil {
		return nil, errClosed
	}
	cScene := C.go_engine_scene(e.e)
	if cScene == nil {
		return nil, errors.New("no organ loaded")
	}
	defer C.go_engine_free(unsafe.Pointer(cScene))
	var sc scene.Scene
	if err := json.Unmarshal([]byte(C.GoString(cScene)), &sc); err != nil {
		return nil, fmt.Errorf("engine scene: %w", err)
	}
	if err := textmeasure.LayoutScene(&sc); err != nil {
		return nil, err
	}
	e.fsMu.Lock()
	e.fontScale = sc.FontScale
	e.fsMu.Unlock()
	return &sc, nil
}

// Image returns an image of the scene.
func (e *Engine) Image(id int) (*image.NRGBA, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e == nil {
		return nil, errClosed
	}
	var w, h C.int
	var pix *C.uint8_t
	if C.go_engine_image(e.e, C.uint(id), &w, &h, &pix) == 0 {
		return nil, fmt.Errorf("engine: no image %d", id)
	}
	defer C.go_engine_free(unsafe.Pointer(pix))
	img := image.NewNRGBA(image.Rect(0, 0, int(w), int(h)))
	copy(img.Pix, unsafe.Slice((*byte)(unsafe.Pointer(pix)), len(img.Pix)))
	return img, nil
}

// Images returns every image of the scene, indexed by id.
func (e *Engine) Images(sc *scene.Scene) ([]*image.NRGBA, error) {
	imgs := make([]*image.NRGBA, len(sc.Images))
	for _, info := range sc.Images {
		img, err := e.Image(info.ID)
		if err != nil {
			return nil, err
		}
		if info.ID < 0 || info.ID >= len(imgs) {
			return nil, fmt.Errorf("engine: image id %d out of range", info.ID)
		}
		imgs[info.ID] = img
	}
	return imgs, nil
}

// Mouse sends pointer input on a panel, in unscaled panel coordinates.
// What it changes comes back as events.
func (e *Engine) Mouse(panel int, kind MouseKind, x, y, amount int) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e == nil {
		return
	}
	C.go_engine_mouse(e.e, C.uint(panel), C.int(kind), C.int(x), C.int(y), C.int(amount))
}

// Events returns what happened since the last call, texts laid out.
func (e *Engine) Events() ([]Event, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e == nil {
		return nil, errClosed
	}
	e.loadMu.RLock()
	gen := e.gen
	defer e.loadMu.RUnlock()
	cEvents := C.go_engine_events(e.e)
	if cEvents == nil {
		return nil, errors.New("engine: out of memory")
	}
	defer C.go_engine_free(unsafe.Pointer(cEvents))
	var events []Event
	if err := json.Unmarshal([]byte(C.GoString(cEvents)), &events); err != nil {
		return nil, fmt.Errorf("engine events: %w", err)
	}
	e.fsMu.Lock()
	fontScale := e.fontScale
	e.fsMu.Unlock()
	if fontScale == 0 {
		face, err := textmeasure.LoadFace(textmeasure.DefaultFace)
		if err != nil {
			return nil, err
		}
		fontScale = face.FontScale()
	}
	for i := range events {
		events[i].Generation = gen
	}
	for _, ev := range events {
		if ev.Element != nil {
			if err := textmeasure.LayoutElement(ev.Element, fontScale); err != nil {
				return nil, err
			}
		}
	}
	return events, nil
}

// Watch calls f with the events each time the engine has some, until the
// engine is closed or f returns false. It blocks: run it in its own
// goroutine.
func (e *Engine) Watch(f func([]Event, error) bool) error {
	e.mu.Lock()
	if e.e == nil || e.watch != nil {
		e.mu.Unlock()
		return errors.New("engine: closed or already watched")
	}
	fd, err := syscall.Dup(int(C.go_engine_event_fd(e.e)))
	if err != nil {
		e.mu.Unlock()
		return fmt.Errorf("engine event fd: %w", err)
	}
	syscall.CloseOnExec(fd)
	file := os.NewFile(uintptr(fd), "goengine-events")
	e.watch = file
	e.mu.Unlock()
	buf := make([]byte, 8)
	for {
		if _, err := file.Read(buf); err != nil {
			if errors.Is(err, os.ErrClosed) {
				return nil // Close
			}
			return fmt.Errorf("engine event fd: %w", err)
		}
		if !f(e.Events()) {
			return nil
		}
	}
}

// Generation counts the organs loaded so far; events carry the one they
// belong to.
func (e *Engine) Generation() uint64 {
	e.loadMu.RLock()
	defer e.loadMu.RUnlock()
	return e.gen
}
