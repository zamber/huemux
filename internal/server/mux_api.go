package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/zamber/huemux/internal/engine"
	"github.com/zamber/huemux/internal/hue"
	"github.com/zamber/huemux/internal/lightctl"
	"github.com/zamber/huemux/internal/mux"
	"github.com/zamber/huemux/internal/muxhue"
	"github.com/zamber/huemux/internal/muxrun"
)

// muxRoom is the only room the multiplexer drives. The user asked for the
// Salon lamps specifically; keeping the default here rather than in the UI
// means the API cannot accidentally be pointed at the bedroom by a stale
// document.
const muxRoom = "Salon"

// attachMux resolves the Salon inventory and builds the runtime. It runs in
// the background after pairing because /api/lights talks to the bridge and
// startup should not wait for it.
func (s *Server) attachMux(lights *lightctl.Service) {
	if lights == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	inv, err := s.resolveMuxLights(ctx, lights)
	cancel()
	if err != nil {
		log.Printf("huemux: mux: resolving %s lights: %v", muxRoom, err)
		return
	}
	if len(inv) == 0 {
		log.Printf("huemux: mux: no colorable lights in room %q", muxRoom)
		return
	}

	doc := mux.DefaultDocument(inv)
	if s.muxStore != nil {
		if raw, ok := s.muxStore.LoadCurrent(); ok {
			if d, err := mux.ParseDocument(raw); err == nil {
				if _, err := mux.Compile(d, inv); err == nil {
					doc = d
				}
			}
		}
	}
	prog, err := mux.Compile(doc, inv)
	if err != nil {
		doc = mux.DefaultDocument(inv)
		prog, err = mux.Compile(doc, inv)
		if err != nil {
			log.Printf("huemux: mux: default document does not compile: %v", err)
			return
		}
	}

	sink := muxhue.New(lights, doc.Output.TransitionMS, 4)
	providers := muxrun.Providers{Audio: s.muxAudioProvider()}
	if eng := s.engine(); eng != nil {
		providers.Video = muxVideoProvider(eng)
	}
	rt := muxrun.New(inv, sink, providers)
	rt.SetProgram(prog)

	s.muxMu.Lock()
	old := s.muxRT
	s.muxRT = rt
	s.muxSink = sink
	s.muxDoc = doc
	s.muxInv = inv
	s.muxMu.Unlock()
	if old != nil {
		old.Close()
	}
}

// muxAudioProvider adapts the server's existing music.State into the mux's
// transport-free AudioInput. The mux never opens a capture path of its own.
func (s *Server) muxAudioProvider() func() mux.AudioInput {
	return func() mux.AudioInput {
		f, active, _ := s.music.Snapshot()
		if !active {
			return mux.AudioInput{}
		}
		bands := make([]float64, len(f.FFT))
		for i, v := range f.FFT {
			bands[i] = float64(v)
		}
		wave := make([]float64, len(f.Wave))
		for i, v := range f.Wave {
			wave[i] = float64(v)
		}
		return mux.AudioInput{Active: true, Bands: bands, Wave: wave}
	}
}

// muxVideoProvider adapts the engine's live per-zone colors into the mux's
// VideoInput, so `video` sources and `video_map` lanes work while a screen
// sync (or music preset with an entertainment_area node) is producing frames.
func muxVideoProvider(eng *engine.Engine) func() mux.VideoInput {
	return func() mux.VideoInput {
		snap := eng.Snapshot()
		if !snap.Settings.VideoSync || snap.GridW == 0 {
			return mux.VideoInput{}
		}
		colors := make(map[string]mux.Color, len(snap.Zones))
		for _, z := range snap.Zones {
			if z.LightRID == "" {
				continue
			}
			c, err := mux.Hex(fmt.Sprintf("#%02x%02x%02x", z.R, z.G, z.B))
			if err != nil {
				continue
			}
			colors[z.LightRID] = c
		}
		if len(colors) == 0 {
			return mux.VideoInput{}
		}
		return mux.VideoInput{Active: true, Colors: colors}
	}
}

// sizeRank maps a light to a 0..1 "big lamp" rank so positional effects can
// order big→small (or reverse). Model id wins over archetype: the Hue app
// leaves candles at the default flexible_lamp archetype, but LCE002 etc. are
// unambiguous. Candles and Play bars/strips are small, decorative lamps
// (iris/bloom/go) mid, pendant/ceiling/floor lamps big.
func sizeRank(archetype, modelID string) float64 {
	switch m := strings.ToUpper(modelID); {
	case strings.HasPrefix(m, "LCE"), strings.HasPrefix(m, "LCF"):
		return 0.2 // color/white-ambiance candle
	case strings.HasPrefix(m, "LCT024"), m == "440400982841", strings.HasPrefix(m, "LST"), strings.HasPrefix(m, "LCL"):
		return 0.45 // play bar / lightstrip / gradient lightstrip
	case strings.HasPrefix(m, "LLC"):
		return 0.6 // iris, bloom, go
	}
	switch a := strings.ToLower(archetype); {
	case strings.Contains(a, "candle"):
		return 0.2
	case strings.Contains(a, "play"), strings.Contains(a, "strip"):
		return 0.45
	default:
		return 1.0
	}
}

