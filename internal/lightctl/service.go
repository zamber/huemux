// Package lightctl is the day-to-day Hue light-control feature — browsing
// rooms/lights, on/off/brightness/color, favorites, scenes. Deliberately
// separate from internal/engine, which has one specific job (own a DTLS
// screen-sync stream); conflating the two would make both harder to reason
// about for no benefit, since they share nothing except the underlying
// paired bridge.
package lightctl

import (
	"context"
	"sync"
	"time"

	"github.com/zamber/huemux/internal/config"
	"github.com/zamber/huemux/internal/hue"
)

// Light is the UI-facing shape of a light — flattened and enriched (room
// name, favorite flag) compared to hue.Light's raw CLIP v2 fields.
type Light struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	RoomID     string  `json:"room_id"`
	RoomName   string  `json:"room_name"`
	On         bool    `json:"on"`
	Brightness float64 `json:"brightness"` // 0-100; meaningless if !Dimmable
	Dimmable   bool    `json:"dimmable"`
	Colorable  bool    `json:"colorable"`
	X          float64 `json:"x"` // CIE xy chromaticity; meaningless if !Colorable
	Y          float64 `json:"y"`
	CTCapable  bool    `json:"ct_capable"`          // supports color temperature at all (color or white-ambiance)
	Mirek      int     `json:"mirek,omitempty"`     // current white point; meaningful only while the light is in CT mode
	Archetype  string  `json:"archetype,omitempty"` // the light's CLIP v2 archetype (ceiling_round, table_shade, ...), "" if absent
	ModelID    string  `json:"model_id,omitempty"`  // owning device's product model_id (LCE002 candle, LCT024 play, ...), "" if unknown
	Favorite   bool    `json:"favorite"`
}

// Room is a room or zone (both are CLIP v2 "grouped_light"-backed groups —
// see hue.Group) with its aggregate on/off/brightness state resolved.
// GroupedLightID (not Room.ID itself) is what room_toggle/room_brightness
// WS messages target — a room's own id names the group, its grouped_light
// service is the separate resource that actually accepts on/off/brightness.
type Room struct {
	ID             string  `json:"id"`
	GroupedLightID string  `json:"grouped_light_id"`
	Name           string  `json:"name"`
	On             bool    `json:"on"`
	Brightness     float64 `json:"brightness"`
	LightCount     int     `json:"light_count"`
	Archetype      string  `json:"archetype,omitempty"` // the room's CLIP v2 archetype (living_room, kitchen, ...), "" if absent
	Favorite       bool    `json:"favorite"`
}

// SceneSwatch is one color in a scene's preview palette.
type SceneSwatch struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Scene is the UI-facing shape of a scene, including swatches for a color
// preview and a dynamic-scene indicator — the two things lights-ui's own
// (unused) scene code never had.
type Scene struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	GroupID     string        `json:"group_id"`
	GroupName   string        `json:"group_name"`
	AutoDynamic bool          `json:"auto_dynamic"`
	Speed       float64       `json:"speed"`
	Swatches    []SceneSwatch `json:"swatches"`
}

// LightEvent is a translated eventstream delta, ready to push to the
// browser as-is. Pointer fields mean "this field changed"; nil means
// "unchanged, not present in this partial update."
type LightEvent struct {
	Type       string   `json:"type"` // "light" | "grouped_light"
	ID         string   `json:"id"`
	On         *bool    `json:"on,omitempty"`
	Brightness *float64 `json:"brightness,omitempty"`
	X          *float64 `json:"x,omitempty"`
	Y          *float64 `json:"y,omitempty"`
	Mirek      *int     `json:"mirek,omitempty"` // color-temperature change; only emitted when mirek_valid is true
}

// Service is the light-control feature's orchestrator: one per paired
// bridge, constructed alongside engine.Engine when pairing completes.
type Service struct {
	client    *hue.Client
	favorites *config.FavoritesStore

	mu            sync.RWMutex
	roomByDevice  map[string]hue.Group // device rid -> owning room
	modelByDevice map[string]string    // device rid -> product model_id
	groupByID     map[string]hue.Group // room/zone id -> group (for scene group-name lookup)

	// Entertainment-area channel positions, readable over plain CLIP REST
	// without selecting or streaming an area — this is what lets the reveal
	// walk use real geometry on a lights-only deployment (no engine).
	areaPosCache map[string]map[string]hue.Position // area id -> light rid -> position
	areaPosAt    time.Time
	svcLight     map[string]string // entertainment service rid -> light rid (refresh cache)

	// Cached listings for hot read paths (the playground polls /api/reveal).
	// The eventstream keeps state fresh between TTL expiries; the TTL only
	// bounds how stale a burst of polls can be.
	listLightsCache []Light
	listLightsAt    time.Time
	roomNameByGL    map[string]string // grouped_light rid -> room name
}

