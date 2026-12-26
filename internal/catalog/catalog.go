// Package catalog: katalog ćwiczeń (na bazie free-exercise-db, public domain) z polskimi nazwami,
// instrukcjami, mięśniami i sprzętem. Dane: exercises.json (budowane przez tools/catalog/build.py).
// Zdjęcia (pozycja startowa i końcowa) leżą poza binarką: <media>/ex/<id>/0.jpg i 1.jpg.
package catalog

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"unicode"
)

//go:embed exercises.json
var raw []byte

type Exercise struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	NameEn    string   `json:"en"`
	Category  string   `json:"cat"`
	Level     string   `json:"lvl"`
	Equipment string   `json:"eq"`
	Mechanic  string   `json:"mech"`
	Force     string   `json:"force"`
	Primary   []string `json:"prim"`
	Secondary []string `json:"sec"`
	Steps     []string `json:"steps"`
	Images    int      `json:"img"`

	norm string // znormalizowane nazwy do wyszukiwania
}

var (
	all  []Exercise
	byID = map[string]int{}
	// byName: znormalizowana nazwa (pl/en) → indeks, do dopasowania wpisanych ręcznie ćwiczeń.
	byName = map[string]int{}
)

func init() {
	if err := json.Unmarshal(raw, &all); err != nil {
		panic("catalog: " + err.Error())
	}
	for i := range all {
		e := &all[i]
		e.norm = Normalize(e.Name) + " | " + Normalize(e.NameEn)
		byID[e.ID] = i
		byName[Normalize(e.Name)] = i
		if _, ok := byName[Normalize(e.NameEn)]; !ok {
			byName[Normalize(e.NameEn)] = i
		}
	}
}

func Count() int { return len(all) }

func Get(id string) (Exercise, bool) {
	if i, ok := byID[id]; ok {
		return all[i], true
	}
	return Exercise{}, false
}

// FindByName: ćwiczenie z katalogu o dokładnie tej nazwie (bez wielkości liter i polskich znaków).
func FindByName(name string) (Exercise, bool) {
	if i, ok := byName[Normalize(name)]; ok {
		return all[i], true
	}
	return Exercise{}, false
}

var plFold = strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z")