// applyAreaPositions stamps real entertainment-area channel positions onto
// the inventory, normalized from Hue's -1..+1 to the mux's 0..1. Lights the
// area does not cover keep HasPos=false and get the circle fallback.
func applyAreaPositions(inv []mux.Light, positions map[string]hue.Position) {
	for i := range inv {
		p, ok := positions[inv[i].ID]
		if !ok {
			continue
		}
		inv[i].X = (p.X + 1) / 2
		inv[i].Y = (p.Y + 1) / 2
		inv[i].Z = (p.Z + 1) / 2
		inv[i].HasPos = true
	}
}

// positionMapFor picks position sources for a room's lights. The engine's
// selected area (full profile) is the highest-priority candidate; on a
// lights-only profile the bridge's own entertainment areas are read over
// plain CLIP REST — no area is selected or streamed. The winning area is the
// one with the largest overlap with the room's lights, ties broken
// deterministically by area id; lights the winner does not cover fall back
// to other areas, and only lights no area knows get the circle fallback.
func (s *Server) positionMapFor(ctx context.Context, list []lightctl.Light, roomName string, roomLightIDs []string) map[string]hue.Position {
	inRoom := make(map[string]bool, len(roomLightIDs))
	for _, id := range roomLightIDs {
		inRoom[id] = true
	}
	merged := map[string]hue.Position{}

	// Candidate areas, engine-selected first, then REST areas sorted by id so
	// the merge is deterministic (Go map iteration order is not).
	type cand struct {
		id  string
		pos map[string]hue.Position
	}
	var cands []cand
	if eng := s.engine(); eng != nil {
		if _, pos := eng.MusicLayout(); len(pos) > 0 {
			p := make(map[string]hue.Position, len(pos))
			for rid, v := range pos {
				p[rid] = hue.Position{X: v.X, Y: v.Y, Z: v.Z}
			}
			cands = append(cands, cand{"engine:selected", p})
		}
	}
	if s.lights() != nil {
		if areas, err := s.lights().AreaPositions(ctx); err == nil {
			ids := make([]string, 0, len(areas))
			for id := range areas {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				cands = append(cands, cand{id, areas[id]})
			}
		}
	}
	// Overlap-ranked merge: best-overlap area first, then per-light fallback
	// from the remaining candidates in deterministic order.
	sort.SliceStable(cands, func(a, b int) bool {
		oa, ob := 0, 0
		for rid := range cands[a].pos {
			if inRoom[rid] {
				oa++
			}
		}
		for rid := range cands[b].pos {
			if inRoom[rid] {
				ob++
			}
		}
		if oa != ob {
			return oa > ob
		}
		return cands[a].id < cands[b].id
	})
	for _, c := range cands {
		for rid, p := range c.pos {
			if _, ok := merged[rid]; !ok {
				merged[rid] = p
			}
		}
	}
	return merged
}

