// Command bourdon-scene builds, draws and checks GrandOrgue panel scenes
// (docs/scene.md).
//
//	bourdon-scene odf [-images <dir>] <organ (.organ or .orgue)> <out dir>
//	bourdon-scene render [-simple] [-no-cache] <scene dir> <panel> <out.png>
//	bourdon-scene compare-panel [-tolerance N] [-out prefix] <reference.png> <rendered.png> <scene dir> <panel>
//	bourdon-scene compare-scenes <expected scene dir> <actual scene dir>
//	bourdon-scene builtins <grandorgue tree>
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/nebuloss/bourdon/ui/internal/check"
	"github.com/nebuloss/bourdon/ui/internal/odf"
	"github.com/nebuloss/bourdon/ui/internal/render"
	"github.com/nebuloss/bourdon/ui/internal/scene"
)

func usage() {
	fmt.Fprint(os.Stderr, `usage:
  bourdon-scene odf [-images <GrandOrgue src/images>] <organ> <out dir>
      build the scene of the panels an ODF defines, without GrandOrgue
  bourdon-scene render [-simple] [-no-cache] <scene dir> <panel index> <out.png>
      draw a panel like stock GrandOrgue
  bourdon-scene compare-panel [-tolerance N] [-out prefix] <reference.png> <rendered.png> <scene dir> <panel index>
      only texts may differ by more than N; exit 1 otherwise
  bourdon-scene compare-scenes <expected scene dir> <actual scene dir>
      element by element; exit 1 on a layout difference
  bourdon-scene builtins <grandorgue tree>
      print the built-in controls table (internal/odf/go-builtins.json)
`)
	os.Exit(2)
}

func die(err error) {
	fmt.Fprintln(os.Stderr, "bourdon-scene:", err)
	os.Exit(1)
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	fs.Usage = usage
	switch cmd {
	case "odf":
		images := fs.String("images", filepath.Join("grandorgue", "src", "images"),
			"GrandOrgue's src/images")
		fs.Parse(args)
		if fs.NArg() != 2 {
			usage()
		}
		sc, err := odf.Write(fs.Arg(0), *images, fs.Arg(1))
		if err != nil {
			die(err)
		}
		fmt.Printf("%s: %d panels, %d images -> %s\n", sc.Organ, len(sc.Panels), len(sc.Images), fs.Arg(1))
	case "render":
		simple := fs.Bool("simple", false, "one alpha-blended pass")
		noCache := fs.Bool("no-cache", false, "composite over the background for every image in pass 2")
		fs.Parse(args)
		if fs.NArg() != 3 {
			usage()
		}
		sc, p := loadPanel(fs.Arg(0), fs.Arg(1))
		img := render.New(fs.Arg(0), sc, render.Options{Simple: *simple, NoCache: *noCache}).Render(p)
		savePNG(fs.Arg(2), img)
		fmt.Printf("%s: %dx%d -> %s\n", p.Name, p.Width, p.Height, fs.Arg(2))
	case "compare-panel":
		tolerance := fs.Int("tolerance", 0, "allowed channel difference outside texts")
		out := fs.String("out", "", "write <prefix>-diff.png and <prefix>-rects.png")
		fs.Parse(args)
		if fs.NArg() != 4 {
			usage()
		}
		_, p := loadPanel(fs.Arg(2), fs.Arg(3))
		res, err := check.ComparePanel(loadPNG(fs.Arg(0)), loadPNG(fs.Arg(1)), p, *tolerance)
		if err != nil {
			die(err)
		}
		fmt.Printf("pixels: %d, differing by more than %d: %d, of which outside texts: %d\n",
			res.Pixels, *tolerance, res.Differing, res.DifferingOutsideText)
		fmt.Printf("max channel difference: %d overall, %d outside texts\n", res.MaxDiff, res.MaxDiffOutsideText)
		var idx []int
		for i := range res.ByElement {
			idx = append(idx, i)
		}
		sort.Ints(idx)
		for _, i := range idx {
			e := p.Elements[i]
			fmt.Printf("  element %d (%s %s): %d non-text pixels differ\n", i, e.Kind, e.Group, res.ByElement[i])
		}
		if *out != "" {
			savePNG(*out+"-diff.png", res.Diff)
			savePNG(*out+"-rects.png", res.Rects)
		}
		if res.DifferingOutsideText > 0 {
			os.Exit(1)
		}
	case "compare-scenes":
		fs.Parse(args)
		if fs.NArg() != 2 {
			usage()
		}
		expected, err := scene.Load(fs.Arg(0))
		if err != nil {
			die(err)
		}
		actual, err := scene.Load(fs.Arg(1))
		if err != nil {
			die(err)
		}
		if check.CompareScenes(expected, actual, os.Stdout) > 0 {
			os.Exit(1)
		}
	case "builtins":
		fs.Parse(args)
		if fs.NArg() != 1 {
			usage()
		}
		data, err := odf.ExtractBuiltins(fs.Arg(0))
		if err != nil {
			die(err)
		}
		os.Stdout.Write(data)
	default:
		usage()
	}
}

func loadPanel(dir, index string) (*scene.Scene, *scene.Panel) {
	sc, err := scene.Load(dir)
	if err != nil {
		die(err)
	}
	i, err := strconv.Atoi(index)
	if err != nil || i < 0 || i >= len(sc.Panels) {
		die(fmt.Errorf("no panel %s", index))
	}
	return sc, &sc.Panels[i]
}

func loadPNG(path string) image.Image {
	f, err := os.Open(path)
	if err != nil {
		die(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		die(fmt.Errorf("%s: %w", path, err))
	}
	return img
}

func savePNG(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		die(err)
	}
	if err := png.Encode(f, img); err != nil {
		die(err)
	}
	if err := f.Close(); err != nil {
		die(err)
	}
}
