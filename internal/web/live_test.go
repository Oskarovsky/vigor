package web

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/Oskarovsky/vigor/internal/auth"
	"github.com/Oskarovsky/vigor/internal/db"
)

func TestLiveWorkoutFlow(t *testing.T) {
	ts, _ := newServer(t)
	a := newClient(t, ts)
	a.register("live@x.pl")

	// Start „Zaczynam teraz".
	_, body, lpath := a.post("/live/start", url.Values{}, "/start")
	if !strings.HasPrefix(lpath, "/live/") || !strings.Contains(body, "Jakie ćwiczenie robisz?") {
		t.Fatalf("start: %s", lpath)
	}
	// Ponowny start wraca do trwającego treningu.
	if _, _, again := a.post("/live/start", url.Values{}, "/profile"); again != lpath {
		t.Errorf("drugi trening zamiast powrotu: %s vs %s", again, lpath)
	}
	// Dziennik pokazuje baner „Trening trwa".
	if _, j := a.get("/"); !strings.Contains(j, "Trening trwa") {
		t.Error("brak banera trwającego treningu")
	}

	// Ćwiczenie z katalogu po id.
	_, body, _ = a.post(lpath+"/exercise", url.Values{"catalog_id": {"Barbell_Squat"}}, lpath)
	exID := regexpFind(t, body, `name="exercise_id" value="(\d+)"`)
	for _, set := range [][2]string{{"5", "80"}, {"5", "82,5"}, {"3", "85"}} {
		a.post(lpath+"/set", url.Values{"exercise_id": {exID}, "reps": {set[0]}, "kg": {set[1]}}, lpath)
	}
	_, body = a.get(lpath)
	if !strings.Contains(body, "5 × 80 kg, 5 × 82,5 kg, 3 × 85 kg") || !strings.Contains(body, "Przerwa") {
		t.Fatalf("serie na ekranie:\n%s", body)
	}
	// Fragment dla JS (X-Live) zamiast przekierowania.
	req, _ := http.NewRequest("POST", ts.URL+lpath+"/set", strings.NewReader(url.Values{
		"exercise_id": {exID}, "reps": {"8"}, "kg": {"60"}, "csrf": {regexpFind(t, body, `name="csrf" value="([^"]+)"`)}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Live", "1")
	res, err := a.c.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("X-Live: %v %v", err, res.StatusCode)
	}
	res.Body.Close()
	// Usunięcie ostatniej serii.
	_, body = a.get(lpath)
	setIDs := regexpAll(body, `name="set_id" value="(\d+)"`)
	a.post(lpath+"/set/delete", url.Values{"set_id": {setIDs[len(setIDs)-1]}, "exercise_id": {exID}}, lpath)

	// Drugi użytkownik nie może dopisać serii do cudzego treningu.
	b := newClient(t, ts)
	b.register("obcy@x.pl")
	if code, _, _ := b.post(lpath+"/set", url.Values{"exercise_id": {exID}, "reps": {"1"}, "kg": {"1"}}, "/profile"); code != http.StatusNotFound {
		t.Errorf("cudzy trening: %d", code)
	}
	if code, _ := b.get(lpath); code != http.StatusNotFound {
		t.Errorf("podgląd cudzego treningu na żywo: %d", code)
	}

	// Trwający trening nie liczy się do statystyk.
	if _, st := a.get("/stats"); !strings.Contains(st, "Razem 0 treningów") {
		t.Error("trening w toku liczony w statystykach")
	}

	// Koniec treningu.
	_, fin := a.get(lpath + "/finish")
	if !strings.Contains(fin, "Dobra robota") {
		t.Fatal("ekran końca")
	}
	_, body, wpath := a.post(lpath+"/finish", url.Values{"title": {"Nogi na żywo"}, "kind": {"sila"},
		"duration_min": {"55"}, "feeling": {"5"}, "date": {"2026-12-26"}}, lpath+"/finish")
	if !strings.HasPrefix(wpath, "/workouts/") || !strings.Contains(body, "serie: 5 × 80 kg, 5 × 82,5 kg, 3 × 85 kg") ||
		!strings.Contains(body, "jak to robić") {
		t.Fatalf("po zakończeniu %s:\n%s", wpath, body)
	}
	if _, j := a.get("/"); strings.Contains(j, "Trening trwa") || !strings.Contains(j, "Nogi na żywo") {
		t.Error("dziennik po zakończeniu")
	}
	// Edycja zakończonego treningu bez zmian zachowuje serie.
	_, form := a.get(wpath + "/edit")
	if !strings.Contains(form, `name="ex_detail" value="5x80;5x82.5;3x85"`) {
		t.Fatal("formularz edycji bez serii")
	}
	_, body, _ = a.post(wpath, url.Values{"kind": {"sila"}, "date": {"2026-12-26"}, "title": {"Nogi na żywo"},
		"ex_name": {"Przysiad ze sztangą"}, "ex_sets": {"3"}, "ex_reps": {"3"}, "ex_weight": {"85"}, "ex_note": {""},
		"ex_from_plan": {"0"}, "ex_psets": {"0"}, "ex_preps": {"0"}, "ex_pweight": {"0"}, "ex_catalog": {"Barbell_Squat"},
		"ex_detail": {"5x80;5x82.5;3x85"}}, wpath+"/edit")
	if !strings.Contains(body, "serie: 5 × 80 kg") {
		t.Error("edycja zgubiła serie")
	}
	if !strings.Contains(body, "1 t") { // tonaż z serii: 400+412,5+255 = 1067,5 kg
		t.Error("tonaż z serii")
	}
}

func TestLiveFromPlan(t *testing.T) {
	ts, _ := newServer(t)
	a := newClient(t, ts)
	a.register("plan-live@x.pl")
	_, _, ppath := a.post("/plans", url.Values{"title": {"FBW"}, "it_day": {"A", "A"}, "it_exercise": {"Pompki", "Przysiad"},
		"it_sets": {"3", "4"}, "it_reps": {"12", "8"}, "it_weight": {"", "60"}, "it_note": {"", ""}}, "/plans/new")
	pid := strings.TrimPrefix(ppath, "/plans/")
	_, body, _ := a.post("/live/start", url.Values{"plan": {pid}, "day": {"A"}}, "/start")
	if !strings.Contains(body, "FBW — A") || !strings.Contains(body, "plan: 4 × 8 · 60 kg") {
		t.Fatalf("trening z planu:\n%s", body)
	}
	// Podpowiedź serii z planu: 8 powtórzeń, 60 kg.
	if !strings.Contains(body, `value="8"`) || !strings.Contains(body, `value="60"`) {
		t.Error("brak podpowiedzi z planu")
	}
}

func TestLoginWithoutEmail(t *testing.T) {
	ts, srv := newServerWith(t)
	hash, _ := auth.HashPassword("admin")
	if _, err := db.CreateUser(srv.d, "admin", hash, ""); err != nil {
		t.Fatal(err)
	}
	a := newClient(t, ts)
	code, body, path := a.post("/login", url.Values{"email": {"admin"}, "password": {"admin"}}, "")
	if code != 200 || path != "/" || !strings.Contains(body, "Zaczynam trening") {
		t.Fatalf("logowanie admin/admin: %d %s", code, path)
	}
	// Rejestracja przez formularz nadal wymaga e-maila i hasła min. 8 znaków.
	c := newClient(t, ts)
	if _, _, p := c.post("/register", url.Values{"email": {"admin2"}, "password": {"admin"}}, ""); p != "/register" {
		t.Errorf("rejestracja bez e-maila przeszła: %s", p)
	}
}

// ---------- Miejsca ----------

type fakePlaces struct{ calls int }

func (f *fakePlaces) Fetch(_ context.Context, lat, lon, km float64) ([]db.Place, error) {
	f.calls++
	return []db.Place{
		{OSMKey: sql.NullString{String: "node/1", Valid: true}, Name: "Siłownia Testowa", Kind: "silownia", Lat: lat + 0.001, Lon: lon},
		{OSMKey: sql.NullString{String: "way/2", Valid: true}, Kind: "boisko", Sport: "soccer", Lat: lat - 0.002, Lon: lon},
		{OSMKey: sql.NullString{String: "node/3", Valid: true}, Name: "Za daleko", Kind: "basen", Lat: lat + 1, Lon: lon},
	}, nil
}

func (f *fakePlaces) Geocode(_ context.Context, q string) (float64, float64, string, error) {
	return 51.1, 17.03, "Wrocław", nil
}

func TestPlacesAndReviews(t *testing.T) {
	ts, srv := newServerWith(t)
	fp := &fakePlaces{}
	srv.places = fp
	a := newClient(t, ts)
	a.register("miejsca@x.pl")

	_, body := a.get("/places?q=Wroc%C5%82aw")
	if !strings.Contains(body, "Siłownia Testowa") || !strings.Contains(body, "Boisko (piłka nożna)") || strings.Contains(body, "Za daleko") {
		t.Fatalf("lista miejsc:\n%s", body)
	}
	// Drugie wyszukiwanie w tej okolicy nie pyta OSM ponownie.
	a.get("/places?lat=51.1&lon=17.03")
	if fp.calls != 1 {
		t.Errorf("pobrań z OSM: %d, chcę 1 (pamięć obszarów)", fp.calls)
	}
	pid := regexpFind(t, body, `href="/places/(\d+)"`)
	a.post("/places/"+pid+"/review", url.Values{"rating": {"5"}, "body": {"Świetny sprzęt"}}, "/places/"+pid)
	b := newClient(t, ts)
	b.register("drugi@x.pl")
	b.post("/places/"+pid+"/review", url.Values{"rating": {"3"}}, "/places/"+pid)
	_, body = b.get("/places/" + pid)
	if !strings.Contains(body, "4.0") || !strings.Contains(body, "Świetny sprzęt") || !strings.Contains(body, "2 opinii") {
		t.Errorf("średnia i opinie:\n%s", body)
	}
	// Dodanie własnego miejsca.
	_, body, path := a.post("/places", url.Values{"name": {"Drążki w parku"}, "kind": {"plener"}, "lat": {"51.11"}, "lon": {"17.04"}}, "/places/new")
	if !strings.HasPrefix(path, "/places/") || !strings.Contains(body, "Drążki w parku") {
		t.Errorf("nowe miejsce: %s", path)
	}
}

func TestExerciseCatalogPages(t *testing.T) {
	ts, _ := newServer(t)
	a := newClient(t, ts)
	a.register("kat@x.pl")
	_, body := a.get("/exercises?q=przysiad")
	if !strings.Contains(body, "Przysiad ze sztangą") {
		t.Fatal("katalog: brak przysiadu")
	}
	_, body = a.get("/exercises/Barbell_Squat")
	if !strings.Contains(body, "Jak wykonać") || !strings.Contains(body, "/media/ex/Barbell_Squat/1.jpg") {
		t.Fatal("strona ćwiczenia")
	}
	_, body = a.get("/api/exercises?q=pompki")
	if !strings.Contains(body, `"name"`) {
		t.Fatal("API podpowiedzi")
	}
	for _, p := range []string{"/media/ex/../../etc/passwd", "/media/ex/Nie_Ma/0.jpg", "/media/ex/Barbell_Squat/2.jpg"} {
		if code, _ := a.get(p); code != http.StatusNotFound {
			t.Errorf("%s → %d", p, code)
		}
	}
}
