package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Oskarovsky/vigor/internal/db"
)

// ---------- Źródło danych: OpenStreetMap (Overpass + Nominatim) ----------

// PlaceSource: skąd bierzemy miejsca (w testach atrapa).
type PlaceSource interface {
	Fetch(ctx context.Context, lat, lon, km float64) ([]db.Place, error)
	Geocode(ctx context.Context, q string) (lat, lon float64, label string, err error)
}

const userAgent = "Vigor/1.0 (training journal; https://vigor.slyk.pl)"

type Overpass struct {
	client *http.Client
	mu     sync.Mutex // Nominatim: max 1 zapytanie/s
	last   time.Time
}

func NewOverpass() *Overpass {
	d := &net.Dialer{Timeout: 10 * time.Second}
	tr := &http.Transport{ // produkcja ma zepsute IPv6 → wymuszamy IPv4
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return d.DialContext(ctx, "tcp4", addr)
		},
		TLSHandshakeTimeout: 10 * time.Second,
	}
	return &Overpass{client: &http.Client{Transport: tr, Timeout: 40 * time.Second}}
}

func (o *Overpass) get(ctx context.Context, u string, form url.Values) ([]byte, error) {
	var req *http.Request
	var err error
	if form != nil {
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
		if req != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	} else {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	}
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept-Language", "pl")
	resp, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: status %d", u, resp.StatusCode)
	}
	return body, nil
}

func (o *Overpass) Geocode(ctx context.Context, q string) (float64, float64, string, error) {
	o.mu.Lock()
	if wait := time.Second - time.Since(o.last); wait > 0 {
		time.Sleep(wait)
	}
	o.last = time.Now()
	o.mu.Unlock()
	u := "https://nominatim.openstreetmap.org/search?format=json&limit=1&countrycodes=pl&q=" + url.QueryEscape(q)
	body, err := o.get(ctx, u, nil)
	if err != nil {
		return 0, 0, "", err
	}
	var res []struct {
		Lat, Lon    string
		DisplayName string `json:"display_name"`
	}
	if err := json.Unmarshal(body, &res); err != nil || len(res) == 0 {
		return 0, 0, "", errors.New("nie znaleziono miejscowości")
	}
	lat, _ := strconv.ParseFloat(res[0].Lat, 64)
	lon, _ := strconv.ParseFloat(res[0].Lon, 64)
	label := res[0].DisplayName
	if i := strings.Index(label, ","); i > 0 {
		label = label[:i]
	}
	return lat, lon, label, nil
}

