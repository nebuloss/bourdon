// Package scene holds the panel scene format of docs/scene.md: what a
// renderer needs to draw GrandOrgue panels, as written by the fork
// (GrandOrgue --dump-scene) or built from an ODF by package odf.
package scene

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Format is the version written in scene.json.
const Format = 1

// Rect is [x, y, width, height] in unscaled panel pixels.
type Rect [4]int

// Point is [x, y].
type Point [2]int

func (r Rect) X() int { return r[0] }
func (r Rect) Y() int { return r[1] }
func (r Rect) W() int { return r[2] }
func (r Rect) H() int { return r[3] }

type Scene struct {
	Format    int         `json:"format"`
	Organ     string      `json:"organ"`
	FontScale float64     `json:"fontScale"`
	Panels    []Panel     `json:"panels"`
	Images    []ImageInfo `json:"images"`
}

type Panel struct {
	Index         int       `json:"index"`
	Name          string    `json:"name"`
	GroupName     string    `json:"groupName"`
	Width         int       `json:"width"`
	Height        int       `json:"height"`
	IsOpenAtStart bool      `json:"isOpenAtStart"`
	Elements      []Element `json:"elements"`
}

type ImageInfo struct {
	ID        int    `json:"id"`
	Source    string `json:"source"`
	Mask      string `json:"mask"`
	IsBuiltIn bool   `json:"isBuiltIn"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	HasAlpha  bool   `json:"hasAlpha"`
	File      string `json:"file"`
}

// Control is the engine object an element shows and drives.
type Control struct {
	Type  string `json:"type"`
	Group string `json:"group"`
	Name  string `json:"name"`
}

type Tile struct {
	Rect       Rect  `json:"rect"`
	TileOffset Point `json:"tileOffset"`
	Image      *int  `json:"image"`
}

type OnOff struct {
	On  int `json:"on"`
	Off int `json:"off"`
}

type Key struct {
	MidiNumber int   `json:"midiNumber"`
	IsSharp    bool  `json:"isSharp"`
	Rect       Rect  `json:"rect"`
	MouseRect  Rect  `json:"mouseRect"`
	Images     OnOff `json:"images"`
	IsDown     bool  `json:"isDown"`
}

type ButtonState struct {
	IsEngaged         bool `json:"isEngaged"`
	IsDisplayInverted bool `json:"isDisplayInverted"`
	IsReadOnly        bool `json:"isReadOnly"`
}

type EnclosureState struct {
	Value    int `json:"value"`
	MaxValue int `json:"maxValue"`
}

type Font struct {
	Name string `json:"name"`
	// Names are the face names asked for, in a scene from the engine
	// library: Name is the last one whose face exists.
	Names        []string `json:"names,omitempty"`
	Points       int      `json:"points"`
	Face         string   `json:"face"`
	ScaledPoints int      `json:"scaledPoints"`
	IsBold       bool     `json:"isBold"`
}

type Line struct {
	Text   string `json:"text"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type Text struct {
	Text       string `json:"text"`
	Rect       Rect   `json:"rect"`
	Colour     string `json:"colour"`
	Font       Font   `json:"font"`
	BreakWidth int    `json:"breakWidth"`
	IsAlignTop bool   `json:"isAlignTop"`
	Lines      []Line `json:"lines"`
}

// Element is one panel element. Which fields are set depends on Kind
// (background, manualBackground, image, button, label, enclosure, manual).
type Element struct {
	Index int
	Kind  string
	Group string
	Rect  Rect

	Control    *Control // button, label (may be nil), enclosure, manual
	Tiles      []Tile   // background, manualBackground, image
	TileOffset Point    // button, label, enclosure
	Text       *Text    // button, label, enclosure

	ManualNumber int // manualBackground, manual

	IsPiston       bool           // button
	ButtonImages   OnOff          // button
	MouseRect      Rect           // button, enclosure
	MouseRadius    int            // button
	ButtonState    ButtonState    // button
	LabelImage     *int           // label
	EnclosureImgs  []int          // enclosure
	MouseAxisStart int            // enclosure
	MouseAxisEnd   int            // enclosure
	EnclosureState EnclosureState // enclosure
	Keys           []Key          // manual
}

// wire is the JSON shape of an Element; "images" and "state" depend on
// the kind.
type wire struct {
	Index          int             `json:"index"`
	Kind           string          `json:"kind"`
	Group          string          `json:"group"`
	Rect           Rect            `json:"rect"`
	Control        *Control        `json:"control,omitempty"`
	Tiles          []Tile          `json:"tiles,omitempty"`
	ManualNumber   *int            `json:"manualNumber,omitempty"`
	IsPiston       *bool           `json:"isPiston,omitempty"`
	TileOffset     *Point          `json:"tileOffset,omitempty"`
	Images         json.RawMessage `json:"images,omitempty"`
	Image          json.RawMessage `json:"image,omitempty"`
	MouseRect      *Rect           `json:"mouseRect,omitempty"`
	MouseRadius    *int            `json:"mouseRadius,omitempty"`
	MouseAxisStart *int            `json:"mouseAxisStart,omitempty"`
	MouseAxisEnd   *int            `json:"mouseAxisEnd,omitempty"`
	State          json.RawMessage `json:"state,omitempty"`
	Text           *Text           `json:"text,omitempty"`
	Keys           []Key           `json:"keys,omitempty"`
}

func ptr[T any](v T) *T { return &v }

func raw(v any) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return data
}

