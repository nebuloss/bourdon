package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"github.com/nebuloss/bourdon/ui/internal/engine"
	"github.com/nebuloss/bourdon/ui/internal/scene"
)

// play loads an organ with sound, draws its first stop of the main panel,
// holds a key of its first manual and prints what the engine reports.
func play(instance, organ string, hold time.Duration) error {
	e, err := engine.New(instance, "")
	if err != nil {
		return err
	}
	defer e.Close()
	var peakMeter float64
	go e.Watch(func(events []engine.Event, err error) bool {
		for _, ev := range events {
			switch ev.Type {
			case "meters":
				for _, v := range ev.Values[min(1, len(ev.Values)):] {
					peakMeter = max(peakMeter, v)
				}
			case "message":
				fmt.Fprintf(os.Stderr, "bourdon-engine: %s: %s %s\n", ev.Level, ev.Title, ev.Text)
			case "element":
				fmt.Fprintf(os.Stderr, "bourdon-engine: panel %d element %d (%s) changed\n",
					ev.Panel, ev.Element.Index, ev.Element.Kind)
			}
		}
		return err == nil
	})
	start := time.Now()
	if err := e.Load(organ, true); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "bourdon-engine: loaded with samples in %v\n", time.Since(start))
	if err := e.Set("meters", "1"); err != nil {
		return err
	}
	sc, err := e.Scene()
	if err != nil {
		return err
	}
	p := &sc.Panels[0]
	var stop, manual *scene.Element
	for i := range p.Elements {
		el := &p.Elements[i]
		if stop == nil && el.Kind == "button" && el.Control != nil && !el.IsPiston &&
			(el.Control.Type == "Stop" || el.Control.Type == "Switch") && !el.ButtonState.IsEngaged {
			stop = el
		}
		if manual == nil && el.Kind == "manual" && len(el.Keys) > 0 {
			manual = el
		}
	}
	if stop == nil || manual == nil {
		return errors.New("no stop or no manual on the main panel")
	}
	centre := func(r scene.Rect) (int, int) { return r.X() + r.W()/2, r.Y() + r.H()/2 }
	x, y := centre(stop.MouseRect)
	if r := stop.MouseRadius; r != 0 {
		x, y = stop.MouseRect.X()+r, stop.MouseRect.Y()+r
	}
	fmt.Fprintf(os.Stderr, "bourdon-engine: drawing %s\n", stop.Control.Name)
	e.Mouse(0, engine.Press, x, y, 0)
	e.Mouse(0, engine.Release, x, y, 0)
	key := manual.Keys[len(manual.Keys)/2]
	x, y = centre(key.MouseRect)
	time.Sleep(200 * time.Millisecond)
	fmt.Fprintf(os.Stderr, "bourdon-engine: holding key %d of %s for %v\n", key.MidiNumber, manual.Control.Name, hold)
	e.Mouse(0, engine.Press, x, y, 0)
	time.Sleep(hold)
	// a click toggles a key, as in GrandOrgue: click again to release it
	e.Mouse(0, engine.Release, x, y, 0)
	e.Mouse(0, engine.Press, x, y, 0)
	e.Mouse(0, engine.Release, x, y, 0)
	time.Sleep(time.Second)
	fmt.Fprintf(os.Stderr, "bourdon-engine: highest output meter %.3f\n", peakMeter)
	return nil
}

// peak prints the peak and RMS level of a 16-bit PCM WAV file, in dBFS.
func peak(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return fmt.Errorf("%s: not a WAV file", path)
	}
	// find the data chunk
	pos := 12
	for pos+8 <= len(data) && string(data[pos:pos+4]) != "data" {
		pos += 8 + int(binary.LittleEndian.Uint32(data[pos+4:pos+8]))
	}
	if pos+8 > len(data) {
		return io.ErrUnexpectedEOF
	}
	samples := data[pos+8:]
	var maxAbs, sum float64
	n := len(samples) / 2
	for i := 0; i < n; i++ {
		v := float64(int16(binary.LittleEndian.Uint16(samples[2*i:]))) / 32768
		maxAbs = max(maxAbs, math.Abs(v))
		sum += v * v
	}
	db := func(v float64) float64 { return 20 * math.Log10(max(v, 1e-10)) }
	fmt.Printf("samples %d, peak %.1f dBFS, rms %.1f dBFS\n", n, db(maxAbs), db(math.Sqrt(sum/float64(max(n, 1)))))
	return nil
}
