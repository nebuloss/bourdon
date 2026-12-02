package shell

import (
	"fmt"
	"image"
	"strconv"
)

// The pages of the settings sections that are about the organ's sound.

func (s *Shell) drawSound(p *page) {
	st := s.settings
	u := s.unit()
	p.title("Sound", "How loud, and through what")
	var rows []row
	if st.IsLoaded {
		rows = append(rows, row{label: "Volume", help: "Loudness of the whole organ",
			control: func(r image.Rectangle) {
				s.slider(r, "volume", st.Volume, -40, 10, 1,
					func(v int) string { return fmt.Sprintf("%d dB", v) },
					func(v int) { s.setInt("volume", v) })
			}})
	}
	rows = append(rows, row{label: "Level", help: "Pipes sounding, then each output",
		control: func(r image.Rectangle) {
			s.sv.meter = image.Rect(r.Max.X-u*7, r.Min.Y+u/3, r.Max.X, r.Max.Y-u/3)
			s.drawMeters(s.sv.meter)
		}})
	p.card(rows)

	p.heading("Output")
	state, stateColour := s.audioState()
	p.card([]row{
		{label: "Device", help: "Where the sound goes: the dock, headphones, an interface",
			value: s.audioDeviceName(), name: "audioDevice", tap: s.openAudioDevices},
		{label: "State", help: "What the audio is doing now", value: state, valueColour: stateColour},
	})

	p.heading("Quality and delay")
	rates, current := choice(sampleRates, st.SampleRate)
	labels := make([]string, len(rates))
	for i, v := range rates {
		labels[i] = rateText(v)
	}
	buffers, currentBuffer := choice(samplesPerBuffers, st.SamplesPerBuffer)
	bufferLabels := make([]string, len(buffers))
	for i, v := range buffers {
		bufferLabels[i] = strconv.Itoa(v)
	}
	delay := ""
	if st.SampleRate > 0 {
		delay = fmt.Sprintf(" (now %.1f ms)", float64(st.SamplesPerBuffer)*1000/float64(st.SampleRate))
	}
	p.card([]row{
		{label: "Sample rate", help: "Higher is finer and needs more processor",
			control: func(r image.Rectangle) {
				s.segments(r, "sampleRate", labels, current, func(i int) { s.setInt("sampleRate", rates[i]) })
			}},
		{label: "Buffer", help: "Smaller answers faster, larger avoids crackles" + delay,
			control: func(r image.Rectangle) {
				s.segments(r, "samplesPerBuffer", bufferLabels, currentBuffer,
					func(i int) { s.setInt("samplesPerBuffer", buffers[i]) })
			}},
	})

	p.heading("If the sound goes wrong")
	p.card([]row{{label: "Restart the audio", help: "Silences every pipe and opens the device again",
		control: func(r image.Rectangle) {
			s.button(r, "audioPanic", "Restart", false, func() { s.set("audioPanic", "1") })
		}}})
}

func (s *Shell) drawTuning(p *page) {
	st := s.settings
	p.title("Tuning", "The pitch and the temperament")
	var rows []row
	if st.IsLoaded {
		rows = append(rows, row{label: "Temperament", help: "How the pipes are tuned to each other",
			value: s.temperamentTitle(), name: "temperament", tap: s.openTemperaments})
	}
	minus, plus := s.stepperFuncs("transpose", st.Transpose, 1, -11, 11)
	rows = append(rows, row{label: "Transpose", help: "Shifts every key, in semitones",
		control: func(r image.Rectangle) {
			s.stepper(r, "transpose", transposeText(st.Transpose), minus, plus)
		}})
	p.card(rows)
	if !st.IsLoaded {
		p.note("Load an organ to choose its temperament.", subTextColour)
	}
}

func (s *Shell) drawOrgan(p *page) {
	st := s.settings
	name := "No organ loaded"
	if st.IsLoaded && s.sc != nil {
		name = s.sc.Organ
	}
	p.title("Organ", name)
	if st.IsLoaded {
		p.card([]row{{label: "Saving", help: "Stops, combinations, keyboards and settings are kept automatically",
			value: s.savedText(), valueColour: subTextColour}})
		startWith := 0
		if s.prefs.StartWith == "last" {
			startWith = 1
		}
		p.card([]row{{label: "When an organ starts", help: "Its stops all off, as after General Cancel, or as you left them",
			control: func(r image.Rectangle) {
				s.segments(r, "startWith", []string{"All stops off", "As left"}, startWith, func(i int) {
					s.prefs.StartWith = []string{"cleared", "last"}[i]
					s.savePrefs()
				})
			}}})
		minus, plus := s.stepperFuncs("setterPosition", st.SetterPosition, 1, 0, 999)
		p.card([]row{{label: "Combination memory", help: "The memory the combination buttons use",
			control: func(r image.Rectangle) {
				s.stepper(r, "setterPosition", strconv.Itoa(st.SetterPosition), minus, plus)
			}}})
	}
	p.heading("Pipes")
	var rows []row
	if st.IsLoaded {
		minus, plus := s.stepperFuncs("releaseLength", st.ReleaseLength, 50, 0, 3000)
		rows = append(rows, row{label: "Release", help: "How long pipes sound after a key is let go",
			control: func(r image.Rectangle) {
				s.stepper(r, "releaseLength", releaseText(st.ReleaseLength), minus, plus)
			}})
	}
	minus, plus := s.stepperFuncs("polyphony", st.Polyphony, 256, 256, 100000)
	rows = append(rows, row{label: "Polyphony", help: "The most pipes sounding at once",
		control: func(r image.Rectangle) {
			s.stepper(r, "polyphony", strconv.Itoa(st.Polyphony), minus, plus)
		}})
	p.card(rows)
	s.drawMemory(p)
}

// drawMemory is how the samples are kept in memory: depth and compression,
// for the next load, with a way to reload now.
func (s *Shell) drawMemory(p *page) {
	st := s.settings
	depths, current := choice([]int{16, 20, 24}, st.BitsPerSample)
	labels := make([]string, len(depths))
	for i, d := range depths {
		labels[i] = strconv.Itoa(d) + "-bit"
	}
	compression := 1
	if st.LosslessCompression {
		compression = 0
	}
	rows := []row{
		{label: "Sample quality", help: "24-bit is the finest; 16-bit needs a third less memory",
			control: func(r image.Rectangle) {
				s.segments(r, "bitsPerSample", labels, current, func(i int) { s.setInt("bitsPerSample", depths[i]) })
			}},
		{label: "Compress in memory", help: "Lossless: about half the memory, a little more processor",
			control: func(r image.Rectangle) {
				s.segments(r, "losslessCompression", []string{"On", "Off"}, compression, func(i int) {
					s.setInt("losslessCompression", 1-i)
				})
			}},
	}
	if st.IsLoaded {
		rows = append(rows, row{label: "Apply now", help: "These take effect when the organ loads again",
			control: func(r image.Rectangle) {
				s.button(r, "reload", "Reload the organ", false, s.reloadOrgan)
			}})
	}
	p.heading("Memory")
	p.card(rows)
}

// reloadOrgan loads the organ shown again (its settings are saved first).
func (s *Shell) reloadOrgan() {
	organs, err := s.eng.Organs()
	if err != nil {
		s.setMessage(err.Error(), true)
		return
	}
	for _, o := range organs {
		if o.IsLoaded {
			s.LoadOrgan(o.Index)
			return
		}
	}
	s.setMessage("The organ shown is not in the organ list", true)
}
