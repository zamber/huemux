package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zamber/huemux/internal/config"
	"github.com/zamber/huemux/internal/mux"
)

func TestOrderRoomLights(t *testing.T) {
	lights := []mux.Light{
		{ID: "big", Name: "Big", Size: 1.0, X: 0.1, Y: 0.5},
		{ID: "candle", Name: "Candle", Size: 0.2, X: 0.9, Y: 0.5},
		{ID: "play", Name: "Play", Size: 0.45, X: 0.5, Y: 0.5},
	}
	s := config.RevealSettings{Axis: "size", Direction: "forward"}
	got := orderRoomLights(s, lights)
	want := []string{"big", "play", "candle"} // size forward = big → small (matches the UI label)
	if got[0].ID != want[0] || got[1].ID != want[1] || got[2].ID != want[2] {
		t.Fatalf("size forward order = %v, want %v", ids(got), want)
	}
	s.Direction = "reverse"
	got = orderRoomLights(s, lights)
	if got[0].ID != "candle" {
		t.Fatalf("size reverse should start with candle, got %v", ids(got))
	}
	s = config.RevealSettings{Axis: "x", Direction: "forward"}
	got = orderRoomLights(s, lights)
	if got[0].ID != "big" || got[2].ID != "candle" { // x: 0.1, 0.5, 0.9
		t.Fatalf("x order = %v, want big,play,candle", ids(got))
	}
}

func ids(ls []mux.Light) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.ID
	}
	return out
}

// TestRevealWalkOnRoom drives a walk over the fake Salon room and asserts
// every colorable Salon light got an ON PUT with the configured brightness
// (not its previous state), in size order, with no color override when the
// setting has Color="".
func TestRevealWalkOnRoom(t *testing.T) {
	s, fb := newMuxServer(t)
	s.revealSleep = func(time.Duration) {} // no real waiting in tests

	settings := config.DefaultRevealSettings()
	settings.Enabled = true
	settings.Axis = "size"
	settings.Direction = "forward"
	settings.StaggerMS = 10
	settings.Step = 1
	settings.Brightness = 73
	settings.Color = "" // keep light color
	s.revealStore.Set(settings)

	ctx := context.Background()
	geom, all, _, _, err := s.revealRoom(ctx, muxRoom)
	if err != nil {
		t.Fatal(err)
	}
	if len(geom) != 3 {
		t.Fatalf("salon geom lights = %d, want 3", len(geom))
	}
	dispatched := s.walkRoom(ctx, "room:"+muxRoom, muxRoom, true, s.revealStore.Get(), geom, all)

	fb.mu.Lock()
	defer fb.mu.Unlock()
	// size order forward = big → small: big (1.0), play (0.45), candle (0.2).
	// Assert dispatch order (the walk's ordering guarantee); PUT arrival order
	// at the bridge additionally depends on per-light mesh latency.
	wantOrder := []string{"l-big", "l-play", "l-candle"}
	if len(dispatched) != 3 || dispatched[0] != wantOrder[0] || dispatched[1] != wantOrder[1] || dispatched[2] != wantOrder[2] {
		t.Fatalf("dispatch order = %v, want %v", dispatched, wantOrder)
	}
	if len(fb.putOrder) != 3 {
		t.Fatalf("putOrder = %v, want 3 PUTs", fb.putOrder)
	}
	for _, rid := range wantOrder {
		if _, ok := fb.lastLightPUT[rid]; !ok {
			t.Fatalf("no PUT for %s (full: %v)", rid, fb.putOrder)
		}
		body := fb.lastLightPUT[rid]
		on, _ := body["on"].(map[string]any)["on"].(bool)
		if !on {
			t.Fatalf("%s PUT not on: %v", rid, body)
		}
		dim, _ := body["dimming"].(map[string]any)["brightness"].(float64)
		if dim != 73 {
			t.Fatalf("%s brightness = %v, want 73 (the walk must apply the configured brightness, not the previous on value)", rid, dim)
		}
		if _, hasColor := body["color"]; hasColor {
			t.Fatalf("%s PUT must not touch color when Color is empty: %v", rid, body)
		}
	}
}

