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

func TestEstimateCalories(t *testing.T) {
	if got := EstimateCalories("bieganie", 60, 80); got != 720 { // 9 MET × 80 kg × 1 h
		t.Errorf("bieganie 60 min 80 kg = %d", got)
	}
	if got := EstimateCalories("sila", 30, 0); got != 188 { // brak wagi → 75 kg
		t.Errorf("siłownia bez wagi = %d", got)
	}
	if EstimateCalories("sila", 0, 80) != 0 {
		t.Error("bez czasu ma być 0")
	}
}

func TestComparisons(t *testing.T) {
	e := Exercise{Sets: 4, Reps: 8, WeightKg: 62.5, FromPlan: true, PlannedSets: 4, PlannedReps: 8, PlannedWeightKg: 60}
	if e.VsPlan() != "up" {
		t.Error("więcej kg niż w planie = up")
	}
	e2 := Exercise{Sets: 3, Reps: 8, WeightKg: 60, FromPlan: true, PlannedSets: 4, PlannedReps: 8, PlannedWeightKg: 60}
	if e2.VsPlan() != "down" {
		t.Error("mniej serii przy tym samym ciężarze = down")
	}
	if (Exercise{Sets: 4, Reps: 8, WeightKg: 60}).VsPrev(Exercise{Sets: 4, Reps: 8, WeightKg: 60}) != "same" {
		t.Error("to samo = same")
	}
	if (Exercise{Reps: 5, WeightKg: 100}).OneRepMax() < 116 {
		t.Error("1RM Epley 100×5 ≈ 116,7")
	}
	w := Workout{WeightBefore: 80.4, WeightAfter: 79.6}
	if w.WeightDiffLabel() != "−0,8 kg" {
		t.Errorf("różnica wagi: %q", w.WeightDiffLabel())
	}
}
