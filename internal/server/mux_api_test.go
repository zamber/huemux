package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zamber/huemux/internal/hue"
	"github.com/zamber/huemux/internal/mux"
	"github.com/zamber/huemux/internal/preset"
)

// salonLights builds a fake Salon inventory: two colorable lamps, one
// colorable candle, one non-colorable lamp in another room.
func salonLights() ([]hue.Light, []hue.Group, map[string]hue.GroupedLight) {
	mk := func(id, name, archetype string, color bool) hue.Light {
		l := hue.Light{ID: id, Owner: hue.ResourceIdentifier{RID: "dev-" + id, RType: "device"}, Metadata: hue.Metadata{Name: name, Archetype: archetype}}
		l.On.On = true
		l.Dimming = &struct {
			Brightness float64 `json:"brightness"`
		}{Brightness: 80}
		if color {
			l.Color = &struct {
				XY struct {
					X float64 `json:"x"`
					Y float64 `json:"y"`
				} `json:"xy"`
			}{}
		}
		return l
	}
	lights := []hue.Light{
		mk("l-big", "Big lamp", "pendant_round", true),
		mk("l-candle", "Candle", "candle", true),
		mk("l-play", "Play bar", "hue_play", true),
		mk("l-other", "Bedroom lamp", "pendant_round", false),
	}
	rooms := []hue.Group{{
		ID:       "room-salon",
		Metadata: hue.Metadata{Name: "Salon"},
		Children: []hue.ResourceIdentifier{
			{RID: "dev-l-big", RType: "device"},
			{RID: "dev-l-candle", RType: "device"},
			{RID: "dev-l-play", RType: "device"},
		},
		Services: []hue.ResourceIdentifier{{RID: "gl-salon", RType: "grouped_light"}},
	}, {
		ID:       "room-bed",
		Metadata: hue.Metadata{Name: "Sypialnia"},
		Children: []hue.ResourceIdentifier{{RID: "dev-l-other", RType: "device"}},
		Services: []hue.ResourceIdentifier{{RID: "gl-bed", RType: "grouped_light"}},
	}}
	grouped := map[string]hue.GroupedLight{
		"gl-salon": {ID: "gl-salon"},
		"gl-bed":   {ID: "gl-bed"},
	}
	return lights, rooms, grouped
}

