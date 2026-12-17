package windowstate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateClampsSizeAndChecksScreens(t *testing.T) {
	constraints := Constraints{MinWidth: 640, MinHeight: 480, DefaultWidth: 1280, DefaultHeight: 720}
	screens := []Bounds{{X: 0, Y: 0, Width: 1920, Height: 1080}, {X: 1920, Y: 0, Width: 1280, Height: 800}}

	state, valid := Validate(State{Width: 100, Height: 50, X: -1000, Y: -1000}, constraints, screens)
	if valid {
		t.Fatal("off-screen position reported valid")
	}
	if state.Width != 640 || state.Height != 480 {
		t.Fatalf("clamped size = %dx%d, want 640x480", state.Width, state.Height)
	}

	state, valid = Validate(State{Width: 1000, Height: 700, X: 2500, Y: 100, Maximized: true}, constraints, screens)
	if !valid {
		t.Fatal("position on secondary screen reported invalid")
	}
	if state.Width != 1000 || state.Height != 700 || !state.Maximized {
		t.Fatalf("valid state was changed: %+v", state)
	}

	_, valid = Validate(State{Width: 1000, Height: 700, X: 2000, Y: 100}, constraints, screens)
	if !valid {
		t.Fatal("partially intersecting position reported invalid")
	}

	_, valid = Validate(State{Width: 1000, Height: 700, X: 3300, Y: 100}, constraints, screens)
	if valid {
		t.Fatal("fully off-screen position reported valid")
	}

	empty, valid := Validate(State{}, constraints, screens)
	if valid {
		t.Fatal("zero-sized default state reported a valid position")
	}
	if empty.Width != 1280 || empty.Height != 720 {
		t.Fatalf("default size = %dx%d, want 1280x720", empty.Width, empty.Height)
	}
}

func TestStoreMergesLabelsAndReplacesAtomically(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", ".window-state.json")
	store := NewStoreAt(path)

	first := State{Width: 1280, Height: 720, X: 10, Y: 20}
	if err := store.Save("main", first); err != nil {
		t.Fatal(err)
	}
	second := State{Width: 900, Height: 600, X: 50, Y: 60, Fullscreen: true}
	if err := store.Save("chat", second); err != nil {
		t.Fatal(err)
	}
	if err := store.Save("main", first); err != nil {
		t.Fatal(err)
	}

	states, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 2 {
		t.Fatalf("saved labels = %d, want 2", len(states))
	}
	if states["main"] != first {
		t.Errorf("main state = %+v, want %+v", states["main"], first)
	}
	if states["chat"] != second {
		t.Errorf("chat state = %+v, want %+v", states["chat"], second)
	}

	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != ".window-state.json" {
		t.Fatalf("window state directory has leftover files: %v", entries)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]State
	if err := json.Unmarshal(content, &decoded); err != nil {
		t.Fatalf("written record is not valid JSON: %v", err)
	}
}

func TestStoreCorruptRecordIsResetOnSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".window-state.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := NewStoreAt(path)
	if _, err := store.Load(); err == nil {
		t.Fatal("corrupted record did not report an error")
	}

	want := State{Width: 800, Height: 600}
	if err := store.Save("main", want); err != nil {
		t.Fatal(err)
	}
	states, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if states["main"] != want {
		t.Fatalf("main state after reset = %+v, want %+v", states["main"], want)
	}
}
