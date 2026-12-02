package shell

import (
	"image/color"

	"github.com/nebuloss/bourdon/ui/internal/console"
	"github.com/nebuloss/bourdon/ui/internal/theme"
)

// mix is a from a to b by t (a Material state layer: the "on" colour over
// a surface, 0.12 for pressed).
func mix(a, b color.RGBA, t float64) color.RGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 0xff}
}

// applyScheme sets the colours of the shell and of the panels.
func applyScheme(sc theme.Scheme) {
	barColour = sc.SurfaceContainer
	buttonColour = sc.SurfaceContainerHigh
	pressedColour = mix(sc.SurfaceContainerHigh, sc.OnSurface, 0.12)
	menuColour = sc.Surface
	currentColour = sc.SecondaryContainer
	textColour = sc.OnSurface
	dimTextColour = sc.Outline
	errorColour = sc.Error
	separatorColor = sc.OutlineVariant

	sidebarColour = sc.SurfaceContainerLow
	paneColour = sc.Surface
	cardColour = sc.SurfaceContainerHigh
	controlColour = sc.SurfaceContainerHighest
	controlPressed = mix(sc.SurfaceContainerHighest, sc.OnSurface, 0.16)
	accentColour = sc.Primary
	accentPressed = mix(sc.Primary, sc.OnPrimary, 0.16)
	onAccentColour = sc.OnPrimary
	selectedColour = sc.SecondaryContainer
	onSelectedColour = sc.OnSecondaryContainer
	lineColour = sc.OutlineVariant
	subTextColour = sc.OnSurfaceVariant
	goodColour = sc.Good

	meterColour = sc.Good
	meterHotColour = sc.Warning
	meterClipColor = sc.Error
	meterBgColour = sc.SurfaceContainerLowest

	swatchColours = map[string]color.RGBA{}
	for _, seed := range theme.Seeds {
		swatchColours[seed.Name] = theme.New(seed.Name).Primary
	}
	console.ApplyScheme(sc)
}

func init() { applyScheme(theme.New("")) }

// setColour changes the colour of the console.
func (s *Shell) setColour(seed string) {
	if s.prefs.Colour == seed {
		return
	}
	s.prefs.Colour = seed
	s.savePrefs()
	applyScheme(theme.New(seed))
	if s.screen != nil {
		s.Resize(s.screen)
	}
}
