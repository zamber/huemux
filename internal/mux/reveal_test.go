package mux

import (
	"testing"
	"time"
)

func newReveal(t *testing.T, params map[string]any) Effect {
	t.Helper()
	spec := findEffectSpec(t, "reveal")
	e, err := spec.New(params)
	if err != nil {
		t.Fatalf("reveal New: %v", err)
	}
	return e
}

func findEffectSpec(t *testing.T, typ string) EffectSpec {
	t.Helper()
	s, ok := effects[typ]
	if !ok {
		t.Fatalf("no effect %q registered", typ)
	}
	return s
}

// revealLights: five lights spread along x, distinct sizes, so both the x and
// the size axis have a known order.
func revealLights() []Light {
	return []Light{
		{ID: "big", Name: "Big", X: 0.1, Y: 0.5, Z: 0.9, Size: 1.0, HasPos: true},
		{ID: "mid", Name: "Mid", X: 0.4, Y: 0.5, Z: 0.5, Size: 0.5, HasPos: true},
		{ID: "play", Name: "Play", X: 0.6, Y: 0.5, Z: 0.2, Size: 0.45, HasPos: true},
		{ID: "candle", Name: "Candle", X: 0.9, Y: 0.5, Z: 0.1, Size: 0.2, HasPos: true},
	}
}

func renderAt(e Effect, sec float64, lights []Light) map[string]Color {
	now := time.Unix(int64(sec), int64((sec-float64(int64(sec)))*1e9))
	return e.Render(RenderInput{Now: now, Source: SourceOutput{}, Lights: lights})
}

func TestRevealOrderAlongAxis(t *testing.T) {
	lights := revealLights()
	e := newReveal(t, map[string]any{
		"axis": "x", "direction": "forward", "speed": 0.1, // one sweep per 10 s
		"width": 0.05, "trail": 0.0, "hold": 0.0, "color": "#FFFFFF", "brightness": 1.0,
	})
	// At t=1s the head is at 0.1 — exactly the "big" light (x=0.1). Only it
	// may be lit; everything else must be off, proving the stagger.
	out := renderAt(e, 1.0, lights)
	if len(out) != 1 {
		t.Fatalf("expected exactly 1 lit light at head position, got %d (%v)", len(out), out)
	}
	if _, ok := out["big"]; !ok {
		t.Fatalf("expected 'big' lit at t=1s, got %v", out)
	}
	// Half a sweep later the head is at 0.6 — the "play" light.
	out = renderAt(e, 6.0, lights)
	if len(out) != 1 {
		t.Fatalf("expected exactly 1 lit light mid-sweep, got %d", len(out))
	}
	if _, ok := out["play"]; !ok {
		t.Fatalf("expected 'play' lit at t=6s, got %v", out)
	}
}

func TestRevealReverseAndSizeAxis(t *testing.T) {
	lights := revealLights()
	// size axis: big=1.0 is the sweep END in forward direction, so reverse
	// must light it first. At t=0 the head (reversed) is at 1.0 → "big".
	e := newReveal(t, map[string]any{
		"axis": "size", "direction": "reverse", "speed": 0.1,
		"width": 0.05, "trail": 0.0, "hold": 0.0, "color": "#FFFFFF", "brightness": 1.0,
	})
	out := renderAt(e, 0.0, lights)
	if len(out) != 1 {
		t.Fatalf("expected 1 lit light, got %d (%v)", len(out), out)
	}
	if _, ok := out["big"]; !ok {
		t.Fatalf("reverse size sweep should light 'big' first, got %v", out)
	}
	// candle has the smallest size (0.2) → first in forward size order.
	eFwd := newReveal(t, map[string]any{
		"axis": "size", "direction": "forward", "speed": 0.1,
		"width": 0.05, "trail": 0.0, "hold": 0.0, "color": "#FFFFFF", "brightness": 1.0,
	})
	out = renderAt(eFwd, 0.2/0.1*1.0, lights) // head = frac(0.1*t) = 0.2 at t=2s
	if _, ok := out["candle"]; !ok {
		t.Fatalf("forward size sweep should light 'candle' at head=0.2, got %v", out)
	}
}

func TestRevealHold(t *testing.T) {
	lights := revealLights()
	e := newReveal(t, map[string]any{
		"axis": "x", "direction": "forward", "speed": 0.1,
		"width": 0.05, "trail": 0.0, "hold": 0.5, "color": "#FFFFFF", "brightness": 1.0,
	})
	// Head at 0.9 (t=9s): "big" (x=0.1) is long past — hold keeps it at 0.5.
	out := renderAt(e, 9.0, lights)
	c, ok := out["big"]
	if !ok {
		t.Fatalf("hold should keep 'big' lit, got %v", out)
	}
	if c.Peak() < 0.45 || c.Peak() > 0.55 {
		t.Fatalf("hold level: peak = %v, want ~0.5", c.Peak())
	}
	if _, ok := out["candle"]; !ok {
		t.Fatalf("head should be on 'candle' at t=9s, got %v", out)
	}
}

func TestRevealZAxis(t *testing.T) {
	if got := axisValue("z", Light{Z: 0.7}, 0, 1); got != 0.7 {
		t.Fatalf("axisValue z = %v, want 0.7", got)
	}
	if got := axisValue("size", Light{Size: 0.3}, 0, 1); got != 0.3 {
		t.Fatalf("axisValue size = %v, want 0.3", got)
	}
}

func TestRevealInCatalogAndCompiles(t *testing.T) {
	found := false
	for _, m := range Catalog().Effects {
		if m.Type == "reveal" {
			found = true
		}
	}
	if !found {
		t.Fatal("reveal not in catalog")
	}
	lights := revealLights()
	ids := make([]string, len(lights))
	for i, l := range lights {
		ids[i] = l.ID
	}
	doc := Document{
		Version: 1, Name: "reveal test", Lights: ids,
		Lanes: []LaneDoc{{
			ID: "r1", Name: "reveal", Source: NodeDoc{Type: "timer", Params: map[string]any{"bpm": 60}},
			Effect: NodeDoc{Type: "reveal", Params: map[string]any{"axis": "size", "direction": "reverse"}},
			Blend:  "replace",
		}},
	}
	if _, err := Compile(doc, lights); err != nil {
		t.Fatalf("compile with reveal lane: %v", err)
	}
}
