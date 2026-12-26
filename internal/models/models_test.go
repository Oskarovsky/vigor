package models

import "testing"

func TestSummaryAndPlural(t *testing.T) {
	cases := map[string]string{
		(Exercise{Sets: 1}).Summary():                          "1 seria",
		(Exercise{Sets: 3}).Summary():                          "3 serie",
		(Exercise{Sets: 12}).Summary():                         "12 serii",
		(Exercise{Sets: 4, Reps: 8, WeightKg: 82.5}).Summary(): "4 × 8 · 82,5 kg",
		(Exercise{Reps: 20}).Summary():                         "20 powt.",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
