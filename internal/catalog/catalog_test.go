package catalog

import (
	"strings"
	"testing"
)

func TestCatalogLoadedAndTranslated(t *testing.T) {
	if Count() < 850 {
		t.Fatalf("za mało ćwiczeń: %d", Count())
	}
	for id := range popular {
		e, ok := Get(id)
		if !ok {
			t.Errorf("popularne %q nie istnieje", id)
			continue
		}
		if e.Name == "" || len(e.Steps) == 0 {
			t.Errorf("%s bez nazwy/instrukcji", id)
		}
	}
}

func TestSearch(t *testing.T) {
	res := Filter("przysiad", "", "")
	if len(res) == 0 || !strings.HasPrefix(strings.ToLower(res[0].Name), "przysiad") {
		t.Fatalf("pierwszy wynik dla 'przysiad': %+v", res[:1])
	}
	if res := Filter("wyciskanie lezac", "", ""); len(res) == 0 {
		t.Error("wyszukiwanie bez polskich znaków nie działa")
	}
	if res := Filter("bench press", "", ""); len(res) == 0 {
		t.Error("wyszukiwanie po angielsku nie działa")
	}
	for _, e := range Filter("", "klatka", "dumbbell") {
		if e.Equipment != "dumbbell" {
			t.Fatalf("filtr sprzętu: %s", e.ID)
		}
	}
	for _, e := range Filter("", "rozciaganie", "") {
		if e.Category != "stretching" {
			t.Fatalf("filtr rozciągania: %s", e.ID)
		}
	}
	if Normalize("  Wyciskanie LEŻĄC, hantle! ") != "wyciskanie lezac hantle" {
		t.Error(Normalize("  Wyciskanie LEŻĄC, hantle! "))
	}
}