// New builds a Service for an already-paired bridge.
func New(bridge config.Bridge, favorites *config.FavoritesStore) *Service {
	return &Service{
		client:    hue.NewClient(bridge.BridgeIP, bridge.Username, bridge.CertSHA256),
		favorites: favorites,
	}
}

// refreshGroups re-fetches rooms and zones fresh from the bridge — cheap,
// small payloads — so light/scene listings always reflect the current
// layout rather than a snapshot from whenever the app started (matching
// ROADMAP's "fetch the configuration fresh when the picker opens" rule for
// the screen-sync half of this app).
func (s *Service) refreshGroups(ctx context.Context) error {
	rooms, err := s.client.ListRooms(ctx)
	if err != nil {
		return err
	}
	zones, err := s.client.ListZones(ctx)
	if err != nil {
		return err
	}

	byDevice := make(map[string]hue.Group, 32)
	byID := make(map[string]hue.Group, len(rooms)+len(zones))
	for _, r := range rooms {
		byID[r.ID] = r
		for _, child := range r.Children {
			byDevice[child.RID] = r
		}
	}
	for _, z := range zones {
		byID[z.ID] = z
	}

	// Model ids come from the device resources; a failure here only costs the
	// size-rank hint, not the room mapping, so it is best-effort.
	models := make(map[string]string, 32)
	if devices, err := s.client.ListDevices(ctx); err == nil {
		for _, d := range devices {
			models[d.ID] = d.ProductData.ModelID
		}
	}

	roomNameByGL := make(map[string]string, len(byID))
	for _, g := range byID {
		if gl := g.GroupedLightRID(); gl != "" {
			roomNameByGL[gl] = g.Metadata.Name
		}
	}

	s.mu.Lock()
	s.roomByDevice = byDevice
	s.modelByDevice = models
	s.groupByID = byID
	s.roomNameByGL = roomNameByGL
	s.mu.Unlock()
	return nil
}

// RoomNameByGroupedLight resolves a grouped_light rid to its room/zone name
// from the cached group map — no bridge round-trip (the WS read loop calls
// this per room message).
func (s *Service) RoomNameByGroupedLight(groupedLightRID string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.roomNameByGL[groupedLightRID]
}

// ListLightsCached is ListLights with a short TTL cache, for poll-driven UI
// (the reveal playground). Eventstream updates still flow through Subscribe;
// this only bounds redundant REST reads.
func (s *Service) ListLightsCached(ctx context.Context) ([]Light, error) {
	s.mu.RLock()
	cached := s.listLightsCache
	fresh := time.Since(s.listLightsAt) < 2*time.Second
	s.mu.RUnlock()
	if fresh && cached != nil {
		return cached, nil
	}
	list, err := s.ListLights(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.listLightsCache = list
	s.listLightsAt = time.Now()
	s.mu.Unlock()
	return list, nil
}

// ListLights fetches every light, enriched with room name and favorite flag.
func (s *Service) ListLights(ctx context.Context) ([]Light, error) {
	if err := s.refreshGroups(ctx); err != nil {
		return nil, err
	}
	raw, err := s.client.ListLights(ctx)
	if err != nil {
		return nil, err
	}
	favs := s.favorites.All()

	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Light, 0, len(raw))
	for _, l := range raw {
		room := s.roomByDevice[l.Owner.RID]
		_, fav := favs[l.ID]
		lt := Light{
			ID: l.ID, Name: l.Metadata.Name,
			RoomID: room.ID, RoomName: room.Metadata.Name,
			On: l.On.On, Favorite: fav,
			Archetype: l.Metadata.Archetype,
			ModelID:   s.modelByDevice[l.Owner.RID],
		}
		if l.Dimming != nil {
			lt.Dimmable = true
			lt.Brightness = l.Dimming.Brightness
		}
		if l.Color != nil {
			lt.Colorable = true
			lt.X, lt.Y = l.Color.XY.X, l.Color.XY.Y
		}
		// A light reporting either `color` or `color_temperature` supports
		// color temperature (every Hue color and white-ambiance bulb does).
		// `color_temperature` is only reported while CT is the active mode,
		// so preferring mirek when present reflects what the light is
		// actually doing.
		if l.Color != nil || l.ColorTemperature != nil {
			lt.CTCapable = true
		}
		if l.ColorTemperature != nil && l.ColorTemperature.MirekValid {
			lt.Mirek = l.ColorTemperature.Mirek
		}
		out = append(out, lt)
	}
	return out, nil
}

