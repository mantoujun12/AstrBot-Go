// Package windowstate persists and validates launcher window geometry.
package windowstate

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/fsops"
	"github.com/mantoujun12/AstrBot-Go/internal/launcher/paths"
)

const stateFileName = ".window-state.json"

// State is the persisted geometry and display state of one window.
type State struct {
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	X          int  `json:"x"`
	Y          int  `json:"y"`
	Maximized  bool `json:"maximized"`
	Fullscreen bool `json:"fullscreen"`
}

// Constraints describes the fallback and minimum sizes used when validating a
// persisted state.
type Constraints struct {
	MinWidth      int
	MinHeight     int
	DefaultWidth  int
	DefaultHeight int
}

// Bounds is a screen rectangle in the same coordinate space as State.
type Bounds struct {
	X      int
	Y      int
	Width  int
	Height int
}

// Store reads and atomically updates the per-window state file.
type Store struct {
	pathFn func() (string, error)
	mu     sync.Mutex
}

var defaultStatePath = func() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve config directory: %w", err)
	}
	return filepath.Join(dir, paths.LauncherConfigSubdir, stateFileName), nil
}

// NewStore creates a store backed by the launcher config directory.
func NewStore() *Store {
	return &Store{pathFn: defaultStatePath}
}

// NewStoreAt creates a store backed by an explicit file path.
func NewStoreAt(path string) *Store {
	return &Store{pathFn: func() (string, error) { return path, nil }}
}

// Validate clamps the stored size to the window constraints and reports
// whether the saved position still intersects one of the available screens.
func Validate(state State, constraints Constraints, screens []Bounds) (State, bool) {
	hadSize := state.Width > 0 && state.Height > 0
	if constraints.DefaultWidth > 0 && state.Width <= 0 {
		state.Width = constraints.DefaultWidth
	}
	if constraints.DefaultHeight > 0 && state.Height <= 0 {
		state.Height = constraints.DefaultHeight
	}
	if constraints.MinWidth > 0 && state.Width < constraints.MinWidth {
		state.Width = constraints.MinWidth
	}
	if constraints.MinHeight > 0 && state.Height < constraints.MinHeight {
		state.Height = constraints.MinHeight
	}
	if state.Width <= 0 {
		state.Width = 1
	}
	if state.Height <= 0 {
		state.Height = 1
	}

	rect := Bounds{X: state.X, Y: state.Y, Width: state.Width, Height: state.Height}
	return state, hadSize && intersectsAny(rect, screens)
}

func intersectsAny(rect Bounds, screens []Bounds) bool {
	if rect.Width <= 0 || rect.Height <= 0 {
		return false
	}
	for _, screen := range screens {
		if screen.Width <= 0 || screen.Height <= 0 {
			continue
		}
		if rect.X < screen.X+screen.Width &&
			screen.X < rect.X+rect.Width &&
			rect.Y < screen.Y+screen.Height &&
			screen.Y < rect.Y+rect.Height {
			return true
		}
	}
	return false
}

// Load returns all saved window states. A missing file yields an empty map;
// a corrupted file is reported and treated as empty.
func (s *Store) Load() (map[string]State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func (s *Store) loadLocked() (map[string]State, error) {
	path, err := s.pathFn()
	if err != nil {
		return map[string]State{}, err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]State{}, nil
		}
		return map[string]State{}, fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	states := map[string]State{}
	if err := json.Unmarshal(content, &states); err != nil {
		return map[string]State{}, fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	if states == nil {
		return map[string]State{}, nil
	}
	return states, nil
}

// Save merges one window state into the state file and publishes the record
// atomically. Repeated saves update only the requested window.
func (s *Store) Save(label string, state State) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	states, err := s.loadLocked()
	if err != nil {
		slog.Warn("Resetting invalid window state: " + err.Error())
		states = map[string]State{}
	}
	states[label] = state
	return s.writeLocked(states)
}

func (s *Store) writeLocked(states map[string]State) error {
	path, err := s.pathFn()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create window state directory: %w", err)
	}
	payload, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		return fmt.Errorf("serialize window state: %w", err)
	}
	temp, file, err := fsops.CreatePrivateSiblingFile(path, "tmp")
	if err != nil {
		return fmt.Errorf("create temporary window state: %w", err)
	}
	published := false
	defer func() {
		_ = file.Close()
		if !published {
			_ = os.Remove(temp)
		}
	}()
	if _, err := file.Write(payload); err != nil {
		return fmt.Errorf("write window state: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close window state: %w", err)
	}
	if err := os.Rename(temp, path); err != nil {
		return fmt.Errorf("replace window state: %w", err)
	}
	published = true
	return nil
}