func (o *Overpass) Fetch(ctx context.Context, lat, lon, km float64) ([]db.Place, error) {
	r := int(km * 1000)
	q := fmt.Sprintf(`[out:json][timeout:30];
(
  nwr["leisure"="fitness_centre"](around:%[1]d,%[2]f,%[3]f);
  nwr["leisure"="fitness_station"](around:%[1]d,%[2]f,%[3]f);
  nwr["leisure"="sports_centre"](around:%[1]d,%[2]f,%[3]f);
  nwr["leisure"="sports_hall"](around:%[1]d,%[2]f,%[3]f);
  nwr["leisure"="stadium"](around:%[1]d,%[2]f,%[3]f);
  nwr["leisure"="pitch"](around:%[1]d,%[2]f,%[3]f);
  nwr["leisure"="track"]["sport"~"running|athletics"](around:%[1]d,%[2]f,%[3]f);
  nwr["leisure"="swimming_pool"]["access"!~"private|customers"](around:%[1]d,%[2]f,%[3]f);
  nwr["amenity"="gym"](around:%[1]d,%[2]f,%[3]f);
);
out center tags 600;`, r, lat, lon)
	var body []byte
	var err error
	for _, ep := range []string{"https://overpass-api.de/api/interpreter", "https://overpass.kumi.systems/api/interpreter"} {
		body, err = o.get(ctx, ep, url.Values{"data": {q}})
		if err == nil {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	return parseOverpass(body)
}

func parseOverpass(body []byte) ([]db.Place, error) {
	var res struct {
		Elements []struct {
			Type   string  `json:"type"`
			ID     int64   `json:"id"`
			Lat    float64 `json:"lat"`
			Lon    float64 `json:"lon"`
			Center *struct{ Lat, Lon float64 }
			Tags   map[string]string `json:"tags"`
		} `json:"elements"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, err
	}
	var out []db.Place
	for _, e := range res.Elements {
		lat, lon := e.Lat, e.Lon
		if e.Center != nil {
			lat, lon = e.Center.Lat, e.Center.Lon
		}
		if lat == 0 && lon == 0 {
			continue
		}
		t := e.Tags
		kind := osmKind(t)
		if kind == "" {
			continue
		}
		p := db.Place{
			Name: firstTag(t, "name:pl", "name"), Kind: kind, Sport: strings.Split(t["sport"], ";")[0],
			Lat: lat, Lon: lon, Website: firstTag(t, "website", "contact:website"),
			Phone: firstTag(t, "phone", "contact:phone"), OpeningHours: t["opening_hours"],
			Address: strings.TrimSpace(strings.TrimSpace(t["addr:street"]+" "+t["addr:housenumber"]) + addrCity(t)),
		}
		p.OSMKey.String, p.OSMKey.Valid = e.Type+"/"+strconv.FormatInt(e.ID, 10), true
		out = append(out, p)
	}
	return out, nil
}

func addrCity(t map[string]string) string {
	if c := t["addr:city"]; c != "" {
		if t["addr:street"] != "" {
			return ", " + c
		}
		return c
	}
	return ""
}

func firstTag(t map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(t[k]); v != "" {
			return v
		}
	}
	return ""
}

func osmKind(t map[string]string) string {
	sport := t["sport"]
	switch {
	case t["leisure"] == "fitness_centre" || t["amenity"] == "gym":
		return "silownia"
	case t["leisure"] == "fitness_station":
		return "plener"
	case t["leisure"] == "swimming_pool" || strings.Contains(sport, "swimming"):
		return "basen"
	case t["leisure"] == "stadium":
		return "stadion"
	case t["leisure"] == "track":
		return "bieznia"
	case t["leisure"] == "sports_hall" || (t["leisure"] == "sports_centre" && t["building"] != ""):
		return "hala"
	case t["leisure"] == "sports_centre":
		if strings.Contains(sport, "fitness") {
			return "silownia"
		}
		return "hala"
	case t["leisure"] == "pitch":
		return "boisko"
	}
	return ""
}

// ---------- Strony ----------

const tileDeg = 0.05 // ~5 km — siatka pamięci pobrań z OSM

func tileKey(lat, lon float64) string {
	return fmt.Sprintf("%.2f,%.2f", math.Floor(lat/tileDeg)*tileDeg, math.Floor(lon/tileDeg)*tileDeg)
}

// ensurePlaces: pobiera z OSM okolicę punktu, jeśli nie była pobrana w ostatnich 30 dniach.
func (s *Server) ensurePlaces(ctx context.Context, lat, lon, km float64) error {
	tile := tileKey(lat, lon)
	if db.TileFresh(s.d, tile, 30*24*time.Hour) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	places, err := s.places.Fetch(ctx, lat, lon, km)
	if err != nil {
		return err
	}
	for _, p := range places {
		_ = db.UpsertOSMPlace(s.d, p)
	}
	db.MarkTile(s.d, tile)
	return nil
}

type placesQuery struct {
	Lat, Lon float64
	Label    string
	Kind     string
	Q        string
	Err      string
}

func (s *Server) readPlacesQuery(r *http.Request) (placesQuery, bool) {
	q := placesQuery{Kind: r.URL.Query().Get("kind"), Q: clip(r.URL.Query().Get("q"), 80)}
	if q.Kind != "" {
		q.Kind = db.PlaceKindInfo(q.Kind).Key
	}
	lat, err1 := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lon, err2 := strconv.ParseFloat(r.URL.Query().Get("lon"), 64)
	if err1 == nil && err2 == nil && math.Abs(lat) <= 90 && math.Abs(lon) <= 180 && (lat != 0 || lon != 0) {
		q.Lat, q.Lon, q.Label = lat, lon, "Twoja okolica"
		return q, true
	}
	if q.Q != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		lat, lon, label, err := s.places.Geocode(ctx, q.Q)
		if err != nil {
			q.Err = "Nie znaleźliśmy takiej miejscowości. Spróbuj inaczej, np. „Kraków Podgórze”."
			return q, false
		}
		q.Lat, q.Lon, q.Label = lat, lon, label
		return q, true
	}
	return q, false
}

func (s *Server) placesPage(w http.ResponseWriter, r *http.Request) {
	q, ok := s.readPlacesQuery(r)
	data := map[string]any{"Q": q, "Kinds": db.PlaceKinds, "Has": ok}
	if ok {
		if err := s.ensurePlaces(r.Context(), q.Lat, q.Lon, 5); err != nil {
			log.Printf("places: %v", err)
			data["Warn"] = "OpenStreetMap chwilowo nie odpowiada — pokazujemy to, co już mamy."
		}
		list := db.PlacesNear(s.d, q.Lat, q.Lon, 5, q.Kind, 80)
		data["List"] = list
		data["MapJSON"] = placesJSON(list)
	}
	s.render(w, r, "places", page{Title: "Miejsca", Nav: "places", Data: data})
}

type placeJS struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Icon   string  `json:"icon"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Rating float64 `json:"rating"`
}

func placesJSON(ps []db.Place) string {
	out := make([]placeJS, len(ps))
	for i, p := range ps {
		out[i] = placeJS{p.ID, p.Title(), p.KindInfo().Icon, p.Lat, p.Lon, math.Round(p.Rating*10) / 10}
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// placesAPI: miejsca dla mapy po przesunięciu (lat/lon środka).
func (s *Server) placesAPI(w http.ResponseWriter, r *http.Request) {
	q, ok := s.readPlacesQuery(r)
	w.Header().Set("Content-Type", "application/json")
	if !ok {
		_, _ = w.Write([]byte("[]"))
		return
	}
	_ = s.ensurePlaces(r.Context(), q.Lat, q.Lon, 5)
	_, _ = w.Write([]byte(placesJSON(db.PlacesNear(s.d, q.Lat, q.Lon, 5, q.Kind, 120))))
}

func (s *Server) placeView(w http.ResponseWriter, r *http.Request) {
	p, err := db.GetPlace(s.d, idParam(r))
	if err != nil {
		s.notFound(w, r)
		return
	}
	uid := s.auth.UserID(r)
	reviews := db.PlaceReviews(s.d, p.ID)
	var mine *db.Review
	for i := range reviews {
		if reviews[i].UserID == uid {
			mine = &reviews[i]
		}
	}
	s.render(w, r, "place_view", page{Title: p.Title(), Nav: "places", Data: map[string]any{
		"P": p, "Reviews": reviews, "Mine": mine, "Saved": r.URL.Query().Get("ok") == "1",
	}})
}

func (s *Server) placeReview(w http.ResponseWriter, r *http.Request) {
	p, err := db.GetPlace(s.d, idParam(r))
	if err != nil {
		s.notFound(w, r)
		return
	}
	rating := clampInt(atoi(r.FormValue("rating")), 0, 5)
	if rating >= 1 {
		_ = db.SaveReview(s.d, p.ID, s.auth.UserID(r), rating, clip(r.FormValue("body"), 2000))
	}
	http.Redirect(w, r, "/places/"+strconv.FormatInt(p.ID, 10)+"?ok=1#opinie", http.StatusSeeOther)
}

func (s *Server) placeReviewDelete(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	_ = db.DeleteReview(s.d, id, s.auth.UserID(r))
	http.Redirect(w, r, "/places/"+strconv.FormatInt(id, 10)+"#opinie", http.StatusSeeOther)
}

func (s *Server) placeNew(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "place_new", page{Title: "Dodaj miejsce", Nav: "places", Data: map[string]any{
		"Kinds": db.PlaceKinds, "Lat": r.URL.Query().Get("lat"), "Lon": r.URL.Query().Get("lon"),
	}})
}

func (s *Server) placeCreate(w http.ResponseWriter, r *http.Request) {
	lat, err1 := strconv.ParseFloat(r.FormValue("lat"), 64)
	lon, err2 := strconv.ParseFloat(r.FormValue("lon"), 64)
	name := clip(r.FormValue("name"), 120)
	if err1 != nil || err2 != nil || math.Abs(lat) > 90 || math.Abs(lon) > 180 || name == "" {
		s.render(w, r, "place_new", page{Title: "Dodaj miejsce", Nav: "places", Error: "Podaj nazwę i zaznacz miejsce na mapie.",
			Data: map[string]any{"Kinds": db.PlaceKinds, "Lat": r.FormValue("lat"), "Lon": r.FormValue("lon")}})
		return
	}
	web := clip(r.FormValue("website"), 200)
	if web != "" && !strings.HasPrefix(web, "http://") && !strings.HasPrefix(web, "https://") {
		web = "https://" + web
	}
	id, err := db.CreateUserPlace(s.d, s.auth.UserID(r), db.Place{
		Name: name, Kind: db.PlaceKindInfo(r.FormValue("kind")).Key, Lat: lat, Lon: lon,
		Address: clip(r.FormValue("address"), 200), Website: web, Phone: clip(r.FormValue("phone"), 40),
		OpeningHours: clip(r.FormValue("opening_hours"), 120),
	})
	if err != nil {
		http.Error(w, "Nie udało się zapisać miejsca", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/places/"+strconv.FormatInt(id, 10), http.StatusSeeOther)
}
