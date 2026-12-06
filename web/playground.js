// Playground — positional reveal lab (ticket HX-019, plan 06).
//
// The page never computes an effect itself: it edits a `reveal` lane in the
// mux document via /api/mux and shows what the server reports via
// /api/mux/state. The room map's order badges are computed here with the
// same axis math as the Go effect (internal/mux/effects.go axisValue), so
// dragging a slider shows instantly what turns on 1st…last.
(function () {
  'use strict';

  var REVEAL_LANE_ID = 'playground-reveal';
  var LS_KEY = 'huemux.playground';

  var state = {
    lights: [],
    doc: null,
    snapshot: null,
    ready: false,
    error: '',
    params: loadParams(),
  };

  function loadParams() {
    var d = {
      enabled: true, axis: 'size', direction: 'forward',
      speed: 0.25, width: 0.25, trail: 0.15, hold: 0,
      color: '#FFB35C', brightness: 0.9,
    };
    try {
      var raw = localStorage.getItem(LS_KEY);
      if (raw) {
        var p = JSON.parse(raw);
        Object.keys(d).forEach(function (k) { if (p[k] !== undefined) d[k] = p[k]; });
      }
    } catch (_) {}
    return d;
  }

  function saveParams() {
    try { localStorage.setItem(LS_KEY, JSON.stringify(state.params)); } catch (_) {}
  }

  function $(id) { return document.getElementById(id); }

  function authHeaders() {
    var h = { 'Content-Type': 'application/json' };
    try {
      var t = localStorage.getItem('huemux-auth-token');
      if (t) h['Authorization'] = 'Bearer ' + t;
    } catch (_) {}
    return h;
  }

  function api(path, opts) {
    opts = opts || {};
    opts.headers = authHeaders();
    return fetch(path, opts).then(function (r) {
      if (r.status === 204) return null;
      if (!r.ok) {
        return r.text().then(function (t) { throw new Error((t || 'HTTP ' + r.status).trim()); });
      }
      return r.json();
    });
  }

  var toastTimer = null;
  function toast(msg, isErr) {
    var el = $('toast');
    el.textContent = msg;
    el.className = 'show' + (isErr ? ' err' : '');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { el.className = ''; }, 2600);
  }

  // --- axis math, mirroring mux.axisValue ------------------------------

  function clamp01(v) { return v < 0 ? 0 : v > 1 ? 1 : v; }
  function frac(v) { return v - Math.floor(v); }

  function axisVal(axis, l, i, n) {
    switch (axis) {
      case 'x': return clamp01(l.x || 0);
      case 'y': return clamp01(l.y || 0);
      case 'z': return clamp01(l.z || 0);
      case 'size': return clamp01(l.size === undefined ? 1 : l.size);
      case 'radial': {
        var dx = (l.x || 0.5) - 0.5, dy = (l.y || 0.5) - 0.5;
        return clamp01(Math.hypot(dx, dy) * 2);
      }
      case 'angle': {
        var a = Math.atan2((l.y || 0.5) - 0.5, (l.x || 0.5) - 0.5) / (2 * Math.PI) + 0.5;
        return frac(a);
      }
      default:
        return n <= 1 ? 0 : i / (n - 1);
    }
  }

  // rankOf: 0-based turn-on order for a light, given current params.
  function orderMap() {
    var n = state.lights.length;
    var rows = state.lights.map(function (l, i) {
      return { id: l.id, t: axisVal(state.params.axis, l, i, n) };
    });
    rows.sort(function (a, b) { return a.t - b.t || (a.id < b.id ? -1 : 1); });
    if (state.params.direction === 'reverse') rows.reverse();
    var rank = {};
    rows.forEach(function (r, i) { rank[r.id] = i; });
    return rank;
  }

  // --- room map ---------------------------------------------------------

  var SVGNS = 'http://www.w3.org/2000/svg';

  function heatColor(rank, n) {
    // first to turn on = warm, last = cool
    var t = n <= 1 ? 0 : rank / (n - 1);
    var hue = 35 - 35 * t; // 35 (amber) → 0? keep warm→red ramp; use 210→30 for readability
    hue = 210 - 180 * t;   // first = blue-ish? no: first should pop warm. Use 30→210 inverted below.
    hue = 30 + 180 * t;    // first = 30 (orange), last = 210 (blue)
    return 'hsl(' + hue.toFixed(0) + ' 90% 60%)';
  }

  function renderRoom() {
    var svg = $('room');
    while (svg.firstChild) svg.removeChild(svg.firstChild);
    var rank = orderMap();
    var n = state.lights.length;
    var live = {};
    if (state.snapshot && state.snapshot.lights) {
      state.snapshot.lights.forEach(function (l) { live[l.id] = l; });
    }
    state.lights.forEach(function (l, i) {
      var x = (l.x === undefined ? 0.5 : l.x) * 100;
      var y = (l.y === undefined ? 0.5 : l.y) * 100;
      var r = 2.6 + (l.size === undefined ? 1 : l.size) * 3.4;
      var g = document.createElementNS(SVGNS, 'g');
      var zc = document.createElementNS(SVGNS, 'circle');
      zc.setAttribute('cx', x); zc.setAttribute('cy', y);
      zc.setAttribute('r', r + 2.2 + (l.z || 0) * 100 * 0.02);
      zc.setAttribute('class', 'lamp-z');
      g.appendChild(zc);
      var c = document.createElementNS(SVGNS, 'circle');
      c.setAttribute('cx', x); c.setAttribute('cy', y); c.setAttribute('r', r);
      c.setAttribute('class', 'lamp');
      var lv = live[l.id];
      if (lv && lv.on && lv.hex) {
        c.setAttribute('fill', lv.hex);
        c.setAttribute('opacity', 0.55 + 0.45 * (lv.brightness || 0));
      } else {
        c.setAttribute('fill', heatColor(rank[l.id], n));
        c.setAttribute('opacity', '0.85');
      }
      var title = document.createElementNS(SVGNS, 'title');
      title.textContent = (l.name || l.id) + ' — x ' + (l.x || 0).toFixed(2) +
        ' y ' + (l.y || 0).toFixed(2) + ' z ' + (l.z || 0).toFixed(2) +
        ' — turns on #' + ((rank[l.id] || 0) + 1) + ' of ' + n;
      c.appendChild(title);
      g.appendChild(c);
      var t = document.createElementNS(SVGNS, 'text');
      t.setAttribute('x', x); t.setAttribute('y', y);
      t.setAttribute('class', 'rank');
      t.textContent = String((rank[l.id] || 0) + 1);
      g.appendChild(t);
      svg.appendChild(g);
    });
  }

  // --- controls ---------------------------------------------------------

  function paramsFromUI() {
    var p = state.params;
    p.enabled = $('pg-enable').checked;
    p.axis = $('pg-axis').value;
    p.direction = $('pg-direction').value;
    p.speed = $('pg-speed').value / 100;
    p.width = $('pg-width').value / 100;
    p.trail = $('pg-trail').value / 100;
    p.hold = $('pg-hold').value / 100;
    p.color = $('pg-color').value;
    p.brightness = $('pg-brightness').value / 100;
    return p;
  }

  function uiFromParams() {
    var p = state.params;
    $('pg-enable').checked = p.enabled;
    $('pg-axis').value = p.axis;
    $('pg-direction').value = p.direction;
    $('pg-speed').value = Math.round(p.speed * 100);
    $('pg-width').value = Math.round(p.width * 100);
    $('pg-trail').value = Math.round(p.trail * 100);
    $('pg-hold').value = Math.round(p.hold * 100);
    $('pg-color').value = p.color;
    $('pg-brightness').value = Math.round(p.brightness * 100);
    syncOutputs();
  }

  function syncOutputs() {
    $('pg-speed-out').textContent = state.params.speed.toFixed(2) + '/s';
    $('pg-width-out').textContent = Math.round(state.params.width * 100) + '%';
    $('pg-trail-out').textContent = Math.round(state.params.trail * 100) + '%';
    $('pg-hold-out').textContent = Math.round(state.params.hold * 100) + '%';
    $('pg-brightness-out').textContent = Math.round(state.params.brightness * 100) + '%';
  }

  function onParamInput() {
    paramsFromUI();
    saveParams();
    syncOutputs();
    renderRoom();
  }

  function buildRevealLane() {
    var p = state.params;
    return {
      id: REVEAL_LANE_ID,
      name: 'Reveal',
      source: { type: 'constant', params: { value: 0 } },
      effect: {
        type: 'reveal',
        params: {
          color: p.color, axis: p.axis, direction: p.direction,
          speed: p.speed, width: p.width, trail: p.trail, hold: p.hold,
          brightness: p.brightness,
        },
      },
      blend: 'replace',
    };
  }

  function applyToMux() {
    if (!state.doc) return Promise.resolve();
    var doc = JSON.parse(JSON.stringify(state.doc));
    doc.lanes = (doc.lanes || []).filter(function (l) { return l.id !== REVEAL_LANE_ID; });
    if (state.params.enabled) doc.lanes.push(buildRevealLane());
    return api('/api/mux', { method: 'PUT', body: JSON.stringify({ doc: doc }) })
      .then(function () {
        state.doc = doc;
        toast(HueMuxI18n.t('playground.applied'));
      });
  }

  function setRunning(run) {
    var p = run ? '/api/mux/start' : '/api/mux/stop';
    return api(p, { method: 'POST' }).then(function () { renderStatus(); });
  }

  // --- status / polling ---------------------------------------------------

  function renderStatus() {
    var st = $('status-text'), dot = $('status-dot');
    var btn = $('btn-run');
    if (!state.ready) {
      st.textContent = HueMuxI18n.t('playground.notPaired');
      dot.className = 'dot err';
      btn.disabled = true;
      return;
    }
    var running = !!(state.snapshot && state.snapshot.running);
    st.textContent = running ? HueMuxI18n.t('playground.live') : HueMuxI18n.t('playground.previewOnly');
    dot.className = 'dot' + (state.error ? ' err' : running ? ' on' : '');
    btn.disabled = false;
    btn.textContent = running ? HueMuxI18n.t('playground.stop') : HueMuxI18n.t('playground.start');
  }

  function renderError() {
    var el = $('error-line');
    if (state.error) {
      el.hidden = false;
      el.textContent = state.error;
    } else {
      el.hidden = true;
    }
  }

  var pollTimer = null;
  function startPolling() {
    stopPolling();
    pollTimer = setInterval(function () {
      if (document.hidden) return;
      api('/api/mux/state').then(function (snap) {
        state.snapshot = snap;
        renderRoom();
        renderStatus();
      }).catch(function () {});
    }, 200);
  }
  function stopPolling() { if (pollTimer) clearInterval(pollTimer); pollTimer = null; }

  // --- boot ---------------------------------------------------------------

  function bind() {
    ['pg-enable', 'pg-axis', 'pg-direction', 'pg-speed', 'pg-width', 'pg-trail',
     'pg-hold', 'pg-color', 'pg-brightness'].forEach(function (id) {
      $(id).addEventListener('input', onParamInput);
      $(id).addEventListener('change', onParamInput);
    });
    $('btn-apply').addEventListener('click', function () {
      applyToMux().catch(function (e) { toast(e.message, true); });
    });
    $('btn-run').addEventListener('click', function () {
      var running = !!(state.snapshot && state.snapshot.running);
      setRunning(!running).catch(function (e) { toast(e.message, true); });
    });
    $('btn-off').addEventListener('click', function () {
      api('/api/mux/off', { method: 'POST' }).catch(function (e) { toast(e.message, true); });
    });
  }

  function boot() {
    bind();
    uiFromParams();
    api('/api/mux').then(function (data) {
      state.lights = data.lights || [];
      state.doc = data.doc || null;
      state.ready = !!data.ready;
      state.error = data.error || '';
      state.snapshot = data.status || null;
      if (!state.lights.some(function (l) { return l.has_position; })) {
        state.error = (state.error ? state.error + ' — ' : '') + HueMuxI18n.t('playground.noPositions');
      }
      renderRoom();
      renderStatus();
      renderError();
      startPolling();
    }).catch(function (e) {
      state.error = e.message;
      renderStatus();
      renderError();
      toast('Could not load mux: ' + e.message, true);
    });
    if (window.HueMuxI18n && HueMuxI18n.init) HueMuxI18n.applyTo(document);
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', boot);
  } else {
    boot();
  }
})();
