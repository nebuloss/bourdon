// Package theme makes the console's colours the way Material You does: a
// seed colour gives tonal palettes (one hue, a chroma, every tone from
// black to white), and each role of the dark scheme takes a tone of one of
// them. Tones are CIE L* (0 black, 100 white); colours are built in OKLCH,
// whose lightness follows L* closely enough for this.
package theme

import (
	"image/color"
	"math"
)

// Seed is a colour a scheme can be made from.
type Seed struct {
	Name  string
	Title string
	RGB   color.RGBA
}

// Seeds are the colours offered; the first is the default.
var Seeds = []Seed{
	{"brown", "Brown", color.RGBA{0x8b, 0x5a, 0x2b, 0xff}},
	{"orange", "Orange", color.RGBA{0xe8, 0x71, 0x0a, 0xff}},
	{"blue", "Blue", color.RGBA{0x1a, 0x73, 0xe8, 0xff}},
	{"green", "Green", color.RGBA{0x2e, 0x7d, 0x32, 0xff}},
	{"purple", "Purple", color.RGBA{0x7e, 0x57, 0xc2, 0xff}},
	{"red", "Red", color.RGBA{0xc6, 0x28, 0x28, 0xff}},
}

// Scheme is the colour of each role of the interface (Material 3 names).
type Scheme struct {
	Seed string

	Surface, SurfaceContainerLowest, SurfaceContainerLow, SurfaceContainer,
	SurfaceContainerHigh, SurfaceContainerHighest color.RGBA
	OnSurface, OnSurfaceVariant, Outline, OutlineVariant color.RGBA

	Primary, OnPrimary, PrimaryContainer, OnPrimaryContainer         color.RGBA
	Secondary, OnSecondary, SecondaryContainer, OnSecondaryContainer color.RGBA
	Tertiary, OnTertiary, TertiaryContainer, OnTertiaryContainer     color.RGBA
	Error, Warning, Good                                             color.RGBA

	// two more accents in the seed's light, at other hues (tremulants,
	// switches)
	Extra1, OnExtra1, Extra2, OnExtra2 color.RGBA

	// manual keys
	Natural, NaturalPressed, Sharp color.RGBA

	// the organ console: a lit, tinted desk (top and bottom of its
	// gradient) on a background, its knobs at rest and their rings
	DeskBackground, DeskTop, DeskBottom, Knob, KnobRing, OnKnob, Piston color.RGBA
	// drawn stops: a strong tone of the seed (couplers of the tertiary,
	// tremulants of an extra hue), clear against the cream knobs
	Engaged, EngagedCoupler, EngagedTremulant, OnEngaged, Shadow color.RGBA
}

// Palette is a hue and chroma (OKLCH); Tone gives its colours.
type Palette struct{ Hue, Chroma float64 }

// Tone is the palette's colour at a tone, its chroma lowered until it is
// in sRGB.
func (p Palette) Tone(t float64) color.RGBA {
	y := lstarToY(t)
	l := math.Cbrt(y)
	lo, hi := 0.0, p.Chroma
	if r, g, b, ok := oklch(l, hi, p.Hue); ok {
		return rgba(r, g, b)
	}
	for range 20 {
		mid := (lo + hi) / 2
		if _, _, _, ok := oklch(l, mid, p.Hue); ok {
			lo = mid
		} else {
			hi = mid
		}
	}
	r, g, b, _ := oklch(l, lo, p.Hue)
	return rgba(r, g, b)
}

