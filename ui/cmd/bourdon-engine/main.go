// Command bourdon-engine drives GrandOrgue's engine library from the command
// line, to check it without a screen.
//
//	bourdon-engine scene [-instance name] <organ> <dir>
//	bourdon-engine play [-instance name] [-hold 2s] <organ>
//	bourdon-engine peak <file.wav>
//	bourdon-engine settings [-instance name] [organ]
//
// scene writes the scene of an organ as the engine exports it, texts laid
// out by the UI's text measurement: <dir>/scene.json and
// <dir>/images/NNNN.png, the layout of GrandOrgue --dump-scene, so
// bourdon-scene compare-scenes and render work on it.
//
// play loads an organ with its samples and the audio device of the
// settings, draws a stop, holds a key and prints what the engine reports.
// peak measures a recording of it (16-bit WAV).
//
// settings prints the console settings as JSON (audio devices, MIDI
// inputs, and the manuals and their keyboards when an organ is given).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/nebuloss/bourdon/ui/internal/engine"
)

const usage = `usage: bourdon-engine scene [-instance name] <organ> <dir>
       bourdon-engine play [-instance name] [-hold 2s] <organ>
       bourdon-engine peak <file.wav>
       bourdon-engine settings [-instance name] [organ]`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	instance := flags.String("instance", "bourdon-engine", "GrandOrgue instance (settings)")
	hold := flags.Duration("hold", 2*time.Second, "how long the key is held (play)")
	flags.Parse(os.Args[2:])
	var err error
	switch {
	case os.Args[1] == "scene" && flags.NArg() == 2:
		err = writeScene(*instance, flags.Arg(0), flags.Arg(1))
	case os.Args[1] == "play" && flags.NArg() == 1:
		err = play(*instance, flags.Arg(0), *hold)
	case os.Args[1] == "peak" && flags.NArg() == 1:
		err = peak(flags.Arg(0))
	case os.Args[1] == "settings" && flags.NArg() <= 1:
		err = printSettings(*instance, flags.Arg(0))
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "bourdon-engine:", err)
		os.Exit(1)
	}
}

func printSettings(instance, organ string) error {
	e, err := engine.New(instance, "")
	if err != nil {
		return err
	}
	defer e.Close()
	if organ != "" {
		if err := e.Load(organ, false); err != nil {
			return err
		}
	}
	s, err := e.Settings(true)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(s)
}

func writeScene(instance, organ, dir string) error {
	e, err := engine.New(instance, "")
	if err != nil {
		return err
	}
	defer e.Close()
	if err := e.Load(organ, false); err != nil {
		return err
	}
	sc, err := e.Scene()
	if err != nil {
		return err
	}
	imgs, err := e.Images(sc)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o755); err != nil {
		return err
	}
	for i := range sc.Images {
		info := &sc.Images[i]
		info.File = fmt.Sprintf("images/%04d.png", info.ID)
		f, err := os.Create(filepath.Join(dir, info.File))
		if err != nil {
			return err
		}
		err = png.Encode(f, imgs[info.ID])
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return sc.Save(dir)
}
