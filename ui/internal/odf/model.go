package odf

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"

	"github.com/nebuloss/bourdon/ui/internal/scene"
)

// Builtins are the controls built into GrandOrgue that a panel element can
// name with its Type (Type=Set, Type=General01, Type=CrescendoLabel...),
// extracted from the C++ sources by `bourdon-scene builtins`.
type Builtins struct {
	Buttons map[string]struct {
		Label     string `json:"label"`
		IsPiston  bool   `json:"isPiston"`
		IsEngaged bool   `json:"isEngaged"`
	} `json:"buttons"`
	Labels     map[string]string `json:"labels"`
	Enclosures map[string]struct {
		Name  string `json:"name"`
		Value int    `json:"value"`
	} `json:"enclosures"`
}

//go:embed go-builtins.json
var builtinsJSON []byte

func LoadBuiltins() *Builtins {
	var b Builtins
	if err := json.Unmarshal(builtinsJSON, &b); err != nil {
		panic(err)
	}
	return &b
}

// Button is GOButtonControl: what a button element shows.
type Button struct {
	Type, Group, Name string
	IsPiston          bool
	IsDisplayed       bool
	IsInverted        bool
	IsReadOnly        bool
	engaged           bool
	engagedFunc       func() bool
}

func (b *Button) load(r *Reader) {
	b.Name = r.StringNotEmpty(b.Group, "Name", true)
	b.IsDisplayed = r.Bool(b.Group, "Displayed", false, false)
	b.IsInverted = r.Bool(b.Group, "DisplayInInvertedState", false, false)
}

func (b *Button) IsEngaged() bool {
	if b.engagedFunc != nil {
		return b.engagedFunc()
	}
	return b.engaged
}

func (b *Button) Control() *scene.Control {
	return &scene.Control{Type: b.Type, Group: b.Group, Name: b.Name}
}

var functions = []string{"Input", "And", "Or", "Not", "Nand", "Nor", "Xor"}

// loadDrawstop is GODrawstop::Load: an input with a default state, or a
// read-only function of switches (GODrawstop::Update).
func (o *Organ) loadDrawstop(typ, group string) *Button {
	r := o.r
	b := &Button{Type: typ, Group: group}
	function := r.Enum(group, "Function", functions, "Input")
	if function == "Input" {
		b.engaged = r.Bool(group, "DefaultToEngaged", false, false)
	} else {
		b.IsReadOnly = true
		count := 1
		if function != "Not" {
			count = r.Int(group, "SwitchCount", 1, o.nSwitches, true, 1)
		}
		inputs := make([]int, count)
		for i := range inputs {
			inputs[i] = r.Int(group, fmt.Sprintf("Switch%03d", i+1), 1, o.nSwitches, true, 1)
		}
		depth := 0
		b.engagedFunc = func() bool {
			depth++
			defer func() { depth-- }()
			if depth > 100 {
				fail("switch function loop at %s", group)
			}
			n, on := 0, 0
			for _, in := range inputs {
				n++
				if o.Switches[in-1].IsEngaged() {
					on++
				}
			}
			switch function {
			case "And":
				return on == n
			case "Nand":
				return on != n
			case "Or":
				return on > 0
			case "Nor":
				return on == 0
			case "Xor":
				return on%2 == 1
			}
			return on == 0 // Not
		}
	}
	b.load(r)
	return b
}

// Enclosure is GOEnclosure.
type Enclosure struct {
	Group, Name string
	Value       int
	displayed   [2]bool
}

func (e *Enclosure) IsDisplayed(isNewFormat bool) bool {
	if isNewFormat {
		return e.displayed[1]
	}
	return e.displayed[0]
}

func (e *Enclosure) Control() *scene.Control {
	return &scene.Control{Type: "Enclosure", Group: e.Group, Name: e.Name}
}

// Manual is GOManual.
type Manual struct {
	Number                int
	Group, Name           string
	FirstMidi, NKeys      int
	IsDisplayed           bool
	Stops, Couplers, Divs []*Button
}

func (m *Manual) Control() *scene.Control {
	return &scene.Control{Type: "Manual", Group: m.Group, Name: m.Name}
}