// ListRooms fetches every room with its aggregate state resolved.
func (s *Service) ListRooms(ctx context.Context) ([]Room, error) {
	rooms, err := s.client.ListRooms(ctx)
	if err != nil {
		return nil, err
	}
	favs := s.favorites.All()

	out := make([]Room, 0, len(rooms))
	for _, r := range rooms {
		room := Room{ID: r.ID, GroupedLightID: r.GroupedLightRID(), Name: r.Metadata.Name, LightCount: len(r.Children), Archetype: r.Metadata.Archetype}
		if gl, err := s.client.GetGroupedLight(ctx, r.GroupedLightRID()); err == nil {
			room.On = gl.On.On
			room.Brightness = gl.Dimming.Brightness
		}
		_, room.Favorite = favs["room:"+r.ID]
		out = append(out, room)
	}
	return out, nil
}

// Snapshot is the full light+room state fetched fresh from the bridge. It is
// what a client asks for (or the server pushes) when it may have missed the
// eventstream while it was away — the backgrounded-app resync, where the
// server cannot replay missed events (the bridge's eventstream has no
// history), so it reads the current truth from the REST API instead.
type Snapshot struct {
	Lights []Light `json:"lights"`
	Rooms  []Room  `json:"rooms"`
}

// Snapshot fetches the current light and room state. It goes straight to the
// bridge for every value, so a client that resynced here has the same truth
// as a fresh page load, independent of what the eventstream may have missed.
func (s *Service) Snapshot(ctx context.Context) (*Snapshot, error) {
	lights, err := s.ListLights(ctx)
	if err != nil {
		return nil, err
	}
	rooms, err := s.ListRooms(ctx)
	if err != nil {
		return nil, err
	}
	return &Snapshot{Lights: lights, Rooms: rooms}, nil
}

// ListScenes fetches every scene, with color-swatch previews and the
// dynamic-scene indicator.
func (s *Service) ListScenes(ctx context.Context) ([]Scene, error) {
	if err := s.refreshGroups(ctx); err != nil {
		return nil, err
	}
	raw, err := s.client.ListScenes(ctx)
	if err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Scene, 0, len(raw))
	for _, sc := range raw {
		group := s.groupByID[sc.Group.RID]
		swatches := make([]SceneSwatch, 0, len(sc.Palette.Color))
		for _, c := range sc.Palette.Color {
			swatches = append(swatches, SceneSwatch{X: c.Color.XY.X, Y: c.Color.XY.Y})
		}
		out = append(out, Scene{
			ID: sc.ID, Name: sc.Metadata.Name,
			GroupID: sc.Group.RID, GroupName: group.Metadata.Name,
			AutoDynamic: sc.AutoDynamic, Speed: sc.Speed,
			Swatches: swatches,
		})
	}
	return out, nil
}

// SetLightOn controls power state for one light.
func (s *Service) SetLightOn(ctx context.Context, rid string, on bool) error {
	return s.client.SetOn(ctx, rid, on)
}
func (s *Service) SetLightBrightness(ctx context.Context, rid string, pct float64) error {
	return s.client.SetBrightness(ctx, rid, pct)
}
func (s *Service) SetLightColorXY(ctx context.Context, rid string, x, y float64) error {
	return s.client.SetColorXY(ctx, rid, x, y)
}
func (s *Service) SetLightColorTemperature(ctx context.Context, rid string, mirek int) error {
	return s.client.SetColorTemperature(ctx, rid, mirek)
}

// SetRoomOn and SetRoomBrightness control every light in a room/zone at once.
func (s *Service) SetRoomOn(ctx context.Context, groupedLightRID string, on bool) error {
	return s.client.SetGroupedLightOn(ctx, groupedLightRID, on)
}
func (s *Service) SetRoomBrightness(ctx context.Context, groupedLightRID string, pct float64) error {
	return s.client.SetGroupedLightBrightness(ctx, groupedLightRID, pct)
}

// RecallScene activates a scene.
func (s *Service) RecallScene(ctx context.Context, sceneRID string) error {
	return s.client.RecallScene(ctx, sceneRID)
}