// TestRevealWalkOff reverses the order and sends on:false without brightness.
func TestRevealWalkOff(t *testing.T) {
	s, fb := newMuxServer(t)
	s.revealSleep = func(time.Duration) {}
	settings := config.DefaultRevealSettings()
	settings.Enabled = true
	settings.Axis = "size"
	settings.Brightness = 50
	s.revealStore.Set(settings)

	ctx := context.Background()
	geom, all, _, _, err := s.revealRoom(ctx, muxRoom)
	if err != nil {
		t.Fatal(err)
	}
	dispatched := s.walkRoom(ctx, "room:"+muxRoom, muxRoom, false, s.revealStore.Get(), geom, all)

	fb.mu.Lock()
	defer fb.mu.Unlock()
	wantOrder := []string{"l-candle", "l-play", "l-big"} // off walks reverse of on
	for i, rid := range wantOrder {
		if dispatched[i] != rid {
			t.Fatalf("off dispatch[%d] = %s, want %s (full: %v)", i, dispatched[i], rid, dispatched)
		}
		on, _ := fb.lastLightPUT[rid]["on"].(map[string]any)["on"].(bool)
		if on {
			t.Fatalf("%s should be off", rid)
		}
		if _, hasDim := fb.lastLightPUT[rid]["dimming"]; hasDim {
			t.Fatalf("off PUT must not set brightness: %v", fb.lastLightPUT[rid])
		}
	}
}

func TestRevealAPI(t *testing.T) {
	s, _ := newMuxServer(t)

	// PUT settings, GET them back
	body := `{"enabled":true,"axis":"x","direction":"reverse","stagger_ms":120,"step":2,"brightness":55,"color":"#112233"}`
	rec := httptest.NewRecorder()
	s.handleRevealRoutes(rec, httptest.NewRequest(http.MethodPut, "/api/reveal", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/reveal: %d %s", rec.Code, rec.Body.String())
	}
	var got config.RevealSettings
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Enabled || got.Axis != "x" || got.Direction != "reverse" || got.StaggerMS != 120 || got.Step != 2 || got.Brightness != 55 {
		t.Fatalf("settings round-trip: %+v", got)
	}

	rec = httptest.NewRecorder()
	s.handleRevealRoutes(rec, httptest.NewRequest(http.MethodGet, "/api/reveal?room=Salon", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/reveal: %d %s", rec.Code, rec.Body.String())
	}
	var view revealView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Room != "Salon" || len(view.Lights) != 3 {
		t.Fatalf("view: room=%s lights=%d", view.Room, len(view.Lights))
	}
	// axis x, direction reverse: ranks are assigned in walk order
	if view.Lights[0].Rank != 1 || view.Lights[2].Rank != 3 {
		t.Fatalf("ranks: %+v", view.Lights)
	}

	// walk endpoint starts a walk (async) — just assert 204 and no error
	s.revealSleep = func(time.Duration) {}
	rec = httptest.NewRecorder()
	s.handleRevealWalk(rec, httptest.NewRequest(http.MethodPost, "/api/reveal/walk", strings.NewReader(`{"room":"Salon","on":true}`)))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST walk: %d %s", rec.Code, rec.Body.String())
	}
	time.Sleep(200 * time.Millisecond)
}

func TestRevealValidate(t *testing.T) {
	v := config.RevealSettings{Enabled: true, Axis: "bogus", Direction: "sideways", StaggerMS: 99999, Step: 0, Brightness: 250, Color: "red"}.Validate()
	d := config.DefaultRevealSettings()
	if v.Axis != d.Axis || v.Direction != d.Direction || v.StaggerMS != d.StaggerMS || v.Step != d.Step || v.Brightness != d.Brightness || v.Color != d.Color {
		t.Fatalf("Validate did not clamp to defaults: %+v", v)
	}
}