// Organ is the part of GOOrganModel that panels show.
type Organ struct {
	r                  *Reader
	builtins           *Builtins
	Name               string
	FirstManual        int
	Manuals            []*Manual // indexed by ODF manual number
	Switches           []*Button
	nSwitches          int
	Enclosures         []*Enclosure
	Tremulants         []*Button
	DivisionalCouplers []*Button
	Generals           []*Button
	Pistons            []*Button
	NPanels            int
}

func LoadOrgan(r *Reader, builtins *Builtins) *Organ {
	const g = "Organ"
	o := &Organ{r: r, builtins: builtins}
	o.Name = r.StringNotEmpty(g, "ChurchName", true)
	if !r.Bool(g, "HasPedals", true, false) {
		o.FirstManual = 1
	}
	nManuals := r.IntReq(g, "NumberOfManuals", 1, 999)
	o.nSwitches = r.Int(g, "NumberOfSwitches", 0, 999, false, 0)
	for i := 0; i < o.nSwitches; i++ {
		o.Switches = append(o.Switches, o.loadDrawstop("Switch", fmt.Sprintf("Switch%03d", i+1)))
	}
	for i := 0; i < r.IntReq(g, "NumberOfEnclosures", 0, 999); i++ {
		e := &Enclosure{Group: fmt.Sprintf("Enclosure%03d", i+1), Value: 127}
		e.Name = r.StringNotEmpty(e.Group, "Name", true)
		// GOEnclosure::Load: shown by default in old-format panels only
		e.displayed = [2]bool{r.Bool(e.Group, "Displayed", false, true),
			r.Bool(e.Group, "Displayed", false, false)}
		o.Enclosures = append(o.Enclosures, e)
	}
	for i := 0; i < r.IntReq(g, "NumberOfTremulants", 0, 999); i++ {
		o.Tremulants = append(o.Tremulants, o.loadDrawstop("Tremulant", fmt.Sprintf("Tremulant%03d", i+1)))
	}
	o.Manuals = make([]*Manual, o.FirstManual, nManuals+1)
	for n := o.FirstManual; n <= nManuals; n++ {
		o.Manuals = append(o.Manuals, o.loadManual(n))
	}
	for i := 0; i < r.Int(g, "NumberOfDivisionalCouplers", 0, 999, false, 0); i++ {
		o.DivisionalCouplers = append(o.DivisionalCouplers,
			o.loadDrawstop("DivisionalCoupler", fmt.Sprintf("DivisionalCoupler%03d", i+1)))
	}
	for i := 0; i < r.IntReq(g, "NumberOfGenerals", 0, 999); i++ {
		b := &Button{Type: "General", Group: fmt.Sprintf("General%03d", i+1), IsPiston: true}
		b.load(r)
		o.Generals = append(o.Generals, b)
	}
	for i := 0; i < r.IntReq(g, "NumberOfReversiblePistons", 0, 999); i++ {
		o.Pistons = append(o.Pistons, o.loadPiston(fmt.Sprintf("ReversiblePiston%03d", i+1)))
	}
	o.NPanels = r.Int(g, "NumberOfPanels", 0, 100, false, 0)
	return o
}

func (o *Organ) loadManual(n int) *Manual {
	r := o.r
	m := &Manual{Number: n, Group: fmt.Sprintf("Manual%03d", n)}
	g := m.Group
	m.Name = r.StringNotEmpty(g, "Name", true)
	logical := r.IntReq(g, "NumberOfLogicalKeys", 1, 192)
	r.IntReq(g, "FirstAccessibleKeyLogicalKeyNumber", 1, logical)
	m.FirstMidi = r.IntReq(g, "FirstAccessibleKeyMIDINoteNumber", 0, 127)
	m.NKeys = r.IntReq(g, "NumberOfAccessibleKeys", 0, 85)
	m.IsDisplayed = r.Bool(g, "Displayed", false, false)
	nStops := r.IntReq(g, "NumberOfStops", 0, 999)
	nCouplers := r.Int(g, "NumberOfCouplers", 0, 999, false, 0)
	nDivs := r.Int(g, "NumberOfDivisionals", 0, 999, false, 0)
	for i := 0; i < nStops; i++ {
		ref := fmt.Sprintf("Stop%03d", r.IntReq(g, fmt.Sprintf("Stop%03d", i+1), 1, 999))
		m.Stops = append(m.Stops, o.loadDrawstop("Stop", ref))
	}
	for i := 0; i < nCouplers; i++ {
		ref := fmt.Sprintf("Coupler%03d", r.IntReq(g, fmt.Sprintf("Coupler%03d", i+1), 1, 999))
		m.Couplers = append(m.Couplers, o.loadDrawstop("Coupler", ref))
	}
	for i := 0; i < nDivs; i++ {
		ref := fmt.Sprintf("Divisional%03d", r.IntReq(g, fmt.Sprintf("Divisional%03d", i+1), 1, 999))
		b := &Button{Type: "Divisional", Group: ref, IsPiston: true}
		b.load(r)
		m.Divs = append(m.Divs, b)
	}
	return m
}

