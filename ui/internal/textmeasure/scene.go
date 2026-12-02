package textmeasure

import (
	"strings"

	"github.com/nebuloss/bourdon/ui/internal/scene"
)

// Lines breaks a text like GODC::DrawText and measures each line like
// GOGUISceneWriter::WriteText does with wx: an empty line is as high as
// "W" and has no width.
func (f *Face) Lines(text string, points, breakWidth int) []scene.Line {
	lines := []scene.Line{}
	wrapped := f.Wrap(text, points, breakWidth)
	if wrapped == "" {
		return lines
	}
	for _, line := range strings.Split(wrapped, "\n") {
		measured := line
		if line == "" {
			measured = "W"
		}
		w, h := f.Extent(measured, points)
		if line == "" {
			w = 0
		}
		lines = append(lines, scene.Line{Text: line, Width: w, Height: h})
	}
	return lines
}

// FaceName is the family GOFont draws with: its name when fontconfig knows
// it (wxFont::SetFaceName fails otherwise), else wxNORMAL_FONT's.
func FaceName(name string) string {
	if name != "" && Families()[name] {
		return name
	}
	return DefaultFace
}

// LayoutScene completes the texts of a scene exported without text
// measurement (the engine library): face, scaled size and lines, and the
// scene's font scale when it is missing.
func LayoutScene(sc *scene.Scene) error {
	if sc.FontScale == 0 {
		face, err := LoadFace(DefaultFace)
		if err != nil {
			return err
		}
		sc.FontScale = face.FontScale()
	}
	for p := range sc.Panels {
		for i := range sc.Panels[p].Elements {
			if err := LayoutElement(&sc.Panels[p].Elements[i], sc.FontScale); err != nil {
				return err
			}
		}
	}
	return nil
}

// LayoutElement completes the text of one element, see LayoutScene.
func LayoutElement(e *scene.Element, fontScale float64) error {
	t := e.Text
	if t == nil || t.Lines != nil {
		return nil
	}
	for _, name := range t.Font.Names {
		if Families()[name] {
			t.Font.Name = name
		}
	}
	t.Font.Face = FaceName(t.Font.Name)
	face, err := LoadFace(t.Font.Face)
	if err != nil {
		return err
	}
	t.Font.ScaledPoints = int(float64(t.Font.Points) * fontScale)
	t.Lines = face.Lines(t.Text, t.Font.ScaledPoints, t.BreakWidth)
	return nil
}
