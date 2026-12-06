// fakebridge is a minimal fake Philips Hue bridge (CLIP v2 over HTTPS +
// SSE eventstream) for e2e-testing huemux without real hardware.
// Stdlib only. Run: go run ./scripts/fakebridge  — prints FAKEBRIDGE <host:port>.
// See tickets/HX-019 and HX-020 for the Playwright e2e recipe that uses it.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
)

type rid struct {
	RID   string `json:"rid"`
	RType string `json:"rtype"`
}

type metadata struct {
	Name      string `json:"name"`
	Archetype string `json:"archetype,omitempty"`
}

var (
	mu sync.Mutex

	lights = []map[string]any{
		{"id": "light-1", "owner": rid{"dev-1", "device"}, "metadata": metadata{Name: "Lamp left", Archetype: "ceiling_round"},
			"on": map[string]any{"on": true}, "dimming": map[string]any{"brightness": 80.0},
			"color":             map[string]any{"xy": map[string]any{"x": 0.4, "y": 0.4}},
			"color_temperature": map[string]any{"mirek": 300, "mirek_valid": true}},
		{"id": "light-2", "owner": rid{"dev-2", "device"}, "metadata": metadata{Name: "Lamp right", Archetype: "ceiling_round"},
			"on": map[string]any{"on": true}, "dimming": map[string]any{"brightness": 60.0},
			"color": map[string]any{"xy": map[string]any{"x": 0.5, "y": 0.3}}},
		{"id": "light-3", "owner": rid{"dev-3", "device"}, "metadata": metadata{Name: "Strip", Archetype: "tv_lightstrip"},
			"on": map[string]any{"on": false}, "dimming": map[string]any{"brightness": 100.0},
			"color": map[string]any{"xy": map[string]any{"x": 0.3, "y": 0.5}}},
		{"id": "light-4", "owner": rid{"dev-4", "device"}, "metadata": metadata{Name: "White bulb", Archetype: "spot"},
			"on": map[string]any{"on": true}, "dimming": map[string]any{"brightness": 50.0},
			"color_temperature": map[string]any{"mirek": 400, "mirek_valid": true}},
	}
	rooms = []map[string]any{
		{"id": "room-1", "metadata": metadata{Name: "Salon", Archetype: "living_room"},
			"children": []rid{{"dev-1", "device"}, {"dev-2", "device"}, {"dev-3", "device"}, {"dev-4", "device"}},
			"services": []rid{{"gl-1", "grouped_light"}}},
	}
	zones = []map[string]any{
		{"id": "zone-1", "metadata": metadata{Name: "All salon", Archetype: "zone"},
			"children": []rid{{"light-1", "light"}, {"light-2", "light"}, {"light-3", "light"}, {"light-4", "light"}},
			"services": []rid{{"gl-2", "grouped_light"}}},
	}
	devices = []map[string]any{
		{"id": "dev-1", "metadata": metadata{Name: "Lamp left"}},
		{"id": "dev-2", "metadata": metadata{Name: "Lamp right"}},
		{"id": "dev-3", "metadata": metadata{Name: "Strip"}},
		{"id": "dev-4", "metadata": metadata{Name: "White bulb"}},
	}
	scenes = []map[string]any{
		{"id": "scene-1", "metadata": metadata{Name: "Relax"}, "group": rid{"room-1", "room"},
			"palette": map[string]any{"color": []map[string]any{
				{"color": map[string]any{"xy": map[string]any{"x": 0.5, "y": 0.4}}},
				{"color": map[string]any{"xy": map[string]any{"x": 0.4, "y": 0.5}}}}},
			"speed": 0.5, "auto_dynamic": true, "status": map[string]any{"active": "inactive"}},
		{"id": "scene-2", "metadata": metadata{Name: "Energize"}, "group": rid{"room-1", "room"},
			"palette": map[string]any{"color": []map[string]any{
				{"color": map[string]any{"xy": map[string]any{"x": 0.3, "y": 0.3}}}}},
			"speed": 0.0, "auto_dynamic": false, "status": map[string]any{"active": "inactive"}},
	}
	grouped = map[string]map[string]any{
		"gl-1": {"id": "gl-1", "on": map[string]any{"on": true}, "dimming": map[string]any{"brightness": 70.0}},
		"gl-2": {"id": "gl-2", "on": map[string]any{"on": true}, "dimming": map[string]any{"brightness": 70.0}},
	}
	channels = []map[string]any{
		{"channel_id": 0, "position": map[string]any{"x": -0.8, "y": 0.0, "z": 0.3}, "members": []map[string]any{{"service": rid{"ent-1", "entertainment"}, "index": 0}}},
		{"channel_id": 1, "position": map[string]any{"x": 0.8, "y": 0.0, "z": 0.3}, "members": []map[string]any{{"service": rid{"ent-2", "entertainment"}, "index": 0}}},
		{"channel_id": 2, "position": map[string]any{"x": 0.0, "y": -0.9, "z": 0.0}, "members": []map[string]any{{"service": rid{"ent-3", "entertainment"}, "index": 0}}},
		{"channel_id": 3, "position": map[string]any{"x": 0.0, "y": 0.2, "z": 1.0}, "members": []map[string]any{{"service": rid{"ent-4", "entertainment"}, "index": 0}}},
	}
	entServices = map[string]map[string]any{
		"ent-1": {"id": "ent-1", "owner": rid{"dev-1", "device"}, "renderer_reference": rid{"light-1", "light"}},
		"ent-2": {"id": "ent-2", "owner": rid{"dev-2", "device"}, "renderer_reference": rid{"light-2", "light"}},
		"ent-3": {"id": "ent-3", "owner": rid{"dev-3", "device"}, "renderer_reference": rid{"light-3", "light"}},
		"ent-4": {"id": "ent-4", "owner": rid{"dev-4", "device"}, "renderer_reference": rid{"light-4", "light"}},
	}
	entCfg = map[string]any{
		"id": "area-1", "id_v1": "/api/xxx", "type": "entertainment_configuration",
		"metadata":           metadata{Name: "Salon TV", Archetype: "tv"},
		"configuration_type": "screen",
		"status":             "inactive",
		"stream_proxy":       map[string]any{"mode": "auto", "node": rid{"bridge-1", "bridge"}},
		"channels":           channels,
		"locations": map[string]any{"service_locations": []map[string]any{
			{"service": rid{"ent-1", "entertainment"}, "positions": []map[string]any{{"x": -0.8, "y": 0.0, "z": 0.3}}, "equalization_factor": 1.0},
			{"service": rid{"ent-2", "entertainment"}, "positions": []map[string]any{{"x": 0.8, "y": 0.0, "z": 0.3}}, "equalization_factor": 1.0},
			{"service": rid{"ent-3", "entertainment"}, "positions": []map[string]any{{"x": 0.0, "y": -0.9, "z": 0.0}}, "equalization_factor": 1.0},
			{"service": rid{"ent-4", "entertainment"}, "positions": []map[string]any{{"x": 0.0, "y": 0.2, "z": 1.0}}, "equalization_factor": 1.0},
		}},
	}

	subsMu sync.Mutex
	subs   = map[chan string]bool{}

	putsMu sync.Mutex
	puts   []string // log of PUT paths
)