// loadPiston is GOPistonControl::Load: it shows the state of the drawstop
// it reverses.
func (o *Organ) loadPiston(group string) *Button {
	r := o.r
	var target *Button
	pick := func(items []*Button) *Button {
		return items[r.IntReq(group, "ObjectNumber", 1, len(items))-1]
	}
	switch kind := r.StringTrim(group, "ObjectType", true, ""); upper(kind) {
	case "STOP":
		target = pick(o.Manuals[r.IntReq(group, "ManualNumber", o.FirstManual, len(o.Manuals)-1)].Stops)
	case "COUPLER":
		target = pick(o.Manuals[r.IntReq(group, "ManualNumber", o.FirstManual, len(o.Manuals)-1)].Couplers)
	case "TREMULANT":
		target = pick(o.Tremulants)
	case "SWITCH":
		target = pick(o.Switches)
	default:
		fail("Invalid object type for reversible piston")
	}
	b := &Button{Type: "ReversiblePiston", Group: group, IsPiston: true, engagedFunc: target.IsEngaged}
	b.load(r)
	return b
}

var (
	divisionalRE     = regexp.MustCompile(`^Setter(\d{3})Divisional(\d{3})$`)
	divisionalBankRE = regexp.MustCompile(`^Setter(\d{3})Divisional(Prev|Next)Bank$`)
	divisionalLblRE  = regexp.MustCompile(`^Setter(\d{3})DivisionalBank$`)
)

func (o *Organ) isManual(s string) bool {
	n, _ := strconv.Atoi(s)
	return n >= o.FirstManual && n < len(o.Manuals)
}

// BuiltinButton is GOOrganController::GetButtonControl(name, is_panel).
func (o *Organ) BuiltinButton(name string) *Button {
	if e, ok := o.builtins.Buttons[name]; ok {
		return &Button{Type: "Button", Group: name, Name: e.Label, IsPiston: e.IsPiston, engaged: e.IsEngaged}
	}
	// GODivisionalSetter
	if m := divisionalRE.FindStringSubmatch(name); m != nil && o.isManual(m[1]) {
		if n, _ := strconv.Atoi(m[2]); n < 32 {
			return &Button{Type: "Button", Group: name, Name: strconv.Itoa(n + 1), IsPiston: true}
		}
	}
	if m := divisionalBankRE.FindStringSubmatch(name); m != nil && o.isManual(m[1]) {
		label := "+"
		if m[2] == "Prev" {
			label = "-"
		}
		return &Button{Type: "Button", Group: name, Name: label, IsPiston: true}
	}
	return nil
}

// BuiltinLabel is GOOrganController::GetLabel(name, is_panel).
func (o *Organ) BuiltinLabel(name string) *scene.Control {
	_, ok := o.builtins.Labels[name]
	if m := divisionalLblRE.FindStringSubmatch(name); m != nil && o.isManual(m[1]) {
		ok = true
	}
	if !ok {
		return nil
	}
	return &scene.Control{Type: "Label", Group: name, Name: name}
}

// BuiltinEnclosure is GOOrganController::GetEnclosure(name, is_panel).
func (o *Organ) BuiltinEnclosure(name string) *Enclosure {
	if e, ok := o.builtins.Enclosures[name]; ok {
		return &Enclosure{Group: name, Name: e.Name, Value: e.Value}
	}
	return nil
}

func upper(s string) string {
	out := []byte(s)
	for i, c := range out {
		if c >= 'a' && c <= 'z' {
			out[i] = c - 32
		}
	}
	return string(out)
}