// Normalize: małe litery, bez polskich znaków i interpunkcji — „Wyciskanie leżąc" → „wyciskanie lezac".
func Normalize(s string) string {
	s = plFold.Replace(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space && b.Len() > 0 {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// Popularne ćwiczenia — wyżej w wynikach i na liście „na start".
var popular = map[string]int{
	"Barbell_Squat": 1, "Barbell_Bench_Press_-_Medium_Grip": 1, "Barbell_Deadlift": 1, "Pushups": 1,
	"Pullups": 1, "Dumbbell_Bench_Press": 1, "Wide-Grip_Lat_Pulldown": 1, "Seated_Cable_Rows": 1,
	"Standing_Military_Press": 1, "Barbell_Curl": 1, "Dumbbell_Shoulder_Press": 1, "Romanian_Deadlift": 1,
	"Leg_Press": 1, "Plank": 1, "Dumbbell_Lunges": 1, "Bent_Over_Barbell_Row": 1, "Dips_-_Triceps_Version": 1,
	"Side_Lateral_Raise": 1, "Triceps_Pushdown": 1, "Hammer_Curls": 1, "Barbell_Hip_Thrust": 1,
	"Goblet_Squat": 1, "Crunches": 1, "Lying_Leg_Curls": 1, "Leg_Extensions": 1, "Standing_Calf_Raises": 1,
	"Face_Pull": 1, "Kettlebell_One-Legged_Deadlift": 1, "Dumbbell_Flyes": 1, "Incline_Dumbbell_Press": 1,
	"Chin-Up": 1, "Hanging_Leg_Raise": 1, "Bodyweight_Squat": 1, "Mountain_Climbers": 1, "Jumping_Jacks": 1,
	"One-Arm_Dumbbell_Row": 1, "Front_Barbell_Squat": 1, "Russian_Twist": 1, "Butt_Lift_Bridge": 1, "Barbell_Glute_Bridge": 1,
}

func IsPopular(id string) bool { return popular[id] > 0 }

// Grupy do filtrowania (chipy w katalogu).
type Group struct {
	Key, Label, Icon string
	Muscles          []string // mięśnie główne
	Categories       []string // albo kategorie (rozciąganie, cardio)
}

var Groups = []Group{
	{"klatka", "Klatka", "🫁", []string{"chest"}, nil},
	{"plecy", "Plecy", "🧗", []string{"lats", "middle back", "lower back", "traps"}, nil},
	{"nogi", "Nogi", "🦵", []string{"quadriceps", "hamstrings", "calves", "adductors", "abductors"}, nil},
	{"posladki", "Pośladki", "🍑", []string{"glutes"}, nil},
	{"barki", "Barki", "🏋️", []string{"shoulders"}, nil},
	{"ramiona", "Ramiona", "💪", []string{"biceps", "triceps", "forearms"}, nil},
	{"brzuch", "Brzuch", "🔥", []string{"abdominals"}, nil},
	{"cardio", "Cardio i skoki", "🫀", nil, []string{"cardio", "plyometrics"}},
	{"rozciaganie", "Rozciąganie", "🧘", nil, []string{"stretching"}},
}

func groupByKey(k string) *Group {
	for i := range Groups {
		if Groups[i].Key == k {
			return &Groups[i]
		}
	}
	return nil
}

func (e Exercise) inGroup(g *Group) bool {
	for _, c := range g.Categories {
		if e.Category == c {
			return true
		}
	}
	if len(g.Categories) > 0 {
		return false
	}
	if e.Category == "stretching" {
		return false
	}
	for _, m := range g.Muscles {
		for _, p := range e.Primary {
			if p == m {
				return true
			}
		}
	}
	return false
}

// Filter: wyszukiwanie po nazwie (pl i en), grupie mięśni i sprzęcie; najlepsze dopasowania pierwsze.
func Filter(q, group, equipment string) []Exercise {
	nq := Normalize(q)
	words := strings.Fields(nq)
	g := groupByKey(group)
	type hit struct {
		e     Exercise
		score int
	}
	var hits []hit
	for _, e := range all {
		if g != nil && !e.inGroup(g) {
			continue
		}
		if equipment != "" && e.Equipment != equipment {
			continue
		}
		score := 0
		if nq != "" {
			ok := true
			for _, w := range words {
				if !strings.Contains(e.norm, w) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			pl := Normalize(e.Name)
			switch {
			case pl == nq:
				score += 100
			case strings.HasPrefix(pl, nq):
				score += 60
			case strings.Contains(" "+pl, " "+words[0]):
				score += 30
			}
		}
		if popular[e.ID] > 0 {
			score += 25
		}
		if e.Images > 0 {
			score += 2
		}
		hits = append(hits, hit{e, score})
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return len(hits[i].e.Name) < len(hits[j].e.Name)
	})
	out := make([]Exercise, len(hits))
	for i, h := range hits {
		out[i] = h.e
	}
	return out
}

// ---------- Polskie etykiety ----------

var muscles = map[string]string{
	"abdominals": "brzuch", "abductors": "odwodziciele ud", "adductors": "przywodziciele ud", "biceps": "biceps",
	"calves": "łydki", "chest": "klatka piersiowa", "forearms": "przedramiona", "glutes": "pośladki",
	"hamstrings": "tył uda", "lats": "najszerszy grzbietu", "lower back": "dolny odcinek pleców",
	"middle back": "środek pleców", "neck": "szyja", "quadriceps": "przód uda", "shoulders": "barki",
	"traps": "kaptury", "triceps": "triceps",
}

var equipmentPL = map[string]string{
	"body only": "bez sprzętu", "barbell": "sztanga", "dumbbell": "hantle", "cable": "wyciąg", "machine": "maszyna",
	"kettlebells": "kettlebell", "bands": "gumy oporowe", "medicine ball": "piłka lekarska",
	"exercise ball": "piłka gimnastyczna", "foam roll": "roller", "e-z curl bar": "sztanga łamana", "other": "inne",
}

// EquipmentOrder: kolejność filtrów sprzętu.
var EquipmentOrder = []string{"body only", "dumbbell", "barbell", "kettlebells", "cable", "machine", "bands",
	"medicine ball", "exercise ball", "e-z curl bar", "foam roll", "other"}

var levels = map[string]string{"beginner": "początkujący", "intermediate": "średni", "expert": "zaawansowany"}

var categories = map[string]string{
	"strength": "siła", "stretching": "rozciąganie", "plyometrics": "plyometria (skoki)", "powerlifting": "trójbój",
	"cardio": "cardio", "olympic weightlifting": "podnoszenie ciężarów", "strongman": "strongman",
}

func MusclePL(m string) string {
	if v, ok := muscles[m]; ok {
		return v
	}
	return m
}

func EquipmentPL(e string) string {
	if v, ok := equipmentPL[e]; ok {
		return v
	}
	return e
}

func (e Exercise) LevelPL() string     { return levels[e.Level] }
func (e Exercise) CategoryPL() string  { return categories[e.Category] }
func (e Exercise) EquipmentPL() string { return EquipmentPL(e.Equipment) }

func (e Exercise) PrimaryPL() []string { return mapPL(e.Primary) }
func (e Exercise) SecondaryPL() []string {
	return mapPL(e.Secondary)
}

func mapPL(in []string) []string {
	out := make([]string, len(in))
	for i, m := range in {
		out[i] = MusclePL(m)
	}
	return out
}

// MainMuscle: główny mięsień po polsku (do list).
func (e Exercise) MainMuscle() string {
	if len(e.Primary) > 0 {
		return MusclePL(e.Primary[0])
	}
	return ""
}

func (e Exercise) Image(n int) string {
	if e.Images <= n {
		return ""
	}
	return "/media/ex/" + e.ID + "/" + string(rune('0'+n)) + ".jpg"
}