// geometryFromList builds the positioned light list for a room from an
// already-fetched light list: size rank from the device model, real
// entertainment-area channel positions when any are known (see
// positionMapFor), and a synthetic circle as the last-resort fallback so
// radial ordering still works when no area knows a light.
func (s *Server) geometryFromList(ctx context.Context, list []lightctl.Light, roomName string, colorableOnly bool) []mux.Light {
	out := make([]mux.Light, 0, len(list))
	for _, l := range list {
		if l.RoomName != roomName || (colorableOnly && !l.Colorable) {
			continue
		}
		out = append(out, mux.Light{ID: l.ID, Name: l.Name, Size: sizeRank(l.Archetype, l.ModelID)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	ids := make([]string, len(out))
	for i, l := range out {
		ids[i] = l.ID
	}
	applyAreaPositions(out, s.positionMapFor(ctx, list, roomName, ids))
	// Fallback for lights no area knows about (or no areas at all): a circle
	// is stable and keeps radial effects meaningful without a bridge
	// round-trip.
	n := len(out)
	for i := range out {
		if out[i].HasPos || n == 0 {
			continue
		}
		a := 2*math.Pi*float64(i)/float64(n) - math.Pi/2
		out[i].X = 0.5 + 0.38*math.Cos(a)
		out[i].Y = 0.5 + 0.38*math.Sin(a)
	}
	return out
}

func (s *Server) resolveRoomLights(ctx context.Context, lights *lightctl.Service, roomName string, colorableOnly bool) ([]mux.Light, error) {
	list, err := lights.ListLights(ctx)
	if err != nil {
		return nil, err
	}
	return s.geometryFromList(ctx, list, roomName, colorableOnly), nil
}

func (s *Server) resolveMuxLights(ctx context.Context, lights *lightctl.Service) ([]mux.Light, error) {
	return s.resolveRoomLights(ctx, lights, muxRoom, true)
}

type muxView struct {
	Catalog mux.CatalogData  `json:"catalog"`
	Doc     mux.Document     `json:"doc"`
	Lights  []mux.Light      `json:"lights"`
	Status  muxrun.Snapshot  `json:"status"`
	Presets []mux.PresetInfo `json:"presets"`
	Ready   bool             `json:"ready"`
	Error   string           `json:"error,omitempty"`
}

type muxPutRequest struct {
	Doc  mux.Document `json:"doc"`
	Slug string       `json:"slug,omitempty"`
}

func (s *Server) handleMux(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleMuxGet(w, r)
	case http.MethodPut:
		s.handleMuxPut(w, r)
	default:
		w.Header().Set("Allow", "GET, PUT")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleMuxGet(w http.ResponseWriter, r *http.Request) {
	s.muxMu.Lock()
	rt, doc, inv, store := s.muxRT, s.muxDoc, s.muxInv, s.muxStore
	s.muxMu.Unlock()

	if doc.Name == "" && len(inv) > 0 {
		doc = mux.DefaultDocument(inv)
	}
	view := muxView{
		Catalog: mux.Catalog(),
		Doc:     doc,
		Lights:  inv,
		Ready:   rt != nil,
	}
	if rt != nil {
		view.Status = rt.Snapshot()
	} else {
		view.Error = "bridge not paired yet"
	}
	if store != nil {
		view.Presets = store.List()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(view)
}

func (s *Server) handleMuxPut(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "body too large or unreadable", http.StatusBadRequest)
		return
	}
	var req muxPutRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	s.muxMu.Lock()
	rt, inv, store, sink := s.muxRT, append([]mux.Light(nil), s.muxInv...), s.muxStore, s.muxSink
	s.muxMu.Unlock()
	if rt == nil || len(inv) == 0 {
		http.Error(w, "bridge not paired yet", http.StatusServiceUnavailable)
		return
	}
	prog, err := mux.Compile(req.Doc, inv)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	rt.SetProgram(prog)
	// transition_ms is a sink property, not a program property — apply it
	// live so editing it in the UI takes effect on the next frame.
	if sink != nil {
		sink.SetTransitionMS(req.Doc.Output.TransitionMS)
	}

	docRaw, err := json.Marshal(req.Doc)
	if err != nil {
		http.Error(w, "could not encode document", http.StatusInternalServerError)
		return
	}
	if store != nil {
		_ = store.SaveCurrent(docRaw)
		if req.Slug != "" {
			if err := store.Put(req.Slug, docRaw); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
	}
	s.muxMu.Lock()
	s.muxDoc = req.Doc
	s.muxMu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func (s *Server) handleMuxState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.muxMu.Lock()
	rt := s.muxRT
	s.muxMu.Unlock()
	if rt == nil {
		http.Error(w, "bridge not paired yet", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rt.Snapshot())
}

func (s *Server) handleMuxStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.muxMu.Lock()
	rt, sink := s.muxRT, s.muxSink
	s.muxMu.Unlock()
	if rt == nil {
		http.Error(w, "bridge not paired yet", http.StatusServiceUnavailable)
		return
	}
	if sink != nil {
		sink.Reset()
	}
	if err := rt.Start(); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMuxStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.muxMu.Lock()
	rt := s.muxRT
	s.muxMu.Unlock()
	if rt == nil {
		http.Error(w, "bridge not paired yet", http.StatusServiceUnavailable)
		return
	}
	rt.Stop()
	w.WriteHeader(http.StatusNoContent)
}

// handleMuxOff is the "leave it dark" action: stop the clock, forget the
// duplicate-suppression cache, and send one all-off frame. It is separate
// from Stop because stopping a running effect should leave the last frame up,
// not black the room.
func (s *Server) handleMuxOff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.muxMu.Lock()
	rt, sink, inv := s.muxRT, s.muxSink, s.muxInv
	s.muxMu.Unlock()
	if rt == nil {
		http.Error(w, "bridge not paired yet", http.StatusServiceUnavailable)
		return
	}
	rt.Stop()
	if sink != nil {
		sink.Reset()
		out := make(map[string]mux.LightState, len(inv))
		for _, l := range inv {
			out[l.ID] = mux.LightState{}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if err := sink.Apply(ctx, out); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMuxPresets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.muxMu.Lock()
	store := s.muxStore
	s.muxMu.Unlock()
	var list []mux.PresetInfo
	if store != nil {
		list = store.List()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(list)
}

func (s *Server) handleMuxPresetSlug(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if slug == "" {
		http.Error(w, "missing slug", http.StatusBadRequest)
		return
	}
	s.muxMu.Lock()
	store := s.muxStore
	s.muxMu.Unlock()
	if store == nil {
		http.Error(w, "preset store not available", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		raw, ok := store.Get(slug)
		if !ok {
			http.Error(w, "preset not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	case http.MethodPut:
		r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "body too large or unreadable", http.StatusBadRequest)
			return
		}
		if err := store.Put(slug, raw); err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, mux.ErrBuiltinSlug) {
				status = http.StatusConflict
			}
			http.Error(w, err.Error(), status)
			return
		}
		w.WriteHeader(http.StatusOK)
	case http.MethodDelete:
		if err := store.Delete(slug); err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, mux.ErrBuiltinSlug) {
				status = http.StatusConflict
			}
			http.Error(w, err.Error(), status)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
