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
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "w.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	fp := &fakePlanner{}
	ts := httptest.NewServer(New(d, auth.NewManager("test-secret", false), fp).Routes())
	t.Cleanup(ts.Close)
	return ts, fp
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
