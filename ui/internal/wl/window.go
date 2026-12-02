// Package wl is a minimal Wayland client for one fullscreen window drawn
// by the CPU into shared memory (wl_shm), for cage on the DisplayLink
// screen: no GPU, no toolkit.
//
// The window owns an RGBA image the size of the surface. The caller draws
// into it and calls Invalidate with the changed rects; the window copies
// only those into a free shm buffer (XRGB8888), damages them and commits,
// at most once per frame callback. Two buffers: one may be held by the
// compositor while the other is updated, so each buffer keeps the rects
// it has not received yet.
//
// Input arrives as Pointer events in surface coordinates: mouse (left
// button) and touch (first finger) both map to Down/Move/Up.
//
// Wayland events are handled on the goroutine that calls Run; other
// goroutines reach the window and what its handler owns through Do
// (go-wayland is not thread-safe).
package wl

import (
	"errors"
	"fmt"
	"image"
	"sync"

	"github.com/rajveermalviya/go-wayland/wayland/client"
	xdg "github.com/rajveermalviya/go-wayland/wayland/stable/xdg-shell"
	"golang.org/x/sys/unix"
)

// PointerKind is what happened to the pointer.
type PointerKind int

const (
	Down PointerKind = iota
	Move
	Up
)

// Handler receives the window's events.
type Handler interface {
	// Resize is called when the compositor gives the window its size,
	// before the first frame and on every change. Img is the new image to
	// draw into; the whole of it is invalid.
	Resize(img *image.RGBA)
	// Pointer is a press, a move while pressed, or a release.
	Pointer(kind PointerKind, x, y float64)
}

const leftButton = 0x110 // BTN_LEFT

type buffer struct {
	wl     *client.Buffer
	pix    []byte
	isBusy bool
	dirty  []image.Rectangle
}

type Window struct {
	mu         sync.Mutex // held while handling an event or running Do
	h          Handler
	display    *client.Display
	compositor *client.Compositor
	shm        *client.Shm
	wmBase     *xdg.WmBase
	seat       *client.Seat
	surface    *client.Surface
	xdgSurface *xdg.Surface
	toplevel   *xdg.Toplevel

	defaultW, defaultH int
	pendingW, pendingH int
	isConfigured       bool
	isClosed           bool
	isFramePending     bool

	img     *image.RGBA
	pool    *client.ShmPool
	poolMem []byte
	bufs    [2]*buffer

	pointerX, pointerY float64
	isPressed          bool
	touchID            int32
	isTouching         bool
	// where the finger was last: wl_touch.up carries no position, and a
	// button opens only when the finger lifts on it
	touchX, touchY float64
	// the seat announces its capabilities again whenever a device comes or
	// goes: one wl_pointer and one wl_touch are enough
	hasPointer, hasTouch bool
}

