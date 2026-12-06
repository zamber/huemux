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

// Reveal walk (HX-019): when enabled, toggling a room from the Lights tab does
// not flip every light at once — the room's on/off setting walks over all the
// room's lights in positional order (big→small by default), a step at a time,
// applying the configured brightness (and optional color) to each light as it
// turns on. Turning off walks the same order in reverse.
//
// Positions come from the bridge's entertainment areas over plain CLIP REST
// (lightctl.Service.AreaPositions), so this works on a lights-only deployment
// with no engine and no area selected — using an area to sync is not required
// to use its positional data.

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
	Settings   config.RevealSettings `json:"settings"`
	Room       string                `json:"room"`
	Lights     []revealLight         `json:"lights"`
	Walking    bool                  `json:"walking"`
	AreaSource string                `json:"area_source"` // engine | bridge | fallback
	AreaName   string                `json:"area_name,omitempty"`
}

type revealWalkRequest struct {
	Room string `json:"room"`
	On   bool   `json:"on"`
}

// walkHandle tracks one running walk: expiry for the marker and a cancel
// func so a superseding toggle can stop it instead of racing it.
type walkHandle struct {
	until  time.Time
	cancel context.CancelFunc
}

// orderRoomLights sorts a room's lights by the configured axis and direction.
// The size axis is special: "forward" means big→small (descending), matching
// the UI label; every other axis is ascending in forward.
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
	desc := s.Axis == "size" // size forward = big → small; reverse flips below
	sort.SliceStable(rows, func(a, b int) bool {
		if rows[a].t != rows[b].t {
			if desc {
				return rows[a].t > rows[b].t
			}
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

// revealRoom builds the view data for one room from a single (cached) light
// listing — the playground polls this, so it must not fan out per field.
func (s *Server) revealRoom(ctx context.Context, roomName string) (geom []mux.Light, all []lightctl.Light, source, areaName string, err error) {
	lights := s.lights()
	if lights == nil {
		return nil, nil, "", "", errUnpaired
	}
	all, err = lights.ListLightsCached(ctx)
	if err != nil {
		return nil, nil, "", "", errBridge
	}
	geom = s.geometryFromList(ctx, all, roomName, false)
	source, areaName = s.areaSource(ctx, all, roomName)
	return geom, all, source, areaName, nil
}

// areaSource reports where positions came from, for the UI hint.
func (s *Server) areaSource(ctx context.Context, list []lightctl.Light, roomName string) (string, string) {
	if s.engine() != nil {
		if _, pos := s.engine().MusicLayout(); len(pos) > 0 {
			return "engine", "selected area"
		}
	}
	if s.lights() != nil {
		if areas, err := s.lights().AreaPositions(ctx); err == nil && len(areas) > 0 {
			return "bridge", "entertainment areas"
		}
	}
	return "fallback", ""
}

var errUnpaired = httpError{http.StatusServiceUnavailable, "bridge not paired yet"}
var errBridge = httpError{http.StatusBadGateway, "bridge unreachable"}

type httpError struct {
	code int
	msg  string
}

func (e httpError) Error() string { return e.msg }

func writeRevealErr(w http.ResponseWriter, err error) {
	code := http.StatusBadGateway
	msg := "bridge error"
	if he, ok := err.(httpError); ok {
		code, msg = he.code, he.msg
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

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
	geom, all, source, areaName, err := s.revealRoom(ctx, room)
	if err != nil {
		writeRevealErr(w, err)
		return
	}
	byID := make(map[string]lightctl.Light, len(all))
	for _, l := range all {
		byID[l.ID] = l
	}
	ordered := orderRoomLights(settings, geom)
	view := revealView{Settings: settings, Room: room, Walking: s.walkInProgress("room:" + room), AreaSource: source, AreaName: areaName}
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
		writeRevealErr(w, errUnpaired)
		return
	}
	var v config.RevealSettings
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&v); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	// Enums and color are rejected outright when invalid — silently replacing
	// them with defaults made a bad PUT look like success. Numeric ranges are
	// clamped.
	if !revealAxisOK(v.Axis) || (v.Direction != "forward" && v.Direction != "reverse") {
		http.Error(w, "invalid axis or direction", http.StatusBadRequest)
		return
	}
	if v.Color != "" {
		if _, err := mux.Hex(v.Color); err != nil {
			http.Error(w, "invalid color: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	s.revealStore.Set(v)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.revealStore.Get())
}

func revealAxisOK(axis string) bool {
	switch axis {
	case "size", "x", "y", "z", "index", "radial":
		return true
	}
	return false
}

func (s *Server) handleRevealWalk(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req revealWalkRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.Room == "" {
		req.Room = muxRoom
	}
	lights := s.lights()
	if lights == nil {
		writeRevealErr(w, errUnpaired)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, err := lights.ListRooms(ctx); err != nil {
		writeRevealErr(w, errBridge)
		return
	}
	// Resolve async: the walk endpoint must not block the caller on bridge
	// reads. Unknown-room 404s are best-effort via the cached group map.
	if lights.RoomNameByGroupedLight("") == "" && !s.roomExists(ctx, req.Room) {
		writeRevealErr(w, httpError{http.StatusNotFound, "unknown room: " + req.Room})
		return
	}
	s.startRoomWalkByNameAsync(req.Room, req.On)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) roomExists(ctx context.Context, room string) bool {
	lights := s.lights()
	rooms, err := lights.ListRooms(ctx)
	if err != nil {
		return true // let the async path decide; don't 404 on a transient error
	}
	for _, r := range rooms {
		if r.Name == room {
			return true
		}
	}
	return false
}

// walkInProgress reports whether a walk is active for a marker key
// ("room:<name>" or "gl:<grouped_light rid>").
func (s *Server) walkInProgress(key string) bool {
	s.revealMu.Lock()
	defer s.revealMu.Unlock()
	h, ok := s.revealWalks[key]
	return ok && time.Now().Before(h.until)
}

// markWalk registers a walk marker synchronously (before any bridge reads)
// so a room_brightness arriving back-to-back with room_toggle is swallowed
// from the first moment. A second walk on the same key cancels the first.
func (s *Server) markWalk(key string, dur time.Duration, cancel context.CancelFunc) {
	s.revealMu.Lock()
	defer s.revealMu.Unlock()
	if s.revealWalks == nil {
		s.revealWalks = map[string]*walkHandle{}
	}
	if old, ok := s.revealWalks[key]; ok && old.cancel != nil {
		old.cancel()
	}
	s.revealWalks[key] = &walkHandle{until: time.Now().Add(dur), cancel: cancel}
}

func (s *Server) clearWalk(key string) {
	s.revealMu.Lock()
	defer s.revealMu.Unlock()
	delete(s.revealWalks, key)
}

// startRoomWalkByNameAsync kicks off a walk without blocking the caller.
func (s *Server) startRoomWalkByNameAsync(room string, on bool) {
	go func() {
		settings := config.DefaultRevealSettings()
		if s.revealStore != nil {
			settings = s.revealStore.Get()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		key := "room:" + room
		// Provisional marker so room_brightness is swallowed from now; the
		// walk re-marks with the real duration once it knows the light count.
		s.markWalk(key, 30*time.Second, cancel)
		geom, all, _, _, err := s.revealRoom(ctx, room)
		if err != nil {
			s.clearWalk(key)
			cancel()
			log.Printf("huemux: reveal walk room=%s: %v", room, err)
			return
		}
		if len(geom) == 0 {
			s.clearWalk(key)
			cancel()
			log.Printf("huemux: reveal walk room=%s: no lights in room", room)
			return
		}
		s.walkRoom(ctx, key, room, on, settings, geom, all)
	}()
}

// startRoomWalk handles a WS room_toggle: with reveal enabled it starts a
// walk instead of a plain group toggle. The marker is registered synchronously
// so the room_brightness that lights.js sends right after is swallowed. On
// resolution failure it falls back to a plain SetRoomOn — a toggle must never
// become a silent no-op.
func (s *Server) startRoomWalk(groupedLightRID string, on bool) {
	lights := s.lights()
	if lights == nil {
		return
	}
	key := "gl:" + groupedLightRID
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	s.markWalk(key, 30*time.Second, cancel)
	go func() {
		room := lights.RoomNameByGroupedLight(groupedLightRID)
		if room == "" {
			// Fall back to a REST lookup once; the cache may be cold.
			rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
			rooms, err := lights.ListRooms(rctx)
			rcancel()
			if err == nil {
				for _, r := range rooms {
					if r.GroupedLightID == groupedLightRID {
						room = r.Name
						break
					}
				}
			}
		}
		if room == "" {
			s.clearWalk(key)
			cancel()
			log.Printf("huemux: room_toggle %s: reveal walk: no room for grouped_light, falling back to plain toggle", groupedLightRID)
			wctx, wcancel := context.WithTimeout(context.Background(), 15*time.Second)
			_ = lights.SetRoomOn(wctx, groupedLightRID, on)
			wcancel()
			return
		}
		settings := config.DefaultRevealSettings()
		if s.revealStore != nil {
			settings = s.revealStore.Get()
		}
		geom, all, _, _, err := s.revealRoom(ctx, room)
		if err != nil || len(geom) == 0 {
			s.clearWalk(key)
			cancel()
			log.Printf("huemux: room_toggle %s: reveal walk failed (%v), falling back to plain toggle", groupedLightRID, err)
			wctx, wcancel := context.WithTimeout(context.Background(), 15*time.Second)
			_ = lights.SetRoomOn(wctx, groupedLightRID, on)
			wcancel()
			return
		}
		s.walkRoom(ctx, key, room, on, settings, geom, all)
	}()
}

// walkRoom applies the room setting over all the room's lights in positional
// order and returns the dispatch order (light ids). ON walks forward applying
// brightness+color per light (only to dimmable/colorable lights — the bridge
// rejects those fields otherwise); OFF walks the same order in reverse. Steps
// are dispatched on a timer, not waited on, so slow per-light PUTs don't stack
// onto the stagger; the returned order is the dispatch order, which is the
// walk's ordering guarantee (PUT arrival order at the bridge also depends on
// per-light mesh latency).
func (s *Server) walkRoom(ctx context.Context, key, room string, on bool, settings config.RevealSettings, geom []mux.Light, all []lightctl.Light) []string {
	lights := s.lights()
	if lights == nil {
		return nil
	}
	capable := make(map[string]lightctl.Light, len(all))
	for _, l := range all {
		capable[l.ID] = l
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
	steps := (len(ordered) + step - 1) / step
	walkDur := time.Duration(steps)*stagger + 3*time.Second
	sleep := s.revealSleep
	if sleep == nil {
		sleep = time.Sleep
	}
	// Re-mark with the real duration (supersedes the provisional marker).
	s.revealMu.Lock()
	if h, ok := s.revealWalks[key]; ok && h.cancel != nil {
		s.revealWalks[key] = &walkHandle{until: time.Now().Add(walkDur), cancel: h.cancel}
	}
	s.revealMu.Unlock()
	defer func() {
		sleep(walkDur)
		s.clearWalk(key)
		s.broadcastWalk(room, on, "done")
	}()

	var r, g, b uint8
	hasColor := false
	if on && settings.Color != "" {
		if c, err := mux.Hex(settings.Color); err == nil {
			r, g, b = c.SRGB8()
			hasColor = true
		}
	}

	log.Printf("huemux: reveal walk room=%s on=%v lights=%d stagger=%s step=%d", room, on, len(ordered), stagger, step)
	s.broadcastWalk(room, on, "started")

	var wg sync.WaitGroup
	dispatched := make([]string, 0, len(ordered))
	for i := 0; i < len(ordered); i += step {
		if i > 0 {
			sleep(stagger)
		}
		if ctx.Err() != nil {
			break // superseded by a newer toggle
		}
		batch := ordered[i:min(i+step, len(ordered))]
		for _, l := range batch {
			dispatched = append(dispatched, l.ID)
		}
		for _, l := range batch {
			cmd := lightctl.LightCommand{On: on, TransitionMS: settings.StaggerMS}
			if on {
				if c := capable[l.ID]; c.Dimmable {
					cmd.Brightness = settings.Brightness
				}
				if hasColor && capable[l.ID].Colorable {
					cmd.HasColor = true
					cmd.R, cmd.G, cmd.B = r, g, b
				}
			}
			wg.Add(1)
			go func(l mux.Light, cmd lightctl.LightCommand) {
				defer wg.Done()
				if err := lights.ApplyLight(ctx, l.ID, cmd); err != nil && ctx.Err() == nil {
					log.Printf("huemux: reveal walk light %s: %v", l.ID, err)
				}
			}(l, cmd)
		}
	}
	wg.Wait()
	return dispatched
}

// broadcastWalk pushes a reveal_walk frame so UIs can show walk progress
// without polling.
func (s *Server) broadcastWalk(room string, on bool, phase string) {
	raw, err := json.Marshal(map[string]any{
		"type": "reveal_walk", "room": room, "on": on, "phase": phase,
	})
	if err != nil {
		return
	}
	s.broadcast(raw)
}

// revealEnabled reports whether the reveal walk is enabled in settings.
func (s *Server) revealEnabled() bool {
	if s.revealStore == nil {
		return false
	}
	return s.revealStore.Get().Enabled
}

// walkInProgressGL reports whether a walk is running for a grouped_light rid —
// marker-only, no bridge round-trip (called from the WS read loop).
func (s *Server) walkInProgressGL(groupedLightRID string) bool {
	return s.walkInProgress("gl:" + groupedLightRID)
}
