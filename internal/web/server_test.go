package web

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Oskarovsky/vigor/internal/ai"
	"github.com/Oskarovsky/vigor/internal/auth"
	"github.com/Oskarovsky/vigor/internal/db"
)

type fakePlanner struct{ got ai.Profile }

func (f *fakePlanner) Available() bool { return true }
func (f *fakePlanner) GeneratePlan(_ context.Context, p ai.Profile) (*ai.Plan, error) {
	f.got = p
	return &ai.Plan{Title: "Plan testowy AI", Goal: "masa", Description: "opis", Days: []ai.Day{
		{Label: "Dzień A", Exercises: []ai.Exercise{{Name: "Przysiad", Sets: 4, Reps: 8, WeightKg: 60}}},
		{Label: "Dzień B", Exercises: []ai.Exercise{{Name: "Wiosłowanie", Sets: 3, Reps: 10, WeightKg: 40}}},
	}}, nil
}

type client struct {
	t    *testing.T
	base string
	c    *http.Client
}

func newServer(t *testing.T) (*httptest.Server, *fakePlanner) {
	ts, srv := newServerWith(t)
	return ts, srv.ai.(*fakePlanner)
}

func newServerWith(t *testing.T) (*httptest.Server, *Server) {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	srv := New(d, auth.NewManager("test-secret", false), &fakePlanner{}).WithMedia(t.TempDir())
	srv.places = &fakePlaces{}
	ts := httptest.NewServer(srv.Routes())
	t.Cleanup(ts.Close)
	return ts, srv
}

func regexpFind(t *testing.T, s, re string) string {
	t.Helper()
	m := regexp.MustCompile(re).FindStringSubmatch(s)
	if m == nil {
		t.Fatalf("brak %q", re)
	}
	return m[1]
}

func regexpAll(s, re string) []string {
	var out []string
	for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

func newClient(t *testing.T, ts *httptest.Server) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: ts.URL, c: &http.Client{Jar: jar}}
}

