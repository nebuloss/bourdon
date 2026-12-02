// Package textmeasure measures and breaks panel texts the way GrandOrgue
// does on Linux (wxGTK, Pango, HarfBuzz): a line is shaped with HarfBuzz
// and each glyph advance is rounded to a whole pixel; its height is the
// font's ascent plus descent, each rounded up. With DejaVu Sans (what
// fontconfig gives for "Sans" on Debian) this reproduces the extents wx
// measured for every text of the demo organ.
package textmeasure

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"
)

// ScreenDPI converts points to pixels, as GTK does on Xvfb.
const ScreenDPI = 96.0

// DefaultFace is the family of wxNORMAL_FONT on GTK.
const DefaultFace = "Sans"

// Face is a loaded font file.
type Face struct {
	Path string
	Data []byte
	face *font.Face
	upem float64
	asc  float64
	desc float64
}

var (
	faces     = map[string]*Face{}
	facesLock sync.Mutex
	families  map[string]bool
)

// Families lists the font families fontconfig knows. GOFont::SetName only
// keeps a face name that exists.
func Families() map[string]bool {
	facesLock.Lock()
	defer facesLock.Unlock()
	if families == nil {
		families = map[string]bool{}
		out, err := exec.Command("fc-list", ":", "family").Output()
		if err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				for _, f := range strings.Split(line, ",") {
					if f = strings.TrimSpace(f); f != "" {
						families[f] = true
					}
				}
			}
		}
	}
	return families
}

// LoadFace returns the font file fontconfig picks for a family.
func LoadFace(family string) (*Face, error) {
	facesLock.Lock()
	defer facesLock.Unlock()
	if f, ok := faces[family]; ok {
		return f, nil
	}
	out, err := exec.Command("fc-match", "-f", "%{file}", family).Output()
	if err != nil {
		return nil, fmt.Errorf("fc-match %s: %w", family, err)
	}
	path := strings.TrimSpace(string(out))
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parsed, err := font.ParseTTF(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	ext, _ := parsed.FontHExtents()
	f := &Face{Path: path, Data: data, face: parsed, upem: float64(parsed.Upem()),
		asc: float64(ext.Ascender), desc: -float64(ext.Descender)}
	faces[family] = f
	return f, nil
}

// PixelSize is the size in pixels of a font of this many points.
func PixelSize(points int) float64 { return float64(points) * ScreenDPI / 72 }

// Advances are the pixel advances of the shaped glyphs of a line (each
// rounded), with the runes each glyph starts at.
func (f *Face) Advances(text string, points int) (advances []int, clusters []int) {
	runes := []rune(text)
	if len(runes) == 0 {
		return nil, nil
	}
	var shaper shaping.HarfbuzzShaper
	// shape at one pixel per font unit, then scale: go-text rounds sizes
	out := shaper.Shape(shaping.Input{Text: runes, RunEnd: len(runes),
		Direction: di.DirectionLTR, Face: f.face, Size: fixed.I(int(f.upem)),
		Script: language.Latin, Language: language.NewLanguage("en")})
	scale := PixelSize(points) / f.upem
	for _, g := range out.Glyphs {
		advances = append(advances, int(math.Round(float64(g.XAdvance)/64*scale)))
		clusters = append(clusters, g.ClusterIndex)
	}
	return advances, clusters
}

// Ascent is the rounded-up ascent in pixels.
func (f *Face) Ascent(points int) int {
	return int(math.Ceil(f.asc * PixelSize(points) / f.upem))
}

// Extent is the width and height of a line, as wxDC::GetTextExtent gives it.
func (f *Face) Extent(text string, points int) (int, int) {
	advances, _ := f.Advances(text, points)
	width := 0
	for _, a := range advances {
		width += a
	}
	px := PixelSize(points)
	return width, int(math.Ceil(f.asc*px/f.upem)) + int(math.Ceil(f.desc*px/f.upem))
}

// FontScale is GOGUIPanelWidget::initFont: 62 / the height of a 39 pt "M".
func (f *Face) FontScale() float64 {
	_, h := f.Extent("M", 39)
	return 62.0 / float64(h)
}

// Wrap is GODC::WrapText: words are joined while "line word" fits in width
// (the first word of a line is measured with a leading space), spaces and
// newlines inside a word shorter than 2 characters do not break.
func (f *Face) Wrap(text string, points, width int) string {
	runes := []rune(text)
	var out, line, work string
	for i := 0; i <= len(runes); i++ {
		c := rune(0)
		if i < len(runes) {
			c = runes[i]
		}
		isSpace := c == ' ' || c == '\n'
		mayBreak := isSpace && len([]rune(work)) >= 2
		if mayBreak || i == len(runes) {
			if work == "" {
				continue
			}
			if w, _ := f.Extent(line+" "+work, points); w > width {
				if out == "" {
					out = line
				} else {
					out = out + "\n" + line
				}
				line = ""
			}
			if line == "" {
				line = work
			} else {
				line = line + " " + work
			}
			work = ""
		} else if isSpace {
			if work != "" && !strings.HasSuffix(work, " ") {
				work += " "
			}
		} else {
			work += string(c)
		}
	}
	if out == "" {
		return line
	}
	return out + "\n" + line
}