func writeV2(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"errors": []any{}, "data": data})
}

func broadcast(event map[string]any) {
	payload, _ := json.Marshal([]map[string]any{event})
	subsMu.Lock()
	defer subsMu.Unlock()
	for ch := range subs {
		select {
		case ch <- "data: " + string(payload) + "\n\n":
		default:
		}
	}
}

func serveEventStream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	ch := make(chan string, 16)
	subsMu.Lock()
	subs[ch] = true
	subsMu.Unlock()
	defer func() { subsMu.Lock(); delete(subs, ch); subsMu.Unlock() }()
	if flusher != nil {
		flusher.Flush()
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			fmt.Fprint(w, msg)
			if flusher != nil {
				flusher.Flush()
			}
		}
	}
}

func applyLightPUT(id string, body map[string]any) {
	mu.Lock()
	defer mu.Unlock()
	for _, l := range lights {
		if l["id"] != id {
			continue
		}
		changed := map[string]any{"id": id, "type": "light", "owner": l["owner"]}
		if on, ok := body["on"].(map[string]any); ok {
			l["on"] = on
			changed["on"] = on
		}
		if d, ok := body["dimming"].(map[string]any); ok {
			l["dimming"] = d
			changed["dimming"] = d
		}
		if c, ok := body["color"].(map[string]any); ok {
			l["color"] = c
			changed["color"] = c
		}
		if ct, ok := body["color_temperature"].(map[string]any); ok {
			l["color_temperature"] = ct
			changed["color_temperature"] = ct
		}
		if _, ok := body["identify"]; ok {
			changed["identify"] = body["identify"]
		}
		broadcast(map[string]any{"creationtime": "2026-01-01T00:00:00Z", "id": "evt-1", "type": "update", "data": []any{changed}})
		return
	}
}

