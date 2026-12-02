package odf

import "testing"

func TestReaderQuirks(t *testing.T) {
	r := ParseODF([]byte("[G]\r\nA=#FF0000 ; comment\r\nB= y \r\nC=12abc\r\nE=\r\n"))
	if c := r.Colour("G", "A", false, "BLACK"); c != (Colour{165, 0, 0}) {
		t.Errorf("hex colour: %v, want GrandOrgue's (165, 0, 0)", c)
	}
	if !r.Bool("G", "B", false, false) {
		t.Error("trimmed boolean")
	}
	if n := r.Int("G", "C", 0, 99, false, 0); n != 12 {
		t.Errorf("leading integer: %d", n)
	}
	if s := r.StringTrim("G", "E", false, "def"); s != "def" {
		t.Errorf("empty trimmed value should be missing: %q", s)
	}
	if s := r.String("g", "a", false, ""); s != "#FF0000" {
		t.Errorf("case-insensitive fallback: %q", s)
	}
}

func TestBuiltinFile(t *testing.T) {
	for name, want := range map[string]string{
		"wood17": "Wood17.jpg", "wood18": "Wood17.jpg", "drawstop06_on": "drawstop06on.png",
		"label08": "label08.png", "enclosureB03": "EnclosureB03.png",
		"Manual01Off_Sharp": "ManualSharpBlackUp01.png", "PedalInverted02On_Natural": "PedalNaturalBlackDown02.png",
		"ManualInvertedWood01On_C": "ManualCBlackDown01.png",
	} {
		if got, _, ok := BuiltinFile(name); !ok || got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	for _, name := range []string{"label09", "wood65", "drawstop08_on", "PedalWood01On_Natural"} {
		if _, _, ok := BuiltinFile(name); ok {
			t.Errorf("%s should not be a built-in image", name)
		}
	}
	if _, rot, _ := BuiltinFile("wood18"); !rot {
		t.Error("even woods are rotated")
	}
}