func newMuxServer(t *testing.T) (*Server, *fakeBridge) {
	t.Helper()
	lights, rooms, grouped := salonLights()
	fb := newFakeBridge(t, lights, rooms, grouped)
	s := newLightsServer(t, fb)
	// attachMux runs async after pairing; wait until the runtime is up.
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.muxMu.Lock()
		ok := s.muxRT != nil
		s.muxMu.Unlock()
		if ok || time.Now().After(deadline) {
			if !ok {
				t.Fatal("mux runtime did not attach")
			}
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	return s, fb
}

func doReq(t *testing.T, s *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	switch {
	case path == "/api/mux":
		s.handleMux(rec, req)
	case path == "/api/mux/state":
		s.handleMuxState(rec, req)
	case path == "/api/mux/start":
		s.handleMuxStart(rec, req)
	case path == "/api/mux/stop":
		s.handleMuxStop(rec, req)
	case path == "/api/mux/off":
		s.handleMuxOff(rec, req)
	case path == "/api/mux/presets":
		s.handleMuxPresets(rec, req)
	case strings.HasPrefix(path, "/api/mux/presets/"):
		req.SetPathValue("slug", strings.TrimPrefix(path, "/api/mux/presets/"))
		s.handleMuxPresetSlug(rec, req)
	default:
		t.Fatalf("no route for %s", path)
	}
	return rec
}

func TestMuxGetShape(t *testing.T) {
	s, _ := newMuxServer(t)
	rec := doReq(t, s, http.MethodGet, "/api/mux", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/mux: %d %s", rec.Code, rec.Body.String())
	}
	var view struct {
		Catalog struct {
			Effects []struct {
				Type string `json:"type"`
			} `json:"effects"`
		} `json:"catalog"`
		Lights []mux.Light  `json:"lights"`
		Ready  bool         `json:"ready"`
		Doc    mux.Document `json:"doc"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if !view.Ready {
		t.Fatal("mux should be ready when paired")
	}
	// Only Salon colorable lights, with size ranks from archetypes.
	if len(view.Lights) != 3 {
		t.Fatalf("lights = %d, want 3 Salon colorable: %+v", len(view.Lights), view.Lights)
	}
	sizes := map[string]float64{}
	for _, l := range view.Lights {
		sizes[l.ID] = l.Size
	}
	if sizes["l-big"] != 1.0 || sizes["l-candle"] != 0.2 || sizes["l-play"] != 0.45 {
		t.Fatalf("size ranks: %+v", sizes)
	}
	// reveal must be in the catalog.
	found := false
	for _, e := range view.Catalog.Effects {
		if e.Type == "reveal" {
			found = true
		}
	}
	if !found {
		t.Fatal("reveal effect missing from catalog")
	}
}

func TestMuxPutStartStopOff(t *testing.T) {
	s, fb := newMuxServer(t)

	rec := doReq(t, s, http.MethodGet, "/api/mux", "")
	var view struct {
		Doc mux.Document `json:"doc"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	doc := view.Doc
	// Add a reveal lane and change transition_ms to prove live application.
	doc.Lanes = append(doc.Lanes, mux.LaneDoc{
		ID:     "reveal-1",
		Name:   "Lights up",
		Source: mux.NodeDoc{Type: "timer", Params: map[string]any{"bpm": 30}},
		Effect: mux.NodeDoc{Type: "reveal", Params: map[string]any{"axis": "size", "direction": "reverse", "speed": 0.5}},
		Blend:  "add",
	})
	doc.Output.TransitionMS = 777
	raw, _ := json.Marshal(map[string]any{"doc": doc})
	rec = doReq(t, s, http.MethodPut, "/api/mux", string(raw))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/mux: %d %s", rec.Code, rec.Body.String())
	}
	s.muxMu.Lock()
	sink := s.muxSink
	s.muxMu.Unlock()
	if got := sink.TransitionMS(); got != 777 {
		t.Fatalf("transition_ms after PUT = %d, want 777 (live apply)", got)
	}

	rec = doReq(t, s, http.MethodPost, "/api/mux/start", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	// Let the output loop push a frame to the fake bridge.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		fb.mu.Lock()
		n := len(fb.lastLightPUT)
		fb.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	fb.mu.Lock()
	n := len(fb.lastLightPUT)
	fb.mu.Unlock()
	if n == 0 {
		t.Fatal("running mux produced no light PUTs on the fake bridge")
	}

	rec = doReq(t, s, http.MethodGet, "/api/mux/state", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("state: %d", rec.Code)
	}
	var st struct {
		Running bool `json:"running"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if !st.Running {
		t.Fatal("state.running = false after start")
	}

	rec = doReq(t, s, http.MethodPost, "/api/mux/stop", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("stop: %d", rec.Code)
	}
	rec = doReq(t, s, http.MethodPost, "/api/mux/off", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("off: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMuxPutRejectsBadDoc(t *testing.T) {
	s, _ := newMuxServer(t)
	bad := `{"doc":{"version":1,"name":"x","lights":["nope"],"lanes":[]}}`
	rec := doReq(t, s, http.MethodPut, "/api/mux", bad)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT with unknown light: %d, want 400 (%s)", rec.Code, rec.Body.String())
	}
}

func TestMuxPresetsCRUD(t *testing.T) {
	s, _ := newMuxServer(t)
	rec := doReq(t, s, http.MethodGet, "/api/mux/presets", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("presets: %d", rec.Code)
	}
	var list []struct {
		Slug    string `json:"slug"`
		Builtin bool   `json:"builtin"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) == 0 {
		t.Fatal("expected builtin presets")
	}
	// Save current doc as a user preset.
	rec = doReq(t, s, http.MethodGet, "/api/mux", "")
	var view struct {
		Doc mux.Document `json:"doc"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &view)
	raw, _ := json.Marshal(view.Doc)
	rec = doReq(t, s, http.MethodPut, "/api/mux/presets/mytest", string(raw))
	if rec.Code != http.StatusOK {
		t.Fatalf("preset PUT: %d %s", rec.Code, rec.Body.String())
	}
	rec = doReq(t, s, http.MethodGet, "/api/mux/presets/mytest", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("preset GET: %d", rec.Code)
	}
	rec = doReq(t, s, http.MethodDelete, "/api/mux/presets/mytest", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preset DELETE: %d", rec.Code)
	}
	// Builtin slugs are read-only.
	rec = doReq(t, s, http.MethodDelete, "/api/mux/presets/salon_rainbow", "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("delete builtin: %d, want 409", rec.Code)
	}
}

func TestApplyAreaPositions(t *testing.T) {
	inv := []mux.Light{
		{ID: "a", Size: 1},
		{ID: "b", Size: 0.2},
	}
	applyAreaPositions(inv, map[string]preset.Pos3{
		"a": {X: -1, Y: 0, Z: 1},
		// b intentionally absent → stays on the fallback circle
	})
	if !inv[0].HasPos || inv[0].X != 0 || inv[0].Y != 0.5 || inv[0].Z != 1 {
		t.Fatalf("a = %+v, want normalized (0, 0.5, 1) HasPos", inv[0])
	}
	if inv[1].HasPos {
		t.Fatalf("b should keep HasPos=false, got %+v", inv[1])
	}
}

func TestSizeRank(t *testing.T) {
	cases := []struct {
		archetype, modelID string
		want               float64
	}{
		{"candle", "", 0.2},
		{"hue_play", "", 0.45},
		{"lightstrip_plus", "", 0.45},
		{"pendant_round", "", 1.0},
		{"flexible_lamp", "", 1.0},
		{"", "", 1.0},
		// model id wins over a misleading archetype (candles default to
		// flexible_lamp in the Hue app):
		{"flexible_lamp", "LCE002", 0.2},
		{"flexible_lamp", "LCF001", 0.2},
		{"pendant_round", "LCT024", 0.45},
		{"", "440400982841", 0.45},
		{"", "LST002", 0.45},
		{"hue_iris", "LLC010", 0.6},
		{"pendant_round", "LCA012", 1.0},
	}
	for _, c := range cases {
		if got := sizeRank(c.archetype, c.modelID); got != c.want {
			t.Errorf("sizeRank(%q, %q) = %v, want %v", c.archetype, c.modelID, got, c.want)
		}
	}
}
