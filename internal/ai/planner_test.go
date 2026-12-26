package ai

import (
	"strings"
	"testing"
)

func TestParsePlanCleansOutput(t *testing.T) {
	raw := "```json\n" + `{"title":"FBW","goal":"siła","description":"opis","days":[
	 {"label":"Dzień A","exercises":[{"name":"Przysiad","sets":3,"reps":5,"weight_kg":60,"note":""},{"name":" ","sets":1,"reps":1,"weight_kg":0,"note":""}]},
	 {"label":"Pusty","exercises":[]},
	 {"label":"Dzień B","exercises":[{"name":"Plank","sets":3,"reps":-1,"weight_kg":-5,"note":"40 s"}]}]}` + "\n```"
	p, err := ParsePlan(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Days) != 2 || len(p.Days[0].Exercises) != 1 {
		t.Fatalf("dni/ćwiczenia: %+v", p.Days)
	}
	if e := p.Days[1].Exercises[0]; e.Reps != 0 || e.WeightKg != 0 {
		t.Errorf("ujemne wartości nie wyzerowane: %+v", e)
	}
}

func TestParsePlanRejectsEmpty(t *testing.T) {
	if _, err := ParsePlan(`{"title":"x","days":[]}`); err == nil {
		t.Error("pusty plan powinien być błędem")
	}
	if _, err := ParsePlan(`nie json`); err == nil {
		t.Error("zły JSON powinien być błędem")
	}
}

func TestBuildPromptUsesProfile(t *testing.T) {
	p := BuildPrompt(Profile{Goal: "masa", Level: "sredni", Sex: "m", Age: 30, WeightKg: 82.5, HeightCm: 180,
		Days: 4, Minutes: 75, Place: "dom", Equipment: "hantle 2×20 kg", Injuries: "kolano"})
	for _, want := range []string{"budowa masy", "średniozaawansowany", "82.5 kg", "180 cm", "4 dni", "75 minut", "hantle 2×20 kg", "kolano", "dokładnie 4"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt nie zawiera %q", want)
		}
	}
}