func (e Element) MarshalJSON() ([]byte, error) {
	w := wire{Index: e.Index, Kind: e.Kind, Group: e.Group, Rect: e.Rect}
	switch e.Kind {
	case "background", "image":
		w.Tiles = e.Tiles
	case "manualBackground":
		w.ManualNumber = ptr(e.ManualNumber)
		w.Tiles = e.Tiles
	case "button":
		w.Control = e.Control
		w.IsPiston = ptr(e.IsPiston)
		w.TileOffset = ptr(e.TileOffset)
		w.Images = raw(e.ButtonImages)
		w.MouseRect = ptr(e.MouseRect)
		w.MouseRadius = ptr(e.MouseRadius)
		w.State = raw(e.ButtonState)
		w.Text = e.Text
	case "label":
		w.Control = e.Control
		w.TileOffset = ptr(e.TileOffset)
		w.Image = raw(e.LabelImage)
		w.Text = e.Text
	case "enclosure":
		w.Control = e.Control
		w.TileOffset = ptr(e.TileOffset)
		w.Images = raw(e.EnclosureImgs)
		w.MouseRect = ptr(e.MouseRect)
		w.MouseAxisStart = ptr(e.MouseAxisStart)
		w.MouseAxisEnd = ptr(e.MouseAxisEnd)
		w.State = raw(e.EnclosureState)
		w.Text = e.Text
	case "manual":
		w.Control = e.Control
		w.ManualNumber = ptr(e.ManualNumber)
		w.Keys = e.Keys
	}
	return json.Marshal(w)
}

func (e *Element) UnmarshalJSON(data []byte) error {
	var w wire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	*e = Element{Index: w.Index, Kind: w.Kind, Group: w.Group, Rect: w.Rect,
		Control: w.Control, Tiles: w.Tiles, Text: w.Text, Keys: w.Keys}
	if w.ManualNumber != nil {
		e.ManualNumber = *w.ManualNumber
	}
	if w.IsPiston != nil {
		e.IsPiston = *w.IsPiston
	}
	if w.TileOffset != nil {
		e.TileOffset = *w.TileOffset
	}
	if w.MouseRect != nil {
		e.MouseRect = *w.MouseRect
	}
	if w.MouseRadius != nil {
		e.MouseRadius = *w.MouseRadius
	}
	if w.MouseAxisStart != nil {
		e.MouseAxisStart = *w.MouseAxisStart
	}
	if w.MouseAxisEnd != nil {
		e.MouseAxisEnd = *w.MouseAxisEnd
	}
	var err error
	switch w.Kind {
	case "button":
		if err = json.Unmarshal(w.Images, &e.ButtonImages); err == nil {
			err = json.Unmarshal(w.State, &e.ButtonState)
		}
	case "label":
		if len(w.Image) > 0 {
			err = json.Unmarshal(w.Image, &e.LabelImage)
		}
	case "enclosure":
		if err = json.Unmarshal(w.Images, &e.EnclosureImgs); err == nil {
			err = json.Unmarshal(w.State, &e.EnclosureState)
		}
	}
	if err != nil {
		return fmt.Errorf("element %d (%s): %w", w.Index, w.Kind, err)
	}
	return nil
}

// Load reads <dir>/scene.json.
func Load(dir string) (*Scene, error) {
	data, err := os.ReadFile(filepath.Join(dir, "scene.json"))
	if err != nil {
		return nil, err
	}
	var s Scene
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	return &s, nil
}

// Save writes <dir>/scene.json.
func (s *Scene) Save(dir string) error {
	data, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "scene.json"), append(data, '\n'), 0o644)
}

// TextRects is the text rect of an element plus the boxes of its lines as
// wxDC::DrawLabel places them (a line wider than the rect spills out of
// it), with a margin for glyphs that overhang their advance width and for
// antialiasing. Empty when the element draws no text.
func (e *Element) TextRects() []Rect {
	t := e.Text
	if t == nil || t.BreakWidth == 0 || t.Text == "" || len(t.Lines) == 0 {
		return nil
	}
	rects := []Rect{t.Rect}
	x, y, bw := t.LayoutOrigin()
	for _, l := range t.Lines {
		xs := x + (bw-l.Width)/2
		rects = append(rects, Rect{xs - 4, y - 1, l.Width + 8, l.Height + 2})
		y += t.Lines[len(t.Lines)-1].Height
	}
	return rects
}

// LayoutOrigin is where wxDC::DrawLabel puts the text block (centred
// horizontally, and vertically unless IsAlignTop), and the block width.
func (t *Text) LayoutOrigin() (x, y, blockWidth int) {
	blockHeight := 0
	for _, l := range t.Lines {
		blockWidth = max(blockWidth, l.Width)
		blockHeight += l.Height
	}
	r := t.Rect
	x = (2*r.X() + r.W() - blockWidth) / 2
	y = (2*r.Y() + r.H() - blockHeight) / 2
	if t.IsAlignTop {
		y = r.Y()
	}
	return x, y, blockWidth
}

// ElementRects is what an element covers: its key rects, its tiles, or its
// bounding rect.
func (e *Element) ElementRects() []Rect {
	switch {
	case e.Kind == "manual":
		rects := make([]Rect, len(e.Keys))
		for i, k := range e.Keys {
			rects[i] = k.Rect
		}
		return rects
	case e.Tiles != nil:
		rects := make([]Rect, len(e.Tiles))
		for i, t := range e.Tiles {
			rects[i] = t.Rect
		}
		return rects
	}
	return []Rect{e.Rect}
}
