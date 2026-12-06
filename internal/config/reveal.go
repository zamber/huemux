package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// RevealSettings configures the positional "lights up" walk that runs when a
// room/group is toggled from the Lights tab: instead of every light in the
// room switching at once, they follow the room's on/off setting one step at a
// time, in positional order (big→small lamps by default, or any room axis),
// with a stagger between steps. Brightness and Color are what a light gets
// when the walk turns it ON — the walk never reuses the light's previous
// state.
type RevealSettings struct {
	Enabled    bool    `json:"enabled"`
	Axis       string  `json:"axis"`       // size | x | y | z | index | radial
	Direction  string  `json:"direction"`  // forward | reverse
	StaggerMS  int     `json:"stagger_ms"` // delay between steps, 0..5000
	Step       int     `json:"step"`       // lights per step, 1..32
	Brightness float64 `json:"brightness"` // 0-100, applied to each light when walking ON
	Color      string  `json:"color"`      // hex color applied when walking ON; "" keeps the light's color
}

// DefaultRevealSettings is the factory preset: off by default, big→small order.
func DefaultRevealSettings() RevealSettings {
	return RevealSettings{
		Enabled:    false,
		Axis:       "size",
		Direction:  "forward",
		StaggerMS:  250,
		Step:       1,
		Brightness: 100,
		Color:      "#FFB35C",
	}
}

var revealAxes = map[string]bool{"size": true, "x": true, "y": true, "z": true, "index": true, "radial": true}

// Validate clamps every field to a safe range and fills defaults for empty
// strings, so a hand-edited or partial reveal.json cannot wedge the walk.
func (s RevealSettings) Validate() RevealSettings {
	d := DefaultRevealSettings()
	if !revealAxes[s.Axis] {
		s.Axis = d.Axis
	}
	if s.Direction != "reverse" {
		s.Direction = d.Direction
	}
	if s.StaggerMS < 0 || s.StaggerMS > 5000 {
		s.StaggerMS = d.StaggerMS
	}
	if s.Step < 1 || s.Step > 32 {
		s.Step = d.Step
	}
	if s.Brightness < 0 || s.Brightness > 100 {
		s.Brightness = d.Brightness
	}
	if s.Color != "" {
		if len(s.Color) != 4 && len(s.Color) != 7 && len(s.Color) != 9 || s.Color[0] != '#' {
			s.Color = d.Color
		}
	}
	return s
}

// RevealStore persists reveal.json next to the bridge config, debounced like
// the favorites store so a slider being dragged is not a write per frame.
type RevealStore struct {
	path string

	mu       sync.Mutex
	settings RevealSettings
	timer    *time.Timer
	debounce time.Duration
}

// NewRevealStore loads (or initializes) reveal.json.
func NewRevealStore() (*RevealStore, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	s := &RevealStore{
		path:     filepath.Join(dir, "reveal.json"),
		settings: DefaultRevealSettings(),
		debounce: 300 * time.Millisecond,
	}
	if raw, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(raw, &s.settings) // corrupt file: start fresh rather than fail to start
	}
	s.settings = s.settings.Validate()
	return s, nil
}

// Get returns the current settings (validated).
func (s *RevealStore) Get() RevealSettings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings.Validate()
}

// Set validates, stores in memory, and schedules a debounced write.
func (s *RevealStore) Set(v RevealSettings) {
	v = v.Validate()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = v
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(s.debounce, s.flush)
}

// Flush forces an immediate write, e.g. on clean shutdown.
func (s *RevealStore) Flush() { s.flush() }

func (s *RevealStore) flush() {
	s.mu.Lock()
	raw, err := json.MarshalIndent(s.settings, "", "  ")
	path := s.path
	s.mu.Unlock()
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}