// Open connects to the compositor ($WAYLAND_DISPLAY) and asks for a
// fullscreen window. defaultW/H is the size used if the compositor lets
// the client choose.
func Open(title string, defaultW, defaultH int, h Handler) (*Window, error) {
	display, err := client.Connect("")
	if err != nil {
		return nil, fmt.Errorf("wayland connect: %w", err)
	}
	w := &Window{h: h, display: display, defaultW: defaultW, defaultH: defaultH}
	display.SetErrorHandler(func(e client.DisplayErrorEvent) {
		panic(fmt.Sprintf("wayland error: object %d code %d: %s", e.ObjectId.ID(), e.Code, e.Message))
	})
	registry, err := display.GetRegistry()
	if err != nil {
		return nil, err
	}
	registry.SetGlobalHandler(func(e client.RegistryGlobalEvent) { w.bind(registry, e) })
	if err := w.roundtrip(); err != nil {
		return nil, err
	}
	if w.compositor == nil || w.shm == nil || w.wmBase == nil {
		return nil, errors.New("compositor lacks wl_compositor, wl_shm or xdg_wm_base")
	}
	w.wmBase.SetPingHandler(func(e xdg.WmBasePingEvent) { w.wmBase.Pong(e.Serial) })
	if w.seat != nil {
		w.seat.SetCapabilitiesHandler(w.seatCapabilities)
	}

	if w.surface, err = w.compositor.CreateSurface(); err != nil {
		return nil, err
	}
	if w.xdgSurface, err = w.wmBase.GetXdgSurface(w.surface); err != nil {
		return nil, err
	}
	w.xdgSurface.SetConfigureHandler(w.configure)
	if w.toplevel, err = w.xdgSurface.GetToplevel(); err != nil {
		return nil, err
	}
	w.toplevel.SetConfigureHandler(func(e xdg.ToplevelConfigureEvent) {
		w.pendingW, w.pendingH = int(e.Width), int(e.Height)
	})
	w.toplevel.SetCloseHandler(func(xdg.ToplevelCloseEvent) { w.isClosed = true })
	w.toplevel.SetTitle(title)
	w.toplevel.SetAppId("organ")
	w.toplevel.SetFullscreen(nil)
	if err := w.surface.Commit(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Window) bind(registry *client.Registry, e client.RegistryGlobalEvent) {
	ctx := w.display.Context()
	switch e.Interface {
	case "wl_compositor":
		// version 4 for wl_surface.damage_buffer
		w.compositor = client.NewCompositor(ctx)
		registry.Bind(e.Name, e.Interface, min(e.Version, 4), w.compositor)
	case "wl_shm":
		w.shm = client.NewShm(ctx)
		registry.Bind(e.Name, e.Interface, 1, w.shm)
	case "xdg_wm_base":
		w.wmBase = xdg.NewWmBase(ctx)
		registry.Bind(e.Name, e.Interface, 1, w.wmBase)
	case "wl_seat":
		if w.seat == nil {
			w.seat = client.NewSeat(ctx)
			registry.Bind(e.Name, e.Interface, min(e.Version, 5), w.seat)
		}
	}
}

// roundtrip waits until the compositor has handled every request so far.
func (w *Window) roundtrip() error {
	cb, err := w.display.Sync()
	if err != nil {
		return err
	}
	isDone := false
	cb.SetDoneHandler(func(client.CallbackDoneEvent) { isDone = true })
	for !isDone {
		if err := w.display.Context().Dispatch(); err != nil {
			return err
		}
	}
	return nil
}

func (w *Window) seatCapabilities(e client.SeatCapabilitiesEvent) {
	if e.Capabilities&uint32(client.SeatCapabilityPointer) != 0 && !w.hasPointer {
		if p, err := w.seat.GetPointer(); err == nil {
			w.hasPointer = true
			p.SetEnterHandler(func(e client.PointerEnterEvent) {
				w.pointerX, w.pointerY = e.SurfaceX, e.SurfaceY
				// hide the cursor: this is a touch console
				p.SetCursor(e.Serial, nil, 0, 0)
			})
			p.SetMotionHandler(func(e client.PointerMotionEvent) {
				w.pointerX, w.pointerY = e.SurfaceX, e.SurfaceY
				if w.isPressed {
					w.h.Pointer(Move, w.pointerX, w.pointerY)
				}
			})
			p.SetButtonHandler(func(e client.PointerButtonEvent) {
				if e.Button != leftButton {
					return
				}
				w.isPressed = e.State == uint32(client.PointerButtonStatePressed)
				kind := Up
				if w.isPressed {
					kind = Down
				}
				w.h.Pointer(kind, w.pointerX, w.pointerY)
			})
			p.SetLeaveHandler(func(client.PointerLeaveEvent) {
				if w.isPressed {
					w.isPressed = false
					w.h.Pointer(Up, w.pointerX, w.pointerY)
				}
			})
		}
	}
	if e.Capabilities&uint32(client.SeatCapabilityTouch) != 0 && !w.hasTouch {
		if t, err := w.seat.GetTouch(); err == nil {
			w.hasTouch = true
			t.SetDownHandler(func(e client.TouchDownEvent) {
				if !w.isTouching {
					w.isTouching, w.touchID = true, e.Id
					w.touchX, w.touchY = e.X, e.Y
					w.h.Pointer(Down, e.X, e.Y)
				}
			})
			t.SetMotionHandler(func(e client.TouchMotionEvent) {
				if w.isTouching && e.Id == w.touchID {
					w.touchX, w.touchY = e.X, e.Y
					w.h.Pointer(Move, e.X, e.Y)
				}
			})
			t.SetUpHandler(func(e client.TouchUpEvent) {
				if w.isTouching && e.Id == w.touchID {
					w.isTouching = false
					w.h.Pointer(Up, w.touchX, w.touchY)
				}
			})
			t.SetCancelHandler(func(client.TouchCancelEvent) {
				if w.isTouching {
					w.isTouching = false
					w.h.Pointer(Up, -1, -1)
				}
			})
		}
	}
}

// configure is xdg_surface.configure: ack it, and resize if the toplevel
// size changed.
func (w *Window) configure(e xdg.SurfaceConfigureEvent) {
	w.xdgSurface.AckConfigure(e.Serial)
	width, height := w.pendingW, w.pendingH
	if width <= 0 || height <= 0 {
		width, height = w.defaultW, w.defaultH
	}
	if w.img == nil || w.img.Rect.Dx() != width || w.img.Rect.Dy() != height {
		if err := w.allocate(width, height); err != nil {
			panic(err)
		}
		w.h.Resize(w.img)
		w.Invalidate(w.img.Rect)
	}
	w.isConfigured = true
	w.flush()
}

// allocate makes the image and two XRGB8888 buffers in one memfd pool.
func (w *Window) allocate(width, height int) error {
	for _, b := range w.bufs {
		if b != nil {
			b.wl.Destroy()
		}
	}
	if w.pool != nil {
		w.pool.Destroy()
		unix.Munmap(w.poolMem)
	}
	stride := width * 4
	size := stride * height
	fd, err := unix.MemfdCreate("bourdon", unix.MFD_CLOEXEC)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err := unix.Ftruncate(fd, int64(2*size)); err != nil {
		return err
	}
	if w.poolMem, err = unix.Mmap(fd, 0, 2*size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED); err != nil {
		return err
	}
	if w.pool, err = w.shm.CreatePool(fd, int32(2*size)); err != nil {
		return err
	}
	for i := range w.bufs {
		wb, err := w.pool.CreateBuffer(int32(i*size), int32(width), int32(height), int32(stride),
			uint32(client.ShmFormatXrgb8888))
		if err != nil {
			return err
		}
		b := &buffer{wl: wb, pix: w.poolMem[i*size : (i+1)*size]}
		wb.SetReleaseHandler(func(client.BufferReleaseEvent) { b.isBusy = false })
		w.bufs[i] = b
	}
	w.img = image.NewRGBA(image.Rect(0, 0, width, height))
	return nil
}

// Image is the image to draw into (nil before the first configure).
func (w *Window) Image() *image.RGBA { return w.img }

// Invalidate marks a rect of the image as changed; it is shown at the
// next frame.
func (w *Window) Invalidate(r image.Rectangle) {
	if w.img == nil {
		return
	}
	r = r.Intersect(w.img.Rect)
	if r.Empty() {
		return
	}
	for _, b := range w.bufs {
		b.dirty = append(b.dirty, r)
	}
}

// flush presents the pending changes if a frame is due and a buffer free.
func (w *Window) flush() {
	if !w.isConfigured || w.isFramePending {
		return
	}
	var b *buffer
	for _, c := range w.bufs {
		if !c.isBusy && len(c.dirty) > 0 {
			b = c
			break
		}
	}
	if b == nil {
		return
	}
	stride := w.img.Rect.Dx() * 4
	for _, r := range b.dirty {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			src := w.img.Pix[w.img.PixOffset(r.Min.X, y):w.img.PixOffset(r.Max.X, y)]
			dst := b.pix[y*stride+r.Min.X*4:]
			// RGBA to XRGB8888 little endian: B, G, R, X
			for i := 0; i < len(src); i += 4 {
				dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], 0xff
			}
		}
		w.surface.DamageBuffer(int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()))
	}
	b.dirty = b.dirty[:0]
	b.isBusy = true
	w.surface.Attach(b.wl, 0, 0)
	cb, err := w.surface.Frame()
	if err == nil {
		w.isFramePending = true
		cb.SetDoneHandler(func(client.CallbackDoneEvent) {
			w.isFramePending = false
			w.flush()
		})
	}
	w.surface.Commit()
}

// Run dispatches events until the compositor closes the window or the
// connection fails.
func (w *Window) Run() error {
	ctx := w.display.Context()
	for {
		w.mu.Lock()
		isClosed := w.isClosed
		w.mu.Unlock()
		if isClosed {
			return nil
		}
		senderID, opcode, fd, data, err := ctx.ReadMsg()
		if err != nil {
			return fmt.Errorf("wayland: %w", err)
		}
		w.mu.Lock()
		if sender, ok := ctx.GetProxy(senderID).(client.Dispatcher); ok {
			sender.Dispatch(opcode, fd, data)
		}
		w.flush()
		w.mu.Unlock()
	}
}

// Do runs f from another goroutine than Run's, between two events, then
// shows what f invalidated.
func (w *Window) Do(f func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	f()
	w.flush()
}

func (w *Window) Close() { w.display.Context().Close() }
