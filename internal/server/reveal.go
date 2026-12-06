package server

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/zamber/huemux/internal/config"
	"github.com/zamber/huemux/internal/lightctl"
	"github.com/zamber/huemux/internal/mux"
)

// Reveal walk: when enabled, toggling a room from the Lights tab does not
// flip every light at once — the room's on/off setting walks over all the
// room's lights in positional order (big→small by default), a step at a
// time, applying the configured brightness (and color) to each light as it
// turns on. Turning off walks the same order in reverse.

// revealLight is one light in the reveal view: geometry for the room map,
// live state for the fill, and its 1-based turn-on rank.
type revealLight struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Z          float64 `json:"z"`
	Size       float64 `json:"size"`
	HasPos     bool    `json:"has_position"`
	On         bool    `json:"on"`
	Brightness float64 `json:"brightness"`
	Rank       int     `json:"rank"`
}

type revealView struct {
	Settings config.RevealSettings `json:"settings"`
	Room     string                `json:"room"`
	Lights   []revealLight         `json:"lights"`
	Walking  bool                  `json:"walking"`
}

type revealWalkRequest struct {
	Room string `json:"room"`
	On   bool   `json:"on"`
}

// orderRoomLights sorts a room's lights by the configured axis and direction.
func orderRoomLights(s config.RevealSettings, lights []mux.Light) []mux.Light {
	n := len(lights)
	type row struct {
		l  mux.Light
		t  float64
		id string
	}
	rows := make([]row, n)
	for i, l := range lights {
		rows[i] = row{l, mux.AxisValue(s.Axis, l, i, n), l.ID}
	}
	sort.SliceStable(rows, func(a, b int) bool {
		if rows[a].t != rows[b].t {
			return rows[a].t < rows[b].t
		}
		return rows[a].id < rows[b].id
	})
	out := make([]mux.Light, n)
	for i, r := range rows {
		out[i] = r.l
	}
	if s.Direction == "reverse" {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

// revealRoom resolves the room name and its ordered lights for a view/walk.
func (s *Server) revealRoom(ctx context.Context, roomName string) ([]mux.Light, []lightctl.Light, error) {
	lights := s.lights()
	if lights == nil {
		return nil, nil, httpErr(http.StatusServiceUnavailable, "bridge not paired yet")
	}
	geom, err := s.resolveRoomLights(ctx, lights, roomName, false)
	if err != nil {
		return nil, nil, err
	}
	all, err := lights.ListLights(ctx)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[string]lightctl.Light, len(all))
	for _, l := range all {
		byID[l.ID] = l
	}
	return geom, all, nil
}

type httpError struct {
	code int
	msg  string
}

func (e httpError) Error() string { return e.msg }

func httpErr(code int, msg string) error { return httpError{code, msg} }

// handleRevealRoutes dispatches /api/reveal by method (GET view, PUT settings).
func (s *Server) handleRevealRoutes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleRevealGet(w, r)
	case http.MethodPut:
		s.handleRevealPut(w, r)
	default:
		w.Header().Set("Allow", "GET, PUT")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleRevealGet(w http.ResponseWriter, r *http.Request) {
	room := r.URL.Query().Get("room")
	if room == "" {
		room = muxRoom
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	settings := config.DefaultRevealSettings()
	if s.revealStore != nil {
		settings = s.revealStore.Get()
	}
	geom, all, err := s.revealRoom(ctx, room)
	if err != nil {
		writeRevealErr(w, err)
		return
	}
	byID := make(map[string]lightctl.Light, len(all))
	for _, l := range all {
		byID[l.ID] = l
	}
	ordered := orderRoomLights(settings, geom)
	view := revealView{Settings: settings, Room: room, Walking: s.walkInProgressRoom(room)}
	view.Lights = make([]revealLight, len(ordered))
	for i, g := range ordered {
		l := byID[g.ID]
		view.Lights[i] = revealLight{
			ID: g.ID, Name: g.Name, X: g.X, Y: g.Y, Z: g.Z,
			Size: g.Size, HasPos: g.HasPos,
			On: l.On, Brightness: l.Brightness, Rank: i + 1,
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(view)
}

func (s *Server) handleRevealPut(w http.ResponseWriter, r *http.Request) {
	if s.revealStore == nil {
		http.Error(w, "reveal store not available", http.StatusServiceUnavailable)
		return
	}
	var v config.RevealSettings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&v); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	s.revealStore.Set(v)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.revealStore.Get())
}

func (s *Server) handleRevealWalk(w http.ResponseWriter, r *http.Request) {
	var req revealWalkRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.Room == "" {
		req.Room = muxRoom
	}
	if err := s.startRoomWalkByName(req.Room, req.On); err != nil {
		writeRevealErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeRevealErr(w http.ResponseWriter, err error) {
	code := http.StatusBadGateway
	if he, ok := err.(httpError); ok {
		code = he.code
	}
	http.Error(w, err.Error(), code)
}

// walkInProgressRoom reports whether a walk is currently running for a room.
func (s *Server) walkInProgressRoom(room string) bool {
	s.revealMu.Lock()
	defer s.revealMu.Unlock()
	until, ok := s.revealWalks[room]
	return ok && time.Now().Before(until)
}

// startRoomWalkByName kicks off an async walk over a room's lights. The WS
// handler and the preview endpoint both go through here.
func (s *Server) startRoomWalkByName(room string, on bool) error {
	settings := config.DefaultRevealSettings()
	if s.revealStore != nil {
		settings = s.revealStore.Get()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	geom, _, err := s.revealRoom(ctx, room)
	cancel()
	if err != nil {
		return err
	}
	if len(geom) == 0 {
		return httpErr(http.StatusNotFound, "room has no colorable lights: "+room)
	}
	go s.walkRoom(context.Background(), room, on, settings, geom)
	return nil
}

// startRoomWalk resolves a grouped_light rid (what room_toggle carries) to a
// room name and starts the walk when reveal is enabled.
func (s *Server) startRoomWalk(groupedLightRID string, on bool) error {
	lights := s.lights()
	if lights == nil {
		return httpErr(http.StatusServiceUnavailable, "bridge not paired yet")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rooms, err := lights.ListRooms(ctx)
	if err != nil {
		return err
	}
	for _, r := range rooms {
		if r.GroupedLightID == groupedLightRID {
			return s.startRoomWalkByName(r.Name, on)
		}
	}
	return httpErr(http.StatusNotFound, "no room for grouped_light "+groupedLightRID)
}

// walkRoom applies the room setting over all the room's lights in positional
// order. ON walks forward applying brightness+color per light; OFF walks the
// same order in reverse turning lights off. Each step covers settings.Step
// lights and steps are settings.StaggerMS apart.
func (s *Server) walkRoom(ctx context.Context, room string, on bool, settings config.RevealSettings, geom []mux.Light) {
	lights := s.lights()
	if lights == nil {
		return
	}
	ordered := orderRoomLights(settings, geom)
	if !on {
		for i, j := 0, len(ordered)-1; i < j; i, j = i+1, j-1 {
			ordered[i], ordered[j] = ordered[j], ordered[i]
		}
	}
	step := settings.Step
	if step < 1 {
		step = 1
	}
	stagger := time.Duration(settings.StaggerMS) * time.Millisecond
	walkDur := time.Duration((len(ordered)+step-1)/step) * stagger
	s.revealMu.Lock()
	if s.revealWalks == nil {
		s.revealWalks = map[string]time.Time{}
	}
	s.revealWalks[room] = time.Now().Add(walkDur + 5*time.Second)
	s.revealMu.Unlock()
	defer func() {
		s.revealMu.Lock()
		delete(s.revealWalks, room)
		s.revealMu.Unlock()
	}()

	sleep := s.revealSleep
	if sleep == nil {
		sleep = time.Sleep
	}

	var r, g, b uint8
	hasColor := false
	if on && settings.Color != "" {
		if c, err := mux.Hex(settings.Color); err == nil {
			r, g, b = c.SRGB8()
			hasColor = true
		}
	}

	log.Printf("huemux: reveal walk room=%s on=%v lights=%d stagger=%s step=%d", room, on, len(ordered), stagger, step)
	for i := 0; i < len(ordered); i += step {
		batch := ordered[i:min(i+step, len(ordered))]
		var wg sync.WaitGroup
		for _, l := range batch {
			cmd := lightctl.LightCommand{On: on, TransitionMS: settings.StaggerMS}
			if on {
				cmd.Brightness = settings.Brightness
				cmd.HasColor = hasColor
				if hasColor {
					cmd.R, cmd.G, cmd.B = r, g, b
				}
			}
			wg.Add(1)
			go func(l mux.Light, cmd lightctl.LightCommand) {
				defer wg.Done()
				if err := lights.ApplyLight(ctx, l.ID, cmd); err != nil {
					log.Printf("huemux: reveal walk light %s: %v", l.ID, err)
				}
			}(l, cmd)
		}
		wg.Wait()
		if i+step < len(ordered) {
			sleep(stagger)
		}
	}
}

// revealEnabled reports whether the reveal walk is enabled in settings.
func (s *Server) revealEnabled() bool {
	if s.revealStore == nil {
		return false
	}
	return s.revealStore.Get().Enabled
}

// walkInProgressGL reports whether a walk is running for a grouped_light rid
// (used to swallow room_brightness while the walk owns the room's state).
func (s *Server) walkInProgressGL(groupedLightRID string) bool {
	lights := s.lights()
	if lights == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	rooms, err := lights.ListRooms(ctx)
	if err != nil {
		return false
	}
	for _, r := range rooms {
		if r.GroupedLightID == groupedLightRID {
			return s.walkInProgressRoom(r.Name)
		}
	}
	return false
}
