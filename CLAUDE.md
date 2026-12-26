# Vigor — zasady projektu

Wspólne zasady: `~/Developer/CLAUDE.md`. **Vigor** (nazwa robocza) — dziennik i pomocnik treningowy.
Repo: github.com/Oskarovsky/vigor (**publiczne**), gałąź główna **`main`**. Domena: https://vigor.slyk.pl.

## Status
MVP (etap 1): konta, dziennik treningów (ćwiczenia, serie, powtórzenia, kg, samopoczucie), plany
treningowe (dni → ćwiczenia, „Start" treningu z dnia planu), **plan z AI** (Gemini, na podstawie celu,
poziomu, wagi, wzrostu, wieku, dni/minut, miejsca, sprzętu, kontuzji), notatki (notatka / od trenera / cel,
przypinanie do dziennika), PWA (instalacja na iPhone/Android).
Historia i statystyki: trening ze „Start z planu" zapisuje wartości planu przy ćwiczeniu
(`workout_exercises.from_plan/planned_*`) → podgląd „plan vs wykonanie" (↑/✓/↓, pominięte z dnia planu
po `workouts.plan_day`), porównanie z poprzednim wykonaniem ćwiczenia, historia ćwiczenia (rekord, 1RM
Epleya, wykres), czas całego treningu i czas pracy, waga przed/po, kalorie (szacunek MET × waga × czas
albo wpisane ręcznie — `calories_auto`), `/stats`: 12 tygodni (treningi/czas/kcal/tonaż), miesiąc vs
ten sam okres miesiąca wcześniej, waga ciała, rodzaje treningów, top ćwiczeń.

Etap 1b: **tryb „Trenuję teraz"** (`/live/*`, `workouts.status='live'`, serie w `workout_sets`; podsumowanie
ćwiczenia = liczba serii + najcięższa seria, tonaż z serii w `workout_exercises.volume_kg`), **katalog
897 ćwiczeń** (`internal/catalog`, free-exercise-db — domena publiczna, polskie tłumaczenia przez Gemini:
`tools/catalog/`), zdjęcia start/koniec jako animacja (pliki poza binarką: `/opt/vigor/media/ex/<id>/{0,1}.jpg`,
`deploy/fetch-exercise-media.sh`), **baza miejsc** (`/places`: OpenStreetMap — Overpass + Nominatim, pamięć
obszarów `place_tiles` 30 dni, oceny 1–5 i opinie, dodawanie własnych miejsc; mapa Leaflet z `static/vendor`).
Konta bez e-maila tylko przez `vigor adduser <login> <hasło>` (na produkcji testowe `admin`/`admin` — **zwykłe
konto, nigdy z uprawnieniami admina**).

## Plan rozwoju
1. ✅ Dziennik, plany, notatki, plan z AI.
2. Trener ↔ podopieczni: zaproszenia, wgląd w treningi, układanie planów podopiecznym
   (ręcznie lub przez ten sam generator AI — `ai.Profile` opisuje dowolną osobę, nie tylko zalogowaną).
   Flaga `users.is_coach` już istnieje.
3. Społeczność: wiadomości, wpisy z osiągnięciami, nagrania do recenzji (uwaga na miejsce na VPS:
   limity rozmiaru/długości, kompresja, ewentualnie zewnętrzny magazyn).
4. Baza miejsc (siłownie, boiska, hale) z ocenami; oceny trenerów, ćwiczeń, planów.

## Stack
- Go + chi + SQLite (`modernc.org/sqlite`, bez CGO) + sqlx. Szablony i statyka `go:embed` w
  `internal/web/assets/`. Bez frameworka front — ręczny CSS, mobile-first. Moduł `github.com/Oskarovsky/vigor`.
- Sesja: podpisane ciasteczko HMAC; CSRF per użytkownik (ukryte pole `csrf` w każdym POST).
- AI: `internal/ai` — Gemini, nagłówek `X-goog-api-key`, klient wymusza IPv4 (prod bez IPv6), kilka
  modeli w budżecie 45 s (modele bywają przeciążone — 503). Limit: 1 generowanie naraz/os., 15/dobę.
  Odpowiedź w JSON wg schematu → zapis jako zwykły plan (`plans.source='ai'`), edytowalny.
