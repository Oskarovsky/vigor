// Package ai: generowanie planu treningowego przez Gemini na podstawie profilu osoby.
//
// Klucz z env VIGOR_GEMINI_KEY, opcjonalny model z VIGOR_GEMINI_MODEL. Uwierzytelnianie
// nagłówkiem X-goog-api-key. Klient HTTP wymusza IPv4 (produkcja ma zepsute IPv6).
// Modele preview bywają przeciążone (503) — próbujemy kilku modeli w ramach budżetu czasu.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// Profile: dane, z których AI układa plan. Wypełnia je sam zawodnik albo (później) trener.
type Profile struct {
	Goal        string  `json:"goal"`  // redukcja | masa | sila | kondycja | zdrowie | sport
	Level       string  `json:"level"` // poczatkujacy | sredni | zaawansowany
	Sex         string  `json:"sex"`   // k | m | ""
	Age         int     `json:"age"`
	WeightKg    float64 `json:"weight_kg"`
	HeightCm    int     `json:"height_cm"`
	Days        int     `json:"days"`    // dni treningowe w tygodniu
	Minutes     int     `json:"minutes"` // długość jednego treningu
	Place       string  `json:"place"`   // silownia | dom | plener
	Equipment   string  `json:"equipment"`
	Injuries    string  `json:"injuries"`
	Preferences string  `json:"preferences"`
	Sport       string  `json:"sport"` // dyscyplina, jeśli cel = sport
}

// Plan: wynik generatora (zapisywany potem jako zwykły, edytowalny plan).
type Plan struct {
	Title       string `json:"title"`
	Goal        string `json:"goal"`
	Description string `json:"description"`
	Days        []Day  `json:"days"`
}

type Day struct {
	Label     string     `json:"label"`
	Exercises []Exercise `json:"exercises"`
}

type Exercise struct {
	Name     string  `json:"name"`
	Sets     int     `json:"sets"`
	Reps     int     `json:"reps"`
	WeightKg float64 `json:"weight_kg"`
	Note     string  `json:"note"`
}

// Planner: interfejs (w testach podmieniany na atrapę).
type Planner interface {
	Available() bool
	GeneratePlan(ctx context.Context, p Profile) (*Plan, error)
}

var ErrUnavailable = errors.New("generator AI nie jest skonfigurowany")

type Gemini struct {
	key    string
	models []string
	client *http.Client
}

func NewGeminiFromEnv() *Gemini {
	models := []string{"gemini-flash-latest", "gemini-flash-lite-latest"}
	if m := strings.TrimSpace(os.Getenv("VIGOR_GEMINI_MODEL")); m != "" {
		models = append([]string{m}, models...)
	}
	d := &net.Dialer{Timeout: 10 * time.Second}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return d.DialContext(ctx, "tcp4", addr)
		},
		TLSHandshakeTimeout: 10 * time.Second,
	}
	return &Gemini{key: strings.TrimSpace(os.Getenv("VIGOR_GEMINI_KEY")), models: models, client: &http.Client{Transport: tr}}
}

func (g *Gemini) Available() bool { return g.key != "" }

var goalLabels = map[string]string{
	"redukcja": "redukcja tkanki tłuszczowej", "masa": "budowa masy mięśniowej", "sila": "wzrost siły",
	"kondycja": "poprawa kondycji i wytrzymałości", "zdrowie": "ogólna sprawność i zdrowie", "sport": "przygotowanie do dyscypliny sportowej",
}
var levelLabels = map[string]string{"poczatkujacy": "początkujący", "sredni": "średniozaawansowany", "zaawansowany": "zaawansowany"}
var placeLabels = map[string]string{"silownia": "siłownia (pełny sprzęt)", "dom": "dom", "plener": "plener / park"}

func label(m map[string]string, k string) string {
	if v, ok := m[k]; ok {
		return v
	}
	return k
}

// BuildPrompt: polecenie dla modelu (eksportowane do testów).
func BuildPrompt(p Profile) string {
	var b strings.Builder
	b.WriteString("Jesteś doświadczonym trenerem przygotowania motorycznego. Ułóż tygodniowy plan treningowy po polsku dla osoby:\n")
	fmt.Fprintf(&b, "- cel: %s\n", label(goalLabels, p.Goal))
	if p.Goal == "sport" && p.Sport != "" {
		fmt.Fprintf(&b, "- dyscyplina: %s\n", p.Sport)
	}
	fmt.Fprintf(&b, "- poziom: %s\n", label(levelLabels, p.Level))
	if p.Sex == "k" {
		b.WriteString("- płeć: kobieta\n")
	} else if p.Sex == "m" {
		b.WriteString("- płeć: mężczyzna\n")
	}
	if p.Age > 0 {
		fmt.Fprintf(&b, "- wiek: %d lat\n", p.Age)
	}
	if p.WeightKg > 0 {
		fmt.Fprintf(&b, "- waga: %.1f kg\n", p.WeightKg)
	}
	if p.HeightCm > 0 {
		fmt.Fprintf(&b, "- wzrost: %d cm\n", p.HeightCm)
	}
	fmt.Fprintf(&b, "- dni treningowe w tygodniu: %d\n", p.Days)
	fmt.Fprintf(&b, "- długość jednego treningu: ok. %d minut (z rozgrzewką)\n", p.Minutes)
	fmt.Fprintf(&b, "- miejsce: %s\n", label(placeLabels, p.Place))
	if p.Equipment != "" {
		fmt.Fprintf(&b, "- dostępny sprzęt: %s\n", p.Equipment)
	}
	if p.Injuries != "" {
		fmt.Fprintf(&b, "- kontuzje / ograniczenia (omijaj ćwiczenia, które je obciążają): %s\n", p.Injuries)
	}
	if p.Preferences != "" {
		fmt.Fprintf(&b, "- preferencje: %s\n", p.Preferences)
	}
	fmt.Fprintf(&b, `
Zasady:
- Zwróć dokładnie %d dni treningowych w "days". "label" to krótka nazwa dnia, np. "Dzień A — góra ciała".
- Każdy dzień zaczyna się od rozgrzewki (jako pierwsze ćwiczenie, w "note" co robić) i mieści się w czasie treningu.
- Dla każdego ćwiczenia: "sets" i "reps" (dla ćwiczeń na czas: reps = 0, a czas w "note", np. "40 s"),
  "weight_kg" — sugerowany ciężar startowy dopasowany do wagi i poziomu (0 dla masy ciała lub gdy nie dotyczy),
  "note" — krótka wskazówka techniczna lub tempo/przerwa.
- Używaj popularnych, polskich nazw ćwiczeń.
- "description": 3–6 zdań: jak rozłożyć dni w tygodniu, jak progresować z tygodnia na tydzień, przerwy między seriami
  i przypomnienie, by przy bólu przerwać ćwiczenie i skonsultować się ze specjalistą.
- "title": krótka nazwa planu, "goal": cel jednym zdaniem.
`, p.Days)
	return b.String()
}

