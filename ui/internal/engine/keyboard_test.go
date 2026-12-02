package engine

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// virmidi is the first ALSA raw MIDI device of snd-virmidi ("hw:N,0"), or
// empty. Load it with sudo modprobe snd-virmidi.
func virmidi(t *testing.T) string {
	out, err := exec.Command("amidi", "-l").Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && strings.Contains(line, "Virtual Raw MIDI") {
			return f[1]
		}
	}
	return ""
}

// TestAssignKeyboard asks the engine to assign a keyboard to the first
// manual, plays a key on a virtual MIDI device and checks the manual got
// it and that the next key plays it.
func TestAssignKeyboard(t *testing.T) {
	organ := demoOrgan(t)
	port := virmidi(t)
	if port == "" {
		t.Skip("no snd-virmidi device (sudo modprobe snd-virmidi)")
	}
	e, err := New("organ-test-keyboard", "")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Load(organ, false); err != nil {
		t.Fatal(err)
	}
	s, err := e.Settings(false)
	if err != nil {
		t.Fatal(err)
	}
	var input string
	for _, in := range s.MidiInputs {
		if strings.Contains(in.PhysicalName, "Virtual Raw MIDI") && in.IsActive {
			input = in.Name
		}
	}
	if input == "" {
		t.Fatalf("the virtual MIDI port is not an active input: %+v", s.MidiInputs)
	}
	if len(s.Manuals) == 0 {
		t.Fatal("no manuals")
	}
	manual := s.Manuals[len(s.Manuals)-1]
	assigned := make(chan Event, 4)
	keys := make(chan bool, 64)
	go e.Watch(func(events []Event, err error) bool {
		for _, ev := range events {
			switch {
			case ev.Type == "keyboardAssigned":
				assigned <- ev
			case ev.Type == "element" && ev.Element.Kind == "manual":
				for _, k := range ev.Element.Keys {
					if k.IsDown {
						keys <- true
					}
				}
			}
		}
		return err == nil
	})
	if err := e.SetInt("learnKeyboard", manual.Index); err != nil {
		t.Fatal(err)
	}
	send := func(hex string) {
		if out, err := exec.Command("amidi", "-p", port, "-S", hex).CombinedOutput(); err != nil {
			t.Fatalf("amidi: %v %s", err, out)
		}
	}
	note := manual.FirstKey + 12
	on := func() string { return "92 " + hexByte(note) + " 40" }
	off := func() string { return "92 " + hexByte(note) + " 00" }
	send(on())
	send(off())
	select {
	case ev := <-assigned:
		if ev.Manual != manual.Index || ev.Device != input || ev.Channel != 3 {
			t.Errorf("assigned %+v, want manual %d, %s, channel 3", ev, manual.Index, input)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no keyboardAssigned event")
	}
	s, _ = e.Settings(false)
	if s.LearningManual != -1 {
		t.Errorf("still learning manual %d", s.LearningManual)
	}
	for _, m := range s.Manuals {
		if m.Index == manual.Index && (len(m.Keyboards) != 1 || m.Keyboards[0].Device != input) {
			t.Errorf("manual %d keyboards %+v", m.Index, m.Keyboards)
		}
	}
	// the manual is shown on a panel: a key played on the keyboard shows
	send(on())
	select {
	case <-keys:
	case <-time.After(5 * time.Second):
		t.Error("a key played on the assigned keyboard did not show on the manual")
	}
	send(off())
	if err := e.SetInt("clearKeyboards", manual.Index); err != nil {
		t.Error(err)
	}
}

func hexByte(v int) string {
	const digits = "0123456789ABCDEF"
	return string([]byte{digits[v>>4&15], digits[v&15]})
}
