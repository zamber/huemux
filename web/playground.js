// Playground — positional reveal walk (ticket HX-019, plan 06, revised).
//
// The page configures the server-side reveal walk (/api/reveal) and previews
// the turn-on order on a room map. It does NOT write into the mux document:
// the walk is applied by the server when a room is toggled from the Lights
// tab (room_toggle), walking the room setting over all lights in the room.
(function () {
  'use strict';

  var LS_KEY = 'huemux.playground';
  var ROOM = (function () { try { return localStorage.getItem(LS_KEY + '.room') || 'Salon'; } catch (_) { return 'Salon'; } })();

  var state = {
    view: null,      // last GET /api/reveal view
    room: ROOM,
    saveTimer: null,
    lastSent: null,  // last settings JSON we PUT — don't stomp controls with our own echo
  };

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
    toastTimer = setTimeout(function () { el.className = ''; }, 2200);
  }

  // --- controls <-> settings ---------------------------------------------

  function settingsFromUI() {
    return {
      enabled: $('pg-enable').checked,
      axis: $('pg-axis').value,
      direction: $('pg-direction').value,
      stagger_ms: Number($('pg-stagger').value),
      step: Number($('pg-step').value),
      brightness: Number($('pg-brightness').value),
      color: $('pg-usecolor').checked ? $('pg-color').value : '',
    };
  }

  function uiFromSettings(s) {
    $('pg-enable').checked = !!s.enabled;
    $('pg-axis').value = s.axis || 'size';
    $('pg-direction').value = s.direction === 'reverse' ? 'reverse' : 'forward';
    $('pg-stagger').value = String(s.stagger_ms == null ? 250 : s.stagger_ms);
    $('pg-step').value = String(s.step == null ? 1 : s.step);
    $('pg-brightness').value = String(s.brightness == null ? 100 : Math.round(s.brightness));
    $('pg-usecolor').checked = !!s.color;
    if (s.color) $('pg-color').value = s.color;
    syncOutputs();
  }

  function syncOutputs() {
    $('pg-stagger-out').textContent = $('pg-stagger').value + ' ms';
    $('pg-step-out').textContent = $('pg-step').value;
    $('pg-brightness-out').textContent = $('pg-brightness').value + '%';
  }

  function saveSettings() {
    clearTimeout(state.saveTimer);
    state.saveTimer = setTimeout(function () {
      var body = JSON.stringify(settingsFromUI());
      state.lastSent = body;
      api('/api/reveal', { method: 'PUT', body: body })
        .then(function () {
          $('save-state').textContent = HueMuxI18n.t('playground.saved');
          setTimeout(function () { $('save-state').textContent = ''; }, 1500);
          refresh();
        })
        .catch(function (e) { toast(e.message, true); });
    }, 250);
  }

  // --- room map ------------------------------------------------------------

  var SVGNS = 'http://www.w3.org/2000/svg';

  function heatColor(rank, n) {
    var t = n <= 1 ? 0 : (rank - 1) / (n - 1);
    return 'hsl(' + Math.round(30 + 180 * t) + ' 90% 60%)'; // first = orange, last = blue
  }

  function renderRoom() {
    var svg = $('room');
    while (svg.firstChild) svg.removeChild(svg.firstChild);
    var lights = (state.view && state.view.lights) || [];
    lights.forEach(function (l) {
      var x = (l.x === undefined ? 0.5 : l.x) * 100;
      var y = (l.y === undefined ? 0.5 : l.y) * 100;
      var r = 2.6 + (l.size === undefined ? 1 : l.size) * 3.4;
      var g = document.createElementNS(SVGNS, 'g');
      var c = document.createElementNS(SVGNS, 'circle');
      c.setAttribute('cx', x); c.setAttribute('cy', y); c.setAttribute('r', r);
      c.setAttribute('class', 'lamp');
      if (l.on) {
        // live state: warm fill scaled by brightness
        var b = Math.max(0.15, Math.min(1, (l.brightness || 0) / 100));
        c.setAttribute('fill', 'hsl(35 95% ' + Math.round(35 + 25 * b) + '%)');
        c.setAttribute('opacity', '1');
      } else {
        c.setAttribute('fill', heatColor(l.rank, lights.length));
        c.setAttribute('opacity', '0.85');
      }
      var title = document.createElementNS(SVGNS, 'title');
      title.textContent = (l.name || l.id) + ' — #' + l.rank + ' of ' + lights.length +
        ' — x ' + (l.x || 0).toFixed(2) + ' y ' + (l.y || 0).toFixed(2) + ' z ' + (l.z || 0).toFixed(2) +
        (l.on ? ' — ON ' + Math.round(l.brightness) + '%' : ' — off');
      c.appendChild(title);
      g.appendChild(c);
      var t = document.createElementNS(SVGNS, 'text');
      t.setAttribute('x', x); t.setAttribute('y', y);
      t.setAttribute('class', 'rank');
      t.textContent = String(l.rank);
      g.appendChild(t);
      svg.appendChild(g);
    });
  }

  function renderStatus() {
    var st = $('status-text'), dot = $('status-dot');
    var v = state.view;
    if (!v) {
      var s = (typeof HueMuxI18n !== 'undefined') ? HueMuxI18n.t('app.loading') : '';
      st.textContent = (s && s !== 'app.loading') ? s : '…';
      return;
    }

    if (v.walking) {
      st.textContent = HueMuxI18n.t('playground.walking');
      dot.className = 'dot on';
    } else if (v.settings.enabled) {
      st.textContent = HueMuxI18n.t('playground.armed');
      dot.className = 'dot on';
    } else {
      st.textContent = HueMuxI18n.t('playground.disarmed');
      dot.className = 'dot';
    }
    $('btn-walk-on').disabled = false;
    $('btn-walk-on-2').disabled = false;
    $('btn-walk-off').disabled = false;
  }

  function renderError(err) {
    var el = $('error-line');
    if (err) {
      el.hidden = false;
      el.textContent = err;
    } else {
      el.hidden = true;
    }
  }

  function refresh() {
    return api('/api/reveal?room=' + encodeURIComponent(state.room)).then(function (v) {
      state.view = v;
      // Don't stomp a control the user is mid-edit on: only re-apply the
      // server settings when they differ from what we last sent (or on first load).
      var incoming = JSON.stringify(v.settings);
      if (!state.lastSent || state.lastSent !== incoming) {
        uiFromSettings(v.settings);
      }
      renderRoom();
      renderStatus();
      var fallback = v.area_source === 'fallback';
      renderHint(fallback ? HueMuxI18n.t('playground.noPositions') : null);
    }).catch(function (e) {
      renderError(e.message);
    });
  }

  function renderHint(msg) {
    var el = $('error-line');
    el.hidden = !msg;
    el.className = msg ? 'hint-line' : 'error';
    if (msg) el.textContent = msg;
  }

  function walk(on) {
    api('/api/reveal/walk', { method: 'POST', body: JSON.stringify({ room: state.room, on: on }) })
      .then(function () { refresh(); })
      .catch(function (e) { toast(e.message, true); });
  }

  var pollTimer = null;
  function startPolling() {
    stopPolling();
    pollTimer = setInterval(function () {
      if (document.hidden) return;
      refresh();
    }, 500);
  }
  function stopPolling() { if (pollTimer) clearInterval(pollTimer); pollTimer = null; }

  // --- boot -----------------------------------------------------------------

  function bind() {
    ['pg-enable', 'pg-axis', 'pg-direction', 'pg-stagger', 'pg-step',
     'pg-brightness', 'pg-color', 'pg-usecolor'].forEach(function (id) {
      $(id).addEventListener('input', function () { syncOutputs(); saveSettings(); });
      $(id).addEventListener('change', function () { syncOutputs(); saveSettings(); });
    });
    $('btn-walk-on').addEventListener('click', function () { walk(true); });
    $('btn-walk-on-2').addEventListener('click', function () { walk(true); });
    $('btn-walk-off').addEventListener('click', function () { walk(false); });
  }

  function loadRooms() {
    return api('/api/rooms').then(function (rooms) {
      var sel = $('pg-room');
      sel.innerHTML = '';
      (rooms || []).forEach(function (r) {
        var o = document.createElement('option');
        o.value = r.name; o.textContent = r.name;
        sel.appendChild(o);
      });
      sel.value = state.room;
    }).catch(function () {});
  }

  function boot() {
    bind();
    loadRooms().then(function () {
      $('pg-room').addEventListener('change', function () {
        state.room = $('pg-room').value;
        try { localStorage.setItem(LS_KEY + '.room', state.room); } catch (_) {}
        refresh();
      });
      refresh().then(function () { startPolling(); });
    });
    if (window.HueMuxI18n && HueMuxI18n.init) HueMuxI18n.applyTo(document);
    // i18n re-applies data-i18n attributes on language change, which stomps
    // the live status line — re-render it from state.
    document.addEventListener('huemux:langchange', function () { renderStatus(); });
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', boot);
  } else {
    boot();
  }
})();