- Port **127.0.0.1:8094** (8080 thebill, 8081 gowhere, 8088 radarowiec, 8089 jdg, 8090 dashboard,
  8092 lekoteka, 8093 egoai).

## PWA (iPhone + Android) — nie zepsuć
- Manifest `/manifest.json` (standalone, ikony PNG 192/512 + maskable), `apple-touch-icon.png` 180 px,
  meta `apple-mobile-web-app-*`, `viewport-fit=cover` + `env(safe-area-inset-*)`.
- Pola formularzy min. 16 px (inaczej iOS powiększa ekran), przyciski min. 44–46 px.
- Service worker `/sw.js` (`internal/web/pwa.go`): statyka z pamięci, strony zawsze z sieci (dane
  użytkownika nie są zapisywane na urządzeniu), bez sieci → `/offline`. **Po zmianie plików w
  `static/` podbij `swVersion`.**
- Ikony generowane skryptem (ciemne tło, limonkowe „V"); kolory: `--ink #0f1115`, `--lime #c8f542`.

## Schemat bazy
`CREATE TABLE IF NOT EXISTS` w `internal/db/db.go` + migracje: **nowa kolumna w istniejącej tabeli =
wpis w `columns` (ALTER TABLE ADD COLUMN przy starcie)**, nie tylko w `schema`. Test: `TestMigrateOldDatabase`.
Miejsca i opinie są wspólne (katalog), treningi/plany/notatki prywatne.

## Wykresy
Jedna seria na wykres, kolory marki (słupki szare, bieżący tydzień `--ink`, podświetlenie `--lime-d`),
dymki po najechaniu/stuknięciu (`data-tip` + `app.js`), pod wykresem „Pokaż tabelę". Bez bibliotek.

## Prywatność (WAŻNE)
Każdy odczyt/zmiana treningu, planu, notatki filtruje po `user_id` (`... WHERE id = ? AND user_id = ?`);
cudze = 404. Trening można podpiąć tylko pod własny plan (`planForUser`). Testy:
`TestOwnershipIsolation` (db) i `TestEndToEndJournal` (web). Przy etapie 2 (trener) dostęp do cudzych
danych tylko przez jawną relację trener–podopieczny.

## Komendy
- Lokalnie: `./deploy/fetch-exercise-media.sh` (zdjęcia do `./data/media`), potem
  `VIGOR_SECURE_COOKIE=0 go run ./cmd/vigor` → http://127.0.0.1:8094
  (bez `VIGOR_GEMINI_KEY` generator AI wyłączony; bez sekretu sesji i z `SECURE_COOKIE=1` start odmawia).
- Testy: `go build ./... && go vet ./... && go test ./...` (CI robi to samo + gofmt).

## Wdrożenie
commit → gałąź → PR → zielone CI → scalenie do `main` (na słowo użytkownika) → wdrożenie z `main`:
```bash
./deploy/deploy-to-vps.sh
```
Skrypt: testy, build, przy pierwszym razie użytkownik `vigor`, `/opt/vigor/vigor.env` (losowy
`VIGOR_SESSION_SECRET`, `VIGOR_GEMINI_KEY` dopisywany z sejfu `slyk-sekrety/slyk.env` — ten sam klucz co
`GOWHERE_GEMINI_KEY`), kopia `vigor.bak`, systemd, nginx, certyfikat (certbot certonly), test `/healthz`.
Po wdrożeniu: zaloguj się, dodaj trening, wygeneruj plan z AI.

## Serwer
VPS slyk 91.205.75.145 (`ssh -i ~/.ssh/id_ed25519 root@91.205.75.145`). Usługa `vigor.service`
(User=vigor), `/opt/vigor` (binarka, `vigor.env`, baza `data/vigor.db`), nginx `nginx-vigor.slyk.pl`.