func (c *client) get(path string) (int, string) {
	c.t.Helper()
	res, err := c.c.Get(c.base + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

var csrfRe = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

func (c *client) post(path string, form url.Values, csrfFrom string) (int, string, string) {
	c.t.Helper()
	if csrfFrom != "" {
		_, page := c.get(csrfFrom)
		if m := csrfRe.FindStringSubmatch(page); m != nil {
			form.Set("csrf", m[1])
		}
	}
	res, err := c.c.PostForm(c.base+path, form)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b), res.Request.URL.Path
}

func (c *client) register(email string) {
	c.t.Helper()
	code, _, path := c.post("/register", url.Values{"email": {email}, "password": {"tajnehaslo1"}, "name": {"Ola"}}, "")
	if code != 200 || path != "/" {
		c.t.Fatalf("rejestracja: %d %s", code, path)
	}
}

func TestEndToEndJournal(t *testing.T) {
	ts, fp := newServer(t)
	a := newClient(t, ts)

	if _, body := a.get("/"); !strings.Contains(body, "Zaloguj się") {
		t.Fatal("niezalogowany powinien widzieć logowanie")
	}
	a.register("ola@x.pl")

	// Trening z ćwiczeniami.
	code, body, wpath := a.post("/workouts", url.Values{
		"kind": {"sila"}, "title": {"Nogi"}, "date": {"2026-12-26"}, "duration_min": {"70"}, "feeling": {"5"},
		"ex_name": {"Przysiad", "", "Wykroki"}, "ex_sets": {"5", "", "3"}, "ex_reps": {"5", "", "12"},
		"ex_weight": {"82,5", "", ""}, "ex_note": {"", "", ""}, "notes": {"Dobra forma"},
	}, "/workouts/new")
	if code != 200 || !strings.Contains(body, "Przysiad") || !strings.Contains(body, "5 × 5 · 82,5 kg") || !strings.Contains(body, "Wykroki") {
		t.Fatalf("podgląd treningu: %d\n%s", code, body)
	}
	if _, body := a.get("/"); !strings.Contains(body, "Nogi") || !strings.Contains(body, "2 ćw.") {
		t.Fatal("dziennik nie pokazuje treningu")
	}

	// Plan z AI → plan z dniami → start treningu z dnia planu.
	code, body, ppath := a.post("/plans/ai", url.Values{"goal": {"masa"}, "level": {"sredni"}, "weight_kg": {"80"},
		"days": {"2"}, "minutes": {"60"}, "place": {"silownia"}}, "/plans/ai")
	if code != 200 || !strings.Contains(body, "Plan testowy AI") || !strings.Contains(body, "Dzień B") {
		t.Fatalf("plan AI: %d %s", code, ppath)
	}
	if fp.got.Goal != "masa" || fp.got.WeightKg != 80 || fp.got.Days != 2 {
		t.Errorf("profil do AI: %+v", fp.got)
	}
	if _, body := a.get("/plans/ai"); !strings.Contains(body, `value="80"`) {
		t.Error("formularz AI nie pamięta ostatniego profilu")
	}
	if _, body := a.get(ppath[:len(ppath)] + ""); !strings.Contains(body, "Wiosłowanie") {
		t.Error("plan nie zawiera ćwiczeń")
	}
	_, body = a.get("/workouts/new?plan=" + strings.TrimPrefix(ppath, "/plans/") + "&day=" + url.QueryEscape("Dzień A"))
	if !strings.Contains(body, `value="Przysiad"`) || strings.Contains(body, `value="Wiosłowanie"`) {
		t.Error("start z planu nie wpisuje ćwiczeń wybranego dnia")
	}

	// Notatka od trenera, przypięta → widoczna w dzienniku.
	a.post("/notes", url.Values{"kind": {"trener"}, "title": {"Łokcie bliżej"}, "body": {"przy wyciskaniu"}, "pinned": {"1"}}, "/notes/new")
	if _, body := a.get("/"); !strings.Contains(body, "Łokcie bliżej") {
		t.Error("przypięta notatka nie w dzienniku")
	}

	// Drugi użytkownik nie widzi niczego z powyższych.
	b := newClient(t, ts)
	b.register("ben@x.pl")
	for _, p := range []string{wpath, wpath + "/edit", ppath, ppath + "/edit"} {
		if code, _ := b.get(p); code != http.StatusNotFound {
			t.Errorf("B: %s → %d, chcę 404", p, code)
		}
	}
	if _, body := b.get("/"); strings.Contains(body, "Nogi") || strings.Contains(body, "Łokcie") {
		t.Error("B widzi dane A w dzienniku")
	}
	if code, _, _ := b.post(wpath+"/delete", url.Values{}, "/profile"); code != 200 {
		t.Errorf("usunięcie cudzego: %d", code)
	}
	if _, body := a.get(wpath); !strings.Contains(body, "Nogi") {
		t.Error("B usunął trening A")
	}
}

func TestCSRFRequired(t *testing.T) {
	ts, _ := newServer(t)
	a := newClient(t, ts)
	a.register("c@x.pl")
	code, _, _ := a.post("/workouts", url.Values{"title": {"bez tokenu"}}, "")
	if code != http.StatusForbidden {
		t.Fatalf("POST bez CSRF → %d, chcę 403", code)
	}
}

func TestPWAEndpoints(t *testing.T) {
	ts, _ := newServer(t)
	c := newClient(t, ts)
	for path, want := range map[string]string{
		"/manifest.json":                     `"display": "standalone"`,
		"/sw.js":                             "caches.open",
		"/offline":                           "Brak połączenia",
		"/static/icons/apple-touch-icon.png": "PNG",
		"/static/css/app.css":                "safe-area-inset-bottom",
	} {
		code, body := c.get(path)
		if code != 200 || !strings.Contains(body, want) {
			t.Errorf("%s → %d, brak %q", path, code, want)
		}
	}
}

func TestPlanVsActualAndStats(t *testing.T) {
	ts, _ := newServer(t)
	a := newClient(t, ts)
	a.register("p@x.pl")

	// Plan z dwoma ćwiczeniami w dniu A.
	_, _, ppath := a.post("/plans", url.Values{"title": {"Siła"},
		"it_day": {"Dzień A", "Dzień A"}, "it_exercise": {"Przysiad", "Wiosłowanie"},
		"it_sets": {"5", "3"}, "it_reps": {"5", "10"}, "it_weight": {"80", "50"}, "it_note": {"", ""}}, "/plans/new")
	pid := strings.TrimPrefix(ppath, "/plans/")

	// Wcześniejszy trening z przysiadem (do porównania „poprzednio").
	a.post("/workouts", url.Values{"kind": {"sila"}, "date": {"2026-12-01"}, "ex_name": {"przysiad"},
		"ex_sets": {"5"}, "ex_reps": {"5"}, "ex_weight": {"75"}, "ex_note": {""},
		"ex_from_plan": {"0"}, "ex_psets": {"0"}, "ex_preps": {"0"}, "ex_pweight": {"0"}}, "/workouts/new")

	// Formularz startu z planu ma ukryte wartości planu.
	_, form := a.get("/workouts/new?plan=" + pid + "&day=" + url.QueryEscape("Dzień A"))
	if !strings.Contains(form, `name="ex_from_plan" value="1"`) || !strings.Contains(form, `name="plan_day" value="Dzień A"`) {
		t.Fatal("start z planu bez danych planu")
	}

	// Wykonanie: przysiad ciężej niż plan, wiosłowanie pominięte; waga przed/po, kalorie auto.
	_, body, wpath := a.post("/workouts", url.Values{"kind": {"sila"}, "date": {"2026-12-10"}, "plan_id": {pid},
		"plan_day": {"Dzień A"}, "duration_min": {"60"}, "work_min": {"35"},
		"weight_before": {"80,4"}, "weight_after": {"79,6"},
		"ex_name": {"Przysiad"}, "ex_sets": {"5"}, "ex_reps": {"5"}, "ex_weight": {"85"}, "ex_note": {""},
		"ex_from_plan": {"1"}, "ex_psets": {"5"}, "ex_preps": {"5"}, "ex_pweight": {"80"}}, "/workouts/new")
	for _, want := range []string{"Plan vs wykonanie", "1 ponad plan", "1 pominięte", "Wiosłowanie",
		"plan: 5 × 5 · 80 kg", "poprzednio", "5 × 5 · 75 kg", "~402", "(szacunek)", "35 min", "−0,8 kg"} {
		if !strings.Contains(body, want) {
			t.Errorf("podgląd %s nie zawiera %q", wpath, want)
		}
	}

	// Kalorie wpisane ręcznie nie są nadpisywane szacunkiem.
	_, body, _ = a.post(wpath, url.Values{"kind": {"sila"}, "date": {"2026-12-10"}, "duration_min": {"60"},
		"calories": {"510"}, "plan_id": {pid}, "plan_day": {"Dzień A"},
		"ex_name": {"Przysiad"}, "ex_sets": {"5"}, "ex_reps": {"5"}, "ex_weight": {"85"}, "ex_note": {""},
		"ex_from_plan": {"1"}, "ex_psets": {"5"}, "ex_preps": {"5"}, "ex_pweight": {"80"}}, wpath+"/edit")
	if !strings.Contains(body, "510") || strings.Contains(body, "(szacunek)") {
		t.Error("ręczne kalorie")
	}

	// Statystyki i historia ćwiczenia.
	code, body := a.get("/stats")
	if code != 200 || !strings.Contains(body, "Ostatnie 12 tygodni") || !strings.Contains(body, "Przysiad") {
		t.Fatalf("statystyki: %d\n%s", code, body)
	}
	code, body = a.get("/stats/exercise?name=" + url.QueryEscape("PRZYSIAD"))
	if code != 200 || !strings.Contains(body, "85 kg") || !strings.Contains(body, "2×") {
		t.Fatalf("historia ćwiczenia: %d", code)
	}
	// Cudza historia ćwiczenia = 404.
	b := newClient(t, ts)
	b.register("q@x.pl")
	if code, _ := b.get("/stats/exercise?name=Przysiad"); code != http.StatusNotFound {
		t.Errorf("cudza historia: %d", code)
	}
}