const planSchema = `{
  "type": "OBJECT",
  "properties": {
    "title": {"type": "STRING"},
    "goal": {"type": "STRING"},
    "description": {"type": "STRING"},
    "days": {"type": "ARRAY", "items": {
      "type": "OBJECT",
      "properties": {
        "label": {"type": "STRING"},
        "exercises": {"type": "ARRAY", "items": {
          "type": "OBJECT",
          "properties": {
            "name": {"type": "STRING"},
            "sets": {"type": "INTEGER"},
            "reps": {"type": "INTEGER"},
            "weight_kg": {"type": "NUMBER"},
            "note": {"type": "STRING"}
          },
          "required": ["name", "sets", "reps", "weight_kg", "note"]
        }}
      },
      "required": ["label", "exercises"]
    }}
  },
  "required": ["title", "goal", "description", "days"]
}`

func (g *Gemini) GeneratePlan(ctx context.Context, p Profile) (*Plan, error) {
	if !g.Available() {
		return nil, ErrUnavailable
	}
	body, _ := json.Marshal(map[string]any{
		"contents": []any{map[string]any{"parts": []any{map[string]string{"text": BuildPrompt(p)}}}},
		"generationConfig": map[string]any{
			"responseMimeType": "application/json",
			"responseSchema":   json.RawMessage(planSchema),
			"temperature":      0.6,
		},
	})
	text, err := g.generate(ctx, body, 45*time.Second)
	if err != nil {
		return nil, err
	}
	return ParsePlan(text)
}

// ParsePlan czyta JSON od modelu i odrzuca puste/zepsute wyniki.
func ParsePlan(text string) (*Plan, error) {
	text = strings.TrimSpace(text)
	text = strings.TrimPrefix(strings.TrimSuffix(strings.TrimPrefix(text, "```json"), "```"), "```")
	var plan Plan
	if err := json.Unmarshal([]byte(strings.TrimSpace(text)), &plan); err != nil {
		return nil, fmt.Errorf("niepoprawna odpowiedź AI: %w", err)
	}
	var days []Day
	for _, d := range plan.Days {
		var ex []Exercise
		for _, e := range d.Exercises {
			if strings.TrimSpace(e.Name) != "" {
				if e.Sets < 0 {
					e.Sets = 0
				}
				if e.Reps < 0 {
					e.Reps = 0
				}
				if e.WeightKg < 0 {
					e.WeightKg = 0
				}
				ex = append(ex, e)
			}
		}
		if len(ex) > 0 {
			d.Exercises = ex
			days = append(days, d)
		}
	}
	if len(days) == 0 {
		return nil, errors.New("AI nie zwróciło żadnych ćwiczeń")
	}
	plan.Days = days
	return &plan, nil
}

// generate próbuje kolejnych modeli, aż któryś odpowie albo skończy się budżet.
func (g *Gemini) generate(ctx context.Context, body []byte, budget time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	dead := map[string]bool{}
	backoff := time.Second
	var lastErr error
	for {
		alive := false
		for _, m := range g.models {
			if dead[m] {
				continue
			}
			alive = true
			text, status, err := g.call(ctx, m, body)
			if err == nil {
				return text, nil
			}
			lastErr = err
			if status >= 400 && status < 500 && status != http.StatusTooManyRequests {
				dead[m] = true
			}
			if ctx.Err() != nil {
				return "", lastErr
			}
		}
		if !alive {
			return "", lastErr
		}
		select {
		case <-ctx.Done():
			return "", lastErr
		case <-time.After(backoff):
		}
		if backoff < 4*time.Second {
			backoff *= 2
		}
	}
}

func (g *Gemini) call(ctx context.Context, model string, body []byte) (string, int, error) {
	url := "https://generativelanguage.googleapis.com/v1beta/models/" + model + ":generateContent"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-goog-api-key", g.key)
	resp, err := g.client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode != http.StatusOK {
		msg := string(raw)
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return "", resp.StatusCode, fmt.Errorf("AI %s: status %d: %s", model, resp.StatusCode, msg)
	}
	var gr struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &gr); err != nil {
		return "", resp.StatusCode, err
	}
	if len(gr.Candidates) == 0 || len(gr.Candidates[0].Content.Parts) == 0 {
		return "", resp.StatusCode, errors.New("pusta odpowiedź AI")
	}
	var sb strings.Builder
	for _, part := range gr.Candidates[0].Content.Parts {
		sb.WriteString(part.Text)
	}
	return sb.String(), resp.StatusCode, nil
}
