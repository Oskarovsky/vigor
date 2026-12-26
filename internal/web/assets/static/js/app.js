// Vigor: service worker (PWA), dynamiczne wiersze ćwiczeń, potwierdzenia, instalacja na telefonie.
(function () {
  if ('serviceWorker' in navigator) {
    window.addEventListener('load', function () { navigator.serviceWorker.register('/sw.js').catch(function () {}); });
  }

  // Dodawanie wiersza z <template>.
  document.addEventListener('click', function (e) {
    var add = e.target.closest('[data-add-row]');
    if (add) {
      var list = document.getElementById(add.dataset.addRow);
      var tpl = document.getElementById(add.dataset.tpl);
      if (!list || !tpl) return;
      var node = tpl.content.firstElementChild.cloneNode(true);
      // Plan: nowy wiersz dziedziczy nazwę dnia z ostatniego.
      if (add.hasAttribute('data-copy-day')) {
        var days = list.querySelectorAll('input[name="it_day"]');
        var last = days.length ? days[days.length - 1].value : '';
        var d = node.querySelector('input[name="it_day"]');
        if (d) d.value = last;
      }
      list.appendChild(node);
      var first = node.querySelector('input[name="ex_name"],input[name="it_exercise"]');
      if (first) first.focus();
      return;
    }
    var rm = e.target.closest('[data-remove-row]');
    if (rm) {
      var row = rm.closest('.ex-row');
      if (row) row.remove();
    }
  });

  // Potwierdzenie usuwania + formularze trybu „Trenuję teraz" bez przeładowania strony.
  document.addEventListener('submit', function (e) {
    var f = e.target;
    if (f.dataset.confirm && !window.confirm(f.dataset.confirm)) { e.preventDefault(); return; }
    if (f.hasAttribute('data-live') && window.fetch) {
      e.preventDefault();
      liveSubmit(f);
      return;
    }
    // Blokada podwójnego wysłania + komunikat dla długich operacji (AI).
    var btn = f.querySelector('button[type=submit][data-busy]');
    if (btn) { btn.disabled = true; btn.textContent = btn.dataset.busy; }
    f.dataset.submitting = '1';
  });

  var liveBusy = false;
  function liveSubmit(f) {
    if (liveBusy) return;
    liveBusy = true;
    var root = document.getElementById('live-root');
    f.querySelectorAll('button[type=submit]').forEach(function (b) { b.disabled = true; });
    fetch(f.action, { method: 'POST', body: new FormData(f), headers: { 'X-Live': '1' }, credentials: 'same-origin' })
      .then(function (res) {
        var go = res.headers.get('X-Live-Redirect');
        if (go) { location.href = go; return null; }
        if (!res.ok) throw new Error(res.status);
        return res.text();
      })
      .then(function (html) {
        if (html == null || !root) return;
        root.innerHTML = html;
        var open = root.querySelector('.lx.open');
        if (open && f.closest('.add-ex')) open.scrollIntoView({ behavior: 'smooth', block: 'start' });
        if (navigator.vibrate) navigator.vibrate(15);
        tickAll();
      })
      .catch(function () { f.removeAttribute('data-live'); f.submit(); })
      .finally(function () { liveBusy = false; });
  }

  // Przyciski − / + przy powtórzeniach i kilogramach.
  document.addEventListener('click', function (e) {
    var b = e.target.closest('[data-step]');
    if (b) {
      var inp = document.getElementById(b.dataset.for);
      if (!inp) return;
      var v = parseFloat(String(inp.value).replace(',', '.')) || 0;
      v = Math.max(0, Math.round((v + parseFloat(b.dataset.step)) * 100) / 100);
      inp.value = String(v).replace('.', ',');
      if (navigator.vibrate) navigator.vibrate(8);
      return;
    }
    var t = e.target.closest('[data-toggle-ex]');
    if (t) {
      var sec = t.closest('.lx');
      var was = sec.classList.contains('open');
      document.querySelectorAll('.lx.open').forEach(function (x) { x.classList.remove('open'); });
      if (!was) sec.classList.add('open');
    }
  });

  // Stoper treningu i licznik przerwy.
  function fmt(sec) {
    sec = Math.max(0, Math.floor(sec));
    var h = Math.floor(sec / 3600), m = Math.floor(sec % 3600 / 60), s = sec % 60;
    return (h ? h + ':' + (m < 10 ? '0' : '') : '') + m + ':' + (s < 10 ? '0' : '') + s;
  }
  function tickAll() {
    var now = Date.now() / 1000;
    document.querySelectorAll('[data-clock]').forEach(function (el) {
      var t = +el.dataset.clock; if (t) el.textContent = fmt(now - t);
    });
    document.querySelectorAll('[data-rest]').forEach(function (el) {
      var t = +el.dataset.rest, d = now - t;
      var b = el.querySelector('b'); if (b) b.textContent = fmt(d);
      el.classList.toggle('long', d > 180);
      if (d > 600) el.hidden = true;
    });
  }
  if (document.querySelector('[data-clock],[data-rest]') || document.getElementById('live-root')) {
    tickAll(); setInterval(tickAll, 1000);
  }

  // Wyszukiwarka ćwiczeń z katalogu (podpowiedzi podczas pisania).
  var pickTimer = null;
  function pickSearch(inp) {
    var form = inp.closest('form'), box = form.querySelector('.pick-results');
    form.querySelector('[name=catalog_id]').value = '';
    clearTimeout(pickTimer);
    pickTimer = setTimeout(function () {
      fetch('/api/exercises?limit=8&q=' + encodeURIComponent(inp.value), { credentials: 'same-origin' })
        .then(function (r) { return r.json(); })
        .then(function (list) {
          box.innerHTML = '';
          list.forEach(function (it) {
            var b = document.createElement('button');
            b.type = 'button'; b.className = 'pick';
            b.innerHTML = (it.img ? '<img src="' + it.img + '" alt="" loading="lazy">' : '<span class="ph">💪</span>') +
              '<span><b></b><small></small></span>';
            b.querySelector('b').textContent = it.name;
            b.querySelector('small').textContent = [it.muscle, it.equip].filter(Boolean).join(' · ');
            b.addEventListener('click', function () {
              form.querySelector('[name=catalog_id]').value = it.id;
              inp.value = it.name;
              box.hidden = true;
              if (form.hasAttribute('data-live')) liveSubmit(form); else form.submit();
            });
            box.appendChild(b);
          });
          box.hidden = list.length === 0;
        }).catch(function () {});
    }, 160);
  }
  document.addEventListener('input', function (e) { if (e.target.matches('[data-picker]')) pickSearch(e.target); });
  document.addEventListener('focusin', function (e) { if (e.target.matches('[data-picker]')) pickSearch(e.target); });

  // Animacja ćwiczenia: pozycja startowa ↔ końcowa.
  document.querySelectorAll('[data-motion]').forEach(function (m) {
    m.addEventListener('click', function (e) {
      var tg = e.target.closest('[data-motion-toggle]'), fr = e.target.closest('[data-motion-frame]');
      if (tg) {
        var paused = m.classList.toggle('paused');
        tg.textContent = paused ? '▶' : '⏸';
      } else if (fr) {
        m.classList.add('paused');
        m.classList.toggle('show-b', fr.dataset.motionFrame === '1');
        var t = m.querySelector('[data-motion-toggle]'); if (t) t.textContent = '▶';
      }
    });
  });

  // Ostrzeżenie przed utratą wpisanego treningu.
  document.querySelectorAll('form[data-dirty-guard]').forEach(function (f) {
    var dirty = false;
    f.addEventListener('input', function () { dirty = true; });
    window.addEventListener('beforeunload', function (e) {
      if (dirty && !f.dataset.submitting) { e.preventDefault(); e.returnValue = ''; }
    });
  });

  // Instalacja (Android/Chrome: natywny prompt; iOS: instrukcja).
  var standalone = window.matchMedia('(display-mode: standalone)').matches || window.navigator.standalone === true;
  var isIOS = /iphone|ipad|ipod/i.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
  var installBtn = document.querySelector('[data-install]');
  var deferred = null;
  function q(s) { return document.querySelector(s); }
  if (standalone) {
    if (q('[data-installed]')) q('[data-installed]').hidden = false;
    if (q('[data-howto-ios]')) q('[data-howto-ios]').hidden = true;
    if (q('[data-howto-android]')) q('[data-howto-android]').hidden = true;
  } else if (isIOS) {
    if (q('[data-howto-ios]')) q('[data-howto-ios]').hidden = false;
    if (q('[data-howto-android]')) q('[data-howto-android]').hidden = true;
  }
  window.addEventListener('beforeinstallprompt', function (e) {
    e.preventDefault();
    deferred = e;
    if (installBtn) installBtn.hidden = false;
  });
  if (installBtn) installBtn.addEventListener('click', function () {
    if (!deferred) return;
    deferred.prompt();
    deferred.userChoice.finally(function () { deferred = null; installBtn.hidden = true; });
  });

  // Przełącznik wykresów (Treningi / Czas / Kalorie / Tonaż).
  document.querySelectorAll('[data-seg]').forEach(function (seg) {
    seg.addEventListener('click', function (e) {
      var b = e.target.closest('button[data-show]');
      if (!b) return;
      seg.querySelectorAll('button').forEach(function (x) { x.classList.toggle('on', x === b); });
      seg.parentElement.querySelectorAll('[data-panel]').forEach(function (p) { p.hidden = p.dataset.panel !== b.dataset.show; });
    });
  });

  // Dymki na wykresach: najechanie (komputer) lub stuknięcie (telefon).
  var tip = null, tipOn = null;
  function hideTip() { if (tip) tip.remove(); tip = null; if (tipOn) tipOn.classList.remove('tip-on'); tipOn = null; }
  function showTip(el) {
    hideTip();
    tip = document.createElement('div');
    tip.className = 'tip';
    tip.textContent = el.dataset.tip;
    document.body.appendChild(tip);
    var r = el.getBoundingClientRect();
    var half = tip.offsetWidth / 2 + 8;
    var x = Math.min(Math.max(r.left + r.width / 2, half), window.innerWidth - half);
    var bar = el.querySelector('i');
    var top = bar ? r.bottom - bar.offsetHeight : r.top + 4;
    tip.style.left = x + 'px';
    tip.style.top = (top - 8) + 'px';
    tipOn = el; el.classList.add('tip-on');
  }
  document.addEventListener('mouseover', function (e) { var el = e.target.closest('[data-tip]'); if (el) showTip(el); });
  document.addEventListener('mouseout', function (e) { if (e.target.closest('[data-tip]')) hideTip(); });
  document.addEventListener('focusin', function (e) { var el = e.target.closest('[data-tip]'); if (el) showTip(el); });
  document.addEventListener('click', function (e) { var el = e.target.closest('[data-tip]'); if (el) showTip(el); else hideTip(); });
  window.addEventListener('scroll', hideTip, { passive: true });

  // Mapy miejsc (Leaflet, kafelki OpenStreetMap).
  function initMap() {
    var el = document.getElementById('map');
    if (!el || !window.L) return;
    var lat = parseFloat(el.dataset.lat), lon = parseFloat(el.dataset.lon);
    var has = !isNaN(lat) && !isNaN(lon) && (lat || lon);
    var map = L.map(el, { zoomControl: false, attributionControl: true }).setView(has ? [lat, lon] : [52.1, 19.4], has ? 14 : 6);
    L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', {
      maxZoom: 19, attribution: '© <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>'
    }).addTo(map);
    L.control.zoom({ position: 'bottomright' }).addTo(map);
    function pin(icon) { return L.divIcon({ className: 'pin', html: '<span>' + icon + '</span>', iconSize: [34, 34], iconAnchor: [17, 34] }); }
    if (el.dataset.single) {
      L.marker([lat, lon], { icon: pin(el.dataset.icon || '📍') }).addTo(map);
      map.setZoom(16);
      return;
    }
    if (el.dataset.pick) {
      var form = el.closest('form');
      var c = document.createElement('div'); c.className = 'center-pin'; c.textContent = '📍'; el.appendChild(c);
      function upd() { var p = map.getCenter(); form.lat.value = p.lat.toFixed(6); form.lon.value = p.lng.toFixed(6); }
      map.on('moveend', upd); upd();
      if (!has && navigator.geolocation) navigator.geolocation.getCurrentPosition(function (p) {
        map.setView([p.coords.latitude, p.coords.longitude], 17);
      });
      return;
    }
    var list = []; try { list = JSON.parse(el.dataset.places || '[]'); } catch (_) {}
    L.circleMarker([lat, lon], { radius: 7, color: '#fff', weight: 3, fillColor: '#0f1115', fillOpacity: 1 }).addTo(map);
    list.forEach(function (p) {
      var a = document.createElement('a');
      a.href = '/places/' + p.id; a.textContent = p.name + (p.rating ? ' · ★ ' + p.rating : '');
      L.marker([p.lat, p.lon], { icon: pin(p.icon) }).addTo(map).bindPopup(a);
    });
    if (list.length) {
      var b = L.latLngBounds(list.map(function (p) { return [p.lat, p.lon]; }));
      b.extend([lat, lon]); map.fitBounds(b, { padding: [30, 30], maxZoom: 15 });
    }
  }
  window.addEventListener('load', initMap);

  // „Blisko mnie": pozycja z telefonu → wyszukiwanie miejsc.
  var near = q('[data-near-me]');
  if (near) near.addEventListener('click', function () {
    if (!navigator.geolocation) { alert('Ta przeglądarka nie udostępnia lokalizacji. Wpisz miasto.'); return; }
    near.disabled = true; near.textContent = 'Szukam…';
    navigator.geolocation.getCurrentPosition(function (p) {
      var f = near.closest('form');
      f.lat.value = p.coords.latitude.toFixed(5); f.lon.value = p.coords.longitude.toFixed(5); f.q.value = '';
      f.submit();
    }, function () {
      near.disabled = false; near.textContent = '📍 Blisko mnie';
      alert('Nie udało się pobrać lokalizacji. Zezwól na nią w ustawieniach albo wpisz miasto.');
    }, { enableHighAccuracy: false, timeout: 10000, maximumAge: 300000 });
  });

  // Wylogowanie: czyścimy pamięć podręczną aplikacji na urządzeniu.
  var lo = q('form[data-logout]');
  if (lo && 'caches' in window) lo.addEventListener('submit', function () {
    caches.keys().then(function (ks) { ks.forEach(function (k) { caches.delete(k); }); });
  });
})();