// New makes the dark scheme of a seed (by name; the default when unknown).
func New(seed string) Scheme {
	sd := Seeds[0]
	for _, s := range Seeds {
		if s.Name == seed {
			sd = s
		}
	}
	_, c, h := toOklch(sd.RGB)
	primary := Palette{h, max(c, 0.09)}
	secondary := Palette{h, 0.045}
	tertiary := Palette{h + 60, max(c*0.75, 0.07)}
	neutral := Palette{h, 0.02}
	variant := Palette{h, 0.028}
	extra1 := Palette{h + 140, 0.11}
	extra2 := Palette{h - 100, 0.11}
	desk := Palette{h, max(0.03, min(c*0.35, 0.05))}
	cream := Palette{80, 0.05}
	return Scheme{
		Seed:                    sd.Name,
		Surface:                 neutral.Tone(13),
		SurfaceContainerLowest:  neutral.Tone(8),
		SurfaceContainerLow:     neutral.Tone(17),
		SurfaceContainer:        neutral.Tone(20),
		SurfaceContainerHigh:    neutral.Tone(24),
		SurfaceContainerHighest: neutral.Tone(30),
		OnSurface:               neutral.Tone(92),
		OnSurfaceVariant:        variant.Tone(78),
		Outline:                 variant.Tone(58),
		OutlineVariant:          variant.Tone(32),

		Primary:              primary.Tone(78),
		OnPrimary:            primary.Tone(20),
		PrimaryContainer:     primary.Tone(32),
		OnPrimaryContainer:   primary.Tone(90),
		Secondary:            secondary.Tone(80),
		OnSecondary:          secondary.Tone(20),
		SecondaryContainer:   secondary.Tone(36),
		OnSecondaryContainer: secondary.Tone(90),
		Tertiary:             tertiary.Tone(80),
		OnTertiary:           tertiary.Tone(20),
		TertiaryContainer:    tertiary.Tone(32),
		OnTertiaryContainer:  tertiary.Tone(90),
		Error:                Palette{25, 0.14}.Tone(72),
		Warning:              Palette{75, 0.13}.Tone(80),
		Good:                 Palette{150, 0.13}.Tone(75),

		Extra1:   extra1.Tone(78),
		OnExtra1: extra1.Tone(20),
		Extra2:   extra2.Tone(78),
		OnExtra2: extra2.Tone(20),

		Natural:        neutral.Tone(93),
		NaturalPressed: primary.Tone(70),
		Sharp:          neutral.Tone(26),

		DeskBackground: desk.Tone(18),
		DeskTop:        desk.Tone(36),
		DeskBottom:     desk.Tone(27),
		// ivory knobs, as on an organ
		Knob:     cream.Tone(83),
		KnobRing: cream.Tone(64),
		OnKnob:   Palette{55, 0.06}.Tone(12),
		Piston:   cream.Tone(80),

		Engaged:          Palette{h, max(c, 0.14)}.Tone(58),
		EngagedCoupler:   Palette{h + 60, max(c, 0.12)}.Tone(58),
		EngagedTremulant: Palette{h + 140, 0.12}.Tone(58),
		OnEngaged:        Palette{h, 0.02}.Tone(99),
		Shadow:           desk.Tone(10),
	}
}

func lstarToY(t float64) float64 {
	if t > 8 {
		v := (t + 16) / 116
		return v * v * v
	}
	return t / 903.2963
}

func rgba(r, g, b float64) color.RGBA {
	enc := func(v float64) uint8 {
		v = max(0, min(1, v))
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		return uint8(math.Round(v * 255))
	}
	return color.RGBA{enc(r), enc(g), enc(b), 0xff}
}

// oklch gives linear sRGB, and whether it is in gamut.
func oklch(l, c, hue float64) (r, g, b float64, ok bool) {
	h := hue * math.Pi / 180
	a, bb := c*math.Cos(h), c*math.Sin(h)
	l1 := l + 0.3963377774*a + 0.2158037573*bb
	m1 := l - 0.1055613458*a - 0.0638541728*bb
	s1 := l - 0.0894841775*a - 1.2914855480*bb
	l1, m1, s1 = l1*l1*l1, m1*m1*m1, s1*s1*s1
	r = 4.0767416621*l1 - 3.3077115913*m1 + 0.2309699292*s1
	g = -1.2684380046*l1 + 2.6097574011*m1 - 0.3413193965*s1
	b = -0.0041960863*l1 - 0.7034186147*m1 + 1.7076147010*s1
	const e = 1e-4
	ok = r >= -e && r <= 1+e && g >= -e && g <= 1+e && b >= -e && b <= 1+e
	return r, g, b, ok
}

func toOklch(c color.RGBA) (l, ch, hue float64) {
	dec := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	r, g, b := dec(c.R), dec(c.G), dec(c.B)
	l1 := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m1 := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s1 := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	l = 0.2104542553*l1 + 0.7936177850*m1 - 0.0040720468*s1
	a := 1.9779984951*l1 - 2.4285922050*m1 + 0.4505937099*s1
	bb := 0.0259040371*l1 + 0.7827717662*m1 - 0.8086757660*s1
	return l, math.Hypot(a, bb), math.Atan2(bb, a) * 180 / math.Pi
}
