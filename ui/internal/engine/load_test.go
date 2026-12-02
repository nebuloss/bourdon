package engine

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestLoadProgress loads the demo with its samples, watches the progress
// and cancels the load half way.
func TestLoadProgress(t *testing.T) {
	organ := demoOrgan(t)
	e, err := New("organ-test-progress", "")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	done := make(chan error, 1)
	go func() { done <- e.Load(organ, true) }()
	deadline := time.After(20 * time.Second)
	for {
		text, value, max, isLoading := e.LoadProgress()
		if isLoading && max > 0 && value > 0 {
			t.Logf("loading %q: %d of %d", text, value, max)
			e.CancelLoad()
			break
		}
		select {
		case err := <-done:
			t.Fatalf("loaded before any progress showed: %v", err)
		case <-deadline:
			t.Fatal("no progress")
		case <-time.After(5 * time.Millisecond):
		}
	}
	err = <-done
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("after cancelling: %v", err)
	}
	if _, _, _, isLoading := e.LoadProgress(); isLoading {
		t.Error("still loading")
	}
	// the engine works on: the organ loads again
	if err := e.Load(organ, false); err != nil {
		t.Fatal(err)
	}
}

// TestOutOfMemory loads the demo with its samples under a memory limit far
// too small: the load fails with a message, no organ is left half loaded,
// and the engine loads it again once it fits.
func TestOutOfMemory(t *testing.T) {
	organ := demoOrgan(t)
	t.Setenv("GO_ENGINE_MEMORY_MB", "8")
	e, err := New("organ-test-oom", "")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	err = e.Load(organ, true)
	if err == nil || !strings.Contains(err.Error(), "Not enough memory") {
		t.Fatalf("under 8 MB: %v", err)
	}
	t.Log(err)
	if sc, _ := e.Scene(); sc != nil {
		t.Error("an organ is left loaded")
	}
	os.Unsetenv("GO_ENGINE_MEMORY_MB")
	if err := e.Load(organ, false); err != nil {
		t.Fatal(err)
	}
}
