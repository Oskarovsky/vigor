package web

import "net/http"

// Wersja pamięci podręcznej service workera — podbij po zmianie plików w static/.
const swVersion = "vigor-v1"

func (s *Server) manifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	_, _ = w.Write([]byte(`{
  "id": "/",
  "name": "Vigor — dziennik treningowy",
  "short_name": "Vigor",
  "description": "Plany, treningi i notatki od trenera w jednym miejscu.",
  "lang": "pl",
  "start_url": "/?source=pwa",
  "scope": "/",
  "display": "standalone",
  "orientation": "portrait",
  "background_color": "#0f1115",
  "theme_color": "#0f1115",
  "categories": ["fitness", "health", "sports"],
  "icons": [
    { "src": "/static/icons/icon-192.png", "sizes": "192x192", "type": "image/png", "purpose": "any" },
    { "src": "/static/icons/icon-512.png", "sizes": "512x512", "type": "image/png", "purpose": "any" },
    { "src": "/static/icons/icon-maskable-512.png", "sizes": "512x512", "type": "image/png", "purpose": "maskable" }
  ],
  "shortcuts": [
    { "name": "Nowy trening", "url": "/workouts/new", "icons": [{ "src": "/static/icons/icon-192.png", "sizes": "192x192" }] },
    { "name": "Plany", "url": "/plans", "icons": [{ "src": "/static/icons/icon-192.png", "sizes": "192x192" }] }
  ]
}`))
}

// serviceWorker: statyka z pamięci (szybko i offline), strony zawsze z sieci —
// bez sieci pokazujemy ekran „Brak połączenia". Stron z danymi nie zapisujemy w pamięci
// urządzenia (prywatność przy wylogowaniu / wspólnym telefonie).
func (s *Server) serviceWorker(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(`
const CACHE = '` + swVersion + `';
const PRECACHE = ['/offline', '/static/css/app.css', '/static/js/app.js',
  '/static/icons/icon-192.png', '/static/icons/apple-touch-icon.png'];
self.addEventListener('install', e => {
  e.waitUntil(caches.open(CACHE).then(c => c.addAll(PRECACHE)).then(() => self.skipWaiting()));
});
self.addEventListener('activate', e => {
  e.waitUntil(caches.keys().then(keys => Promise.all(keys.filter(k => k !== CACHE).map(k => caches.delete(k))))
    .then(() => self.clients.claim()));
});
self.addEventListener('fetch', e => {
  const req = e.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  if (url.origin !== location.origin) return;
  if (req.mode === 'navigate') {
    e.respondWith(fetch(req).catch(() => caches.match('/offline')));
    return;
  }
  if (url.pathname.startsWith('/static/')) {
    e.respondWith(caches.match(req).then(hit => {
      const net = fetch(req).then(res => {
        if (res.ok) caches.open(CACHE).then(c => c.put(req, res.clone()));
        return res;
      }).catch(() => hit);
      return hit || net;
    }));
  }
});
`))
}

func (s *Server) offlinePage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "offline", page{Title: "Brak połączenia"})
}