func handler(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	log.Printf("%s %s", r.Method, p)

	if p == "/eventstream/clip/v2" {
		serveEventStream(w, r)
		return
	}
	if p == "/api/0/config" && r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name": "FakeBridge", "modelid": "BSB002", "bridgeid": "001788fffe1234ab",
			"apiversion": "1.71.0", "swversion": "1.71.1", "starterkitid": "",
		})
		return
	}
	if p == "/api" && r.Method == http.MethodPost {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"success": map[string]any{"username": "fakeuser0123456789", "clientkey": "0123456789ABCDEF0123456789ABCDEF"}},
		})
		return
	}

	putsMu.Lock()
	if r.Method == http.MethodPut {
		puts = append(puts, p)
	}
	putsMu.Unlock()

	writeBody := func() {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch {
		case p == "/clip/v2/resource/light" && r.Method == http.MethodGet:
			mu.Lock()
			writeV2(w, lights)
			mu.Unlock()
		case p == "/clip/v2/resource/room" && r.Method == http.MethodGet:
			writeV2(w, rooms)
		case p == "/clip/v2/resource/zone" && r.Method == http.MethodGet:
			writeV2(w, zones)
		case p == "/clip/v2/resource/device" && r.Method == http.MethodGet:
			writeV2(w, devices)
		case p == "/clip/v2/resource/scene" && r.Method == http.MethodGet:
			writeV2(w, scenes)
		case p == "/clip/v2/resource/entertainment_configuration" && r.Method == http.MethodGet:
			writeV2(w, []any{entCfg})
		case strings.HasPrefix(p, "/clip/v2/resource/entertainment_configuration/") && r.Method == http.MethodGet:
			writeV2(w, []any{entCfg})
		case strings.HasPrefix(p, "/clip/v2/resource/entertainment_configuration/") && r.Method == http.MethodPut:
			entCfg["status"] = "active"
			writeV2(w, []any{})
		case strings.HasPrefix(p, "/clip/v2/resource/entertainment/") && r.Method == http.MethodGet:
			id := strings.TrimPrefix(p, "/clip/v2/resource/entertainment/")
			if s, ok := entServices[id]; ok {
				writeV2(w, []any{s})
			} else {
				http.NotFound(w, r)
			}
		case strings.HasPrefix(p, "/clip/v2/resource/grouped_light/") && r.Method == http.MethodGet:
			id := strings.TrimPrefix(p, "/clip/v2/resource/grouped_light/")
			mu.Lock()
			gl, ok := grouped[id]
			mu.Unlock()
			if !ok {
				http.NotFound(w, r)
				return
			}
			writeV2(w, []any{gl})
		case strings.HasPrefix(p, "/clip/v2/resource/grouped_light/") && r.Method == http.MethodPut:
			id := strings.TrimPrefix(p, "/clip/v2/resource/grouped_light/")
			mu.Lock()
			if gl, ok := grouped[id]; ok {
				if on, ok := body["on"].(map[string]any); ok {
					gl["on"] = on
				}
				if d, ok := body["dimming"].(map[string]any); ok {
					gl["dimming"] = d
				}
			}
			mu.Unlock()
			writeV2(w, []any{})
		case strings.HasPrefix(p, "/clip/v2/resource/light/") && r.Method == http.MethodPut:
			applyLightPUT(strings.TrimPrefix(p, "/clip/v2/resource/light/"), body)
			writeV2(w, []any{})
		case strings.HasPrefix(p, "/clip/v2/resource/light/") && r.Method == http.MethodGet:
			id := strings.TrimPrefix(p, "/clip/v2/resource/light/")
			mu.Lock()
			for _, l := range lights {
				if l["id"] == id {
					writeV2(w, []any{l})
					mu.Unlock()
					return
				}
			}
			mu.Unlock()
			http.NotFound(w, r)
		case strings.HasPrefix(p, "/clip/v2/resource/scene/") && r.Method == http.MethodPut:
			id := strings.TrimPrefix(p, "/clip/v2/resource/scene/")
			broadcast(map[string]any{"creationtime": "2026-01-01T00:00:00Z", "id": "evt-scene", "type": "update",
				"data": []any{map[string]any{"id": id, "type": "scene", "status": map[string]any{"active": "active"}}}})
			writeV2(w, []any{})
		default:
			log.Printf("  -> 404 (unimplemented)")
			http.NotFound(w, r)
		}
	}
	writeBody()
}

func main() {
	srv := httptest.NewTLSServer(http.HandlerFunc(handler))
	addr := srv.Listener.Addr().String()
	fmt.Printf("FAKEBRIDGE %s\n", addr)
	if f, err := os.Create("/var/home/catwars/.vibe/fakebridge.addr"); err == nil {
		fmt.Fprintf(f, "%s\n", addr)
		f.Close()
	}
	log.Println("fake bridge listening on", addr)
	select {}
}
