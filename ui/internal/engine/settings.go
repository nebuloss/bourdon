package engine

/*
#include <stdlib.h>
#include "goengine.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"unsafe"
)

// Temperament is one of GrandOrgue's temperaments.
type Temperament struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Group string `json:"group"`
}

// AudioDevice is an audio output the engine can open.
type AudioDevice struct {
	Index     int    `json:"index"`
	Name      string `json:"name"`
	FullName  string `json:"fullName"`
	Port      string `json:"port"`
	API       string `json:"api"`
	Channels  int    `json:"channels"`
	IsDefault bool   `json:"isDefault"`
}

// MidiInput is a MIDI input port; Name is what the organ settings refer to
// (with " usb-<port path>" for USB devices, so identical keyboards differ).
type MidiInput struct {
	Name         string `json:"name"`
	PhysicalName string `json:"physicalName"`
	IsEnabled    bool   `json:"isEnabled"`
	IsActive     bool   `json:"isActive"`
}

// Keyboard is a MIDI device and channel (1 to 16, -1: any) that plays a
// manual.
type Keyboard struct {
	Device  string `json:"device"`
	Channel int    `json:"channel"`
}

// Manual is a manual (or the pedal) of the loaded organ.
type Manual struct {
	Index     int        `json:"index"`
	Name      string     `json:"name"`
	FirstKey  int        `json:"firstKey"`
	Keys      int        `json:"keys"`
	Keyboards []Keyboard `json:"keyboards"`
}

// Settings are the console settings (go_engine_settings).
type Settings struct {
	IsLoaded bool `json:"isLoaded"`
	// of the loaded organ
	Volume         int    `json:"volume"`        // dB
	ReleaseLength  int    `json:"releaseLength"` // ms, 0: as recorded
	Temperament    string `json:"temperament"`
	SetterPosition int    `json:"setterPosition"`
	IsModified     bool   `json:"isModified"`

	Transpose int `json:"transpose"`
	Polyphony int `json:"polyphony"`
	// how samples are kept in memory, from the next load
	BitsPerSample       int           `json:"bitsPerSample"`
	LosslessCompression bool          `json:"losslessCompression"`
	Temperaments        []Temperament `json:"temperaments"`

	WithSound        bool          `json:"withSound"`
	IsAudioOpen      bool          `json:"isAudioOpen"`
	IsPlaying        bool          `json:"isPlaying"`
	AudioError       string        `json:"audioError"`
	SampleRate       int           `json:"sampleRate"`
	SamplesPerBuffer int           `json:"samplesPerBuffer"`
	AudioDevice      int           `json:"audioDevice"` // -1: the default
	AudioDevices     []AudioDevice `json:"audioDevices"`

	MidiInputs     []MidiInput `json:"midiInputs"`
	Manuals        []Manual    `json:"manuals"`
	LearningManual int         `json:"learningManual"` // -1: none
}

// Settings returns the console settings; refreshDevices probes the audio
// devices again.
func (e *Engine) Settings(refreshDevices bool) (*Settings, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e == nil {
		return nil, errClosed
	}
	refresh := C.int(0)
	if refreshDevices {
		refresh = 1
	}
	cSettings := C.go_engine_settings(e.e, refresh)
	if cSettings == nil {
		return nil, errors.New("engine: out of memory")
	}
	defer C.go_engine_free(unsafe.Pointer(cSettings))
	var s Settings
	if err := json.Unmarshal([]byte(C.GoString(cSettings)), &s); err != nil {
		return nil, fmt.Errorf("engine settings: %w", err)
	}
	return &s, nil
}

// Set changes a setting (see go_engine_set for the names).
func (e *Engine) Set(name, value string) error {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.e == nil {
		return errClosed
	}
	cName, cValue := C.CString(name), C.CString(value)
	defer C.free(unsafe.Pointer(cName))
	defer C.free(unsafe.Pointer(cValue))
	var cErr *C.char
	if C.go_engine_set(e.e, cName, cValue, &cErr) == 0 {
		return fmt.Errorf("engine: %w", takeError(cErr))
	}
	return nil
}

// SetInt changes a numeric setting.
func (e *Engine) SetInt(name string, value int) error {
	return e.Set(name, strconv.Itoa(value))
}
