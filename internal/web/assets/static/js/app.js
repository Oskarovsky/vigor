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

  // Potwierdzenie usuwania.
  document.addEventListener('submit', function (e) {
    var f = e.target;
    if (f.dataset.confirm && !window.confirm(f.dataset.confirm)) { e.preventDefault(); return; }
    // Blokada podwójnego wysłania + komunikat dla długich operacji (AI).
    var btn = f.querySelector('button[type=submit][data-busy]');
    if (btn) { btn.disabled = true; btn.textContent = btn.dataset.busy; }
    f.dataset.submitting = '1';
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

  // Wylogowanie: czyścimy pamięć podręczną aplikacji na urządzeniu.
  var lo = q('form[data-logout]');
  if (lo && 'caches' in window) lo.addEventListener('submit', function () {
    caches.keys().then(function (ks) { ks.forEach(function (k) { caches.delete(k); }); });
  });
})();
