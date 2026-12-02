package shell

import (
	"encoding/json"
	"github.com/nebuloss/bourdon/ui/internal/theme"
	"os"
	"path/filepath"
)

// prefs are the console's own settings (GrandOrgue keeps the organ's).
type prefs struct {
	// PanelStyle is how panels are drawn: "modern" (flat) or "classic"
	// (the organ's pictures).
	PanelStyle string `json:"panelStyle"`
	// Colour is the seed of the colour scheme (theme.Seeds).
	Colour string `json:"colour"`
	// StartWith is the registration an organ starts with: "cleared" (all
	// stops off, as after General Cancel) or "last" (as it was left).
	StartWith string `json:"startWith"`
	// MemoryDefaults: compression in memory was turned on once (GrandOrgue
	// leaves it off: twice the memory for nothing on a console)
	MemoryDefaults bool `json:"memoryDefaults"`
	// LastOrgan is the organ that loaded last (organKey); LoadingOrgan the
	// one loading, cleared when it ends: still set at start, it stopped the
	// console (out of memory) and is not loaded again by itself.
	LastOrgan    string `json:"lastOrgan"`
	LoadingOrgan string `json:"loadingOrgan"`
}

func prefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "bourdon", "prefs.json")
}

func loadPrefs() prefs {
	p := prefs{PanelStyle: "modern", Colour: theme.Seeds[0].Name, StartWith: "cleared"}
	if path := prefsPath(); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &p)
		}
	}
	return p
}

func (s *Shell) savePrefs() {
	path := prefsPath()
	if path == "" {
		return
	}
	data, _ := json.MarshalIndent(s.prefs, "", "  ")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
		err = os.WriteFile(path, append(data, '\n'), 0o644)
		if err != nil {
			s.Log("bourdon: %v", err)
		}
	}
}

func (s *Shell) isModern() bool { return s.prefs.PanelStyle != "classic" }

// setPanelStyle draws the panels another way from now on.
func (s *Shell) setPanelStyle(style string) {
	if s.prefs.PanelStyle == style {
		return
	}
	s.prefs.PanelStyle = style
	s.savePrefs()
	s.showPanel(s.panel)
}