// Identify blinks a light — reused for the same click-to-confirm UX the
// screen-sync calibration view already has.
func (s *Service) Identify(ctx context.Context, lightRID string) error {
	return s.client.Identify(ctx, lightRID)
}

// ToggleFavorite flips a light or room's favorite state (callers prefix
// room ids with "room:", matching lights-ui's existing convention) and
// returns the new state.
func (s *Service) ToggleFavorite(id string) bool {
	return s.favorites.Toggle(id)
}

// Subscribe wraps the bridge eventstream, translating raw partial resource
// updates into UI-ready LightEvents and filtering out everything that
// isn't a light or grouped_light change (e.g. geofence/presence noise).
func (s *Service) Subscribe(ctx context.Context) <-chan LightEvent {
	out := make(chan LightEvent)
	go func() {
		defer close(out)
		for ev := range s.client.SubscribeEvents(ctx) {
			for _, d := range ev.Data {
				le, ok := translateUpdate(d)
				if !ok {
					continue
				}
				select {
				case out <- le:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out
}

func translateUpdate(d map[string]any) (LightEvent, bool) {
	typ, _ := d["type"].(string)
	id, _ := d["id"].(string)
	if id == "" || (typ != "light" && typ != "grouped_light") {
		return LightEvent{}, false
	}
	le := LightEvent{Type: typ, ID: id}
	if onRaw, ok := d["on"].(map[string]any); ok {
		if v, ok := onRaw["on"].(bool); ok {
			le.On = &v
		}
	}
	if dimRaw, ok := d["dimming"].(map[string]any); ok {
		if v, ok := dimRaw["brightness"].(float64); ok {
			le.Brightness = &v
		}
	}
	if colorRaw, ok := d["color"].(map[string]any); ok {
		if xyRaw, ok := colorRaw["xy"].(map[string]any); ok {
			if v, ok := xyRaw["x"].(float64); ok {
				le.X = &v
			}
			if v, ok := xyRaw["y"].(float64); ok {
				le.Y = &v
			}
		}
	}
	// Color-temperature deltas arrive only while the light is in CT mode. A
	// switch back to color mode often arrives as color_temperature with
	// mirek_valid:false — emitting that would clobber the frontend's mirek
	// with a stale value, so only valid mireks are forwarded. Eventstream
	// JSON numbers decode as float64.
	if ctRaw, ok := d["color_temperature"].(map[string]any); ok {
		if valid, _ := ctRaw["mirek_valid"].(bool); valid {
			if v, ok := ctRaw["mirek"].(float64); ok {
				m := int(v)
				le.Mirek = &m
			}
		}
	}
	return le, true
}

// areaPositionsTTL bounds how long entertainment-area channel positions are
// cached. The areas change only when the user reconfigures them in the Hue
// app, so a short TTL is plenty; there is no eventstream subscription here.
const areaPositionsTTL = 30 * time.Second

// AreaPositions returns every entertainment area's channel positions as
// area id -> light rid -> position, read over plain CLIP REST. No area is
// selected and nothing is streamed — the entertainment_configuration and
// entertainment resources are ordinary REST reads, so this works on a
// lights-only deployment with no engine.
func (s *Service) AreaPositions(ctx context.Context) (map[string]map[string]hue.Position, error) {
	s.mu.RLock()
	cached := s.areaPosCache
	fresh := time.Since(s.areaPosAt) < areaPositionsTTL
	s.mu.RUnlock()
	if fresh && cached != nil {
		return cached, nil
	}

	areas, err := s.client.ListEntertainmentConfigurations(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	svcLight := s.svcLight
	s.mu.RUnlock()
	if svcLight == nil {
		svcLight = map[string]string{}
	}
	out := make(map[string]map[string]hue.Position, len(areas))
	for _, a := range areas {
		pos := make(map[string]hue.Position, len(a.Channels))
		for _, ch := range a.Channels {
			for _, m := range ch.Members {
				lid, ok := svcLight[m.Service.RID]
				if !ok {
					var err error
					lid, err = s.client.ResolveLightForService(ctx, m.Service.RID)
					if err != nil || lid == "" {
						continue
					}
					svcLight[m.Service.RID] = lid
				}
				pos[lid] = ch.Position
			}
		}
		if len(pos) > 0 {
			out[a.ID] = pos
		}
	}
	s.mu.Lock()
	s.areaPosCache = out
	s.areaPosAt = time.Now()
	s.svcLight = svcLight
	s.mu.Unlock()
	return out, nil
}
