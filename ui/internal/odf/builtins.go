package odf

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// creators are GrandOrgue's element creators, in GOOrganController order
// (GetButtonControl asks them in this order and takes the first match).
var creators = []string{
	"combinations/GOSetter.cpp",
	"GOAudioRecorder.cpp",
	"midi/GOMidiPlayer.cpp",
	"midi/GOMidiRecorder.cpp",
	"GOMetronome.cpp",
}

// loops in GOSetter::Load that Init buttons with computed labels
var loops = map[string]func(i int) string{
	"ID_SETTER_L":       func(i int) string { return fmt.Sprintf("__%d", i) },
	"ID_SETTER_GENERAL": func(i int) string { return strconv.Itoa(i + 1) },
}

// GOSetter::GetLabelControl and GetEnclosure for is_panel = true; the
// other creators give panels no label and no enclosure
var builtinLabels = map[string]string{
	"Label": "sequencer position", "SequencerLabel": "sequencer position",
	"CrescendoLabel": "crescendo position", "GeneralLabel": "general bank",
	"PitchLabel": "organ pitch", "TemperamentLabel": "temperament",
	"TransposeLabel": "transpose", "CurrFileName": "current file name",
}

// buttons GOSetter::Load shows engaged on a fresh setter
var builtinEngaged = map[string]bool{"Regular": true}

var (
	constRE = regexp.MustCompile(`(\w+::\w+)\s*=\s*wxT\("([^"]*)"\)`)
	tableRE = regexp.MustCompile(`ButtonDefinitionEntry \w+\[\] = \{(.*?)\};`)
	entryRE = regexp.MustCompile(`\{\s*(wxT\("[^"]*"\)|\w+::\w+)\s*,\s*(?:\w+::)?(\w+)\s*,\s*(true|false)\s*,\s*(true|false)\s*,\s*(true|false)`)
	initRE  = regexp.MustCompile(`m_buttons\[(\w+)\]->Init\(\s*cfg\s*,\s*[^,]+,\s*_\("([^"]*)"\)\s*\)`)
	idNumRE = regexp.MustCompile(`^(\w*?)(\d+)$`)
	spaceRE = regexp.MustCompile(`\s+`)
)

// ExtractBuiltins reads GrandOrgue's C++ sources (the top of a GrandOrgue
// tree) and returns the JSON of go-builtins.json: for every button a panel
// element can name, whether it is a piston and its label.
func ExtractBuiltins(top string) ([]byte, error) {
	base := filepath.Join(top, "src", "grandorgue")
	type entry struct {
		Label     string `json:"label"`
		IsPiston  bool   `json:"isPiston"`
		IsEngaged bool   `json:"isEngaged"`
	}
	buttons := map[string]entry{}
	for _, rel := range creators {
		data, err := os.ReadFile(filepath.Join(base, rel))
		if err != nil {
			return nil, err
		}
		consts := map[string]string{}
		for _, m := range constRE.FindAllStringSubmatch(string(data), -1) {
			consts[m[1]] = m[2]
		}
		flat := spaceRE.ReplaceAllString(string(data), " ")
		table := tableRE.FindStringSubmatch(flat)
		if table == nil {
			return nil, fmt.Errorf("%s: no button table", rel)
		}
		labels := map[string]string{}
		for _, m := range initRE.FindAllStringSubmatch(flat, -1) {
			labels[m[1]] = m[2]
		}
		for _, m := range entryRE.FindAllStringSubmatch(table[1], -1) {
			nameExpr, id, isPublic, isPiston := m[1], m[2], m[3], m[5]
			name := consts[nameExpr]
			if strings.HasPrefix(nameExpr, "wxT") {
				name = nameExpr[5 : len(nameExpr)-2]
			}
			if name == "" || isPublic != "true" {
				continue
			}
			if _, seen := buttons[name]; seen {
				continue
			}
			label, ok := labels[id]
			if !ok {
				if n := idNumRE.FindStringSubmatch(id); n != nil && loops[n[1]] != nil {
					i, _ := strconv.Atoi(n[2])
					label, ok = loops[n[1]](i), true
				}
			}
			if !ok {
				return nil, fmt.Errorf("%s: no label for %s (%s)", rel, name, id)
			}
			buttons[name] = entry{Label: label, IsPiston: isPiston == "true", IsEngaged: builtinEngaged[name]}
		}
	}
	out, err := json.MarshalIndent(map[string]any{
		"buttons": buttons, "labels": builtinLabels,
		"enclosures": map[string]any{"Swell": map[string]any{"name": "Crescendo", "value": 0}},
	}, "", " ")
	return append(out, '\n'), err
}
