package db

import (
	"database/sql"
	"errors"
	"math"
	"time"

	"github.com/jmoiron/sqlx"
)

// Miejsca są wspólne dla wszystkich użytkowników (to katalog, nie prywatne dane).
// Recenzję może zmienić/usunąć tylko jej autor.

type Place struct {
	ID           int64          `db:"id"`
	OSMKey       sql.NullString `db:"osm_key"`
	Name         string         `db:"name"`
	Kind         string         `db:"kind"`
	Sport        string         `db:"sport"`
	Lat          float64        `db:"lat"`
	Lon          float64        `db:"lon"`
	Address      string         `db:"address"`
	Website      string         `db:"website"`
	Phone        string         `db:"phone"`
	OpeningHours string         `db:"opening_hours"`
	CreatedBy    sql.NullInt64  `db:"created_by"`
	CreatedAt    string         `db:"created_at"`
	UpdatedAt    string         `db:"updated_at"`

	Rating   float64 `db:"rating"`
	Reviews  int     `db:"reviews"`
	Distance float64 `db:"-"` // km od punktu wyszukiwania
}

type PlaceKind struct{ Key, Label, Icon string }

var PlaceKinds = []PlaceKind{
	{"silownia", "Siłownia", "🏋️"}, {"boisko", "Boisko", "⚽"}, {"hala", "Hala sportowa", "🏟️"},
	{"basen", "Basen", "🏊"}, {"stadion", "Stadion", "🏟️"}, {"bieznia", "Bieżnia", "🏃"},
	{"plener", "Siłownia plenerowa", "🌳"}, {"inne", "Inne", "📍"},
}

func PlaceKindInfo(k string) PlaceKind {
	for _, x := range PlaceKinds {
		if x.Key == k {
			return x
		}
	}
	return PlaceKinds[len(PlaceKinds)-1]
}

func (p Place) KindInfo() PlaceKind { return PlaceKindInfo(p.Kind) }

func (p Place) Title() string {
	if p.Name != "" {
		return p.Name
	}
	t := p.KindInfo().Label
	if p.Sport != "" {
		t += " (" + SportPL(p.Sport) + ")"
	}
	return t
}

var sportsPL = map[string]string{
	"soccer": "piłka nożna", "basketball": "koszykówka", "volleyball": "siatkówka", "tennis": "tenis",
	"beachvolleyball": "siatkówka plażowa", "handball": "piłka ręczna", "multi": "wielofunkcyjne",
	"fitness": "fitness", "swimming": "pływanie", "athletics": "lekkoatletyka", "running": "bieganie",
	"table_tennis": "tenis stołowy", "skateboard": "skatepark", "climbing": "wspinaczka", "padel": "padel",
	"badminton": "badminton", "squash": "squash", "boxing": "boks", "martial_arts": "sztuki walki",
	"yoga": "joga", "crossfit": "crossfit", "american_football": "futbol amerykański", "rugby": "rugby",
	"ice_hockey": "hokej", "ice_skating": "łyżwiarstwo", "golf": "golf", "bmx": "BMX", "cycling": "kolarstwo",
	"calisthenics": "kalistenika", "gymnastics": "gimnastyka", "equestrian": "jeździectwo",
}

func SportPL(s string) string {
	if v, ok := sportsPL[s]; ok {
		return v
	}
	return s
}

const placeSelect = `SELECT p.*, COALESCE((SELECT AVG(rating) FROM place_reviews r WHERE r.place_id = p.id), 0) AS rating,
	(SELECT COUNT(*) FROM place_reviews r WHERE r.place_id = p.id) AS reviews FROM places p`

// UpsertOSMPlace: wstawia albo odświeża miejsce z OpenStreetMap (po osm_key).
func UpsertOSMPlace(d *sqlx.DB, p Place) error {
	_, err := d.Exec(`INSERT INTO places (osm_key, name, kind, sport, lat, lon, address, website, phone, opening_hours)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(osm_key) DO UPDATE SET name = excluded.name, kind = excluded.kind, sport = excluded.sport,
			lat = excluded.lat, lon = excluded.lon, address = excluded.address, website = excluded.website,
			phone = excluded.phone, opening_hours = excluded.opening_hours, updated_at = datetime('now')`,
		p.OSMKey, p.Name, p.Kind, p.Sport, p.Lat, p.Lon, p.Address, p.Website, p.Phone, p.OpeningHours)
	return err
}

func CreateUserPlace(d *sqlx.DB, userID int64, p Place) (int64, error) {
	res, err := d.Exec(`INSERT INTO places (name, kind, sport, lat, lon, address, website, phone, opening_hours, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, p.Name, p.Kind, p.Sport, p.Lat, p.Lon, p.Address, p.Website, p.Phone,
		p.OpeningHours, userID)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func GetPlace(d *sqlx.DB, id int64) (*Place, error) {
	var p Place
	if err := d.Get(&p, placeSelect+` WHERE p.id = ?`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &p, nil
}

// Haversine: odległość w km.
func Haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371.0
	dLat := (lat2 - lat1) * math.Pi / 180
	dLon := (lon2 - lon1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * R * math.Asin(math.Sqrt(a))
}

// PlacesNear: miejsca w promieniu `km` od punktu, najbliższe pierwsze; kind = "" → wszystkie.
func PlacesNear(d *sqlx.DB, lat, lon, km float64, kind string, limit int) []Place {
	dLat := km / 111.0
	dLon := km / (111.0 * math.Max(0.2, math.Cos(lat*math.Pi/180)))
	q := placeSelect + ` WHERE p.lat BETWEEN ? AND ? AND p.lon BETWEEN ? AND ?`
	args := []any{lat - dLat, lat + dLat, lon - dLon, lon + dLon}
	if kind != "" {
		q += ` AND p.kind = ?`
		args = append(args, kind)
	}
	var rows []Place
	_ = d.Select(&rows, q, args...)
	out := rows[:0]
	for _, p := range rows {
		p.Distance = Haversine(lat, lon, p.Lat, p.Lon)
		if p.Distance <= km {
			out = append(out, p)
		}
	}
	sortPlaces(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func sortPlaces(ps []Place) {
	// Miejsca z nazwą i ocenami wyżej przy podobnej odległości: sortujemy po „odległości ważonej".
	w := func(p Place) float64 {
		v := p.Distance
		if p.Name == "" {
			v += 0.6
		}
		if p.Reviews > 0 {
			v -= 0.3 * p.Rating / 5
		}
		return v
	}
	for i := 1; i < len(ps); i++ {
		for j := i; j > 0 && w(ps[j]) < w(ps[j-1]); j-- {
			ps[j], ps[j-1] = ps[j-1], ps[j]
		}
	}
}

// TileFresh: czy obszar był pobrany z OSM w ciągu `maxAge`.
func TileFresh(d *sqlx.DB, tile string, maxAge time.Duration) bool {
	var at string
	if err := d.Get(&at, `SELECT fetched_at FROM place_tiles WHERE tile = ?`, tile); err != nil {
		return false
	}
	t, err := time.Parse(time.RFC3339, at)
	return err == nil && time.Since(t) < maxAge
}

func MarkTile(d *sqlx.DB, tile string) {
	_, _ = d.Exec(`INSERT INTO place_tiles (tile, fetched_at) VALUES (?, ?)
		ON CONFLICT(tile) DO UPDATE SET fetched_at = excluded.fetched_at`, tile, time.Now().UTC().Format(time.RFC3339))
}

// ---------- Recenzje ----------

type Review struct {
	ID        int64  `db:"id"`
	PlaceID   int64  `db:"place_id"`
	UserID    int64  `db:"user_id"`
	Rating    int    `db:"rating"`
	Body      string `db:"body"`
	CreatedAt string `db:"created_at"`
	Author    string `db:"author"`
}

func SaveReview(d *sqlx.DB, placeID, userID int64, rating int, body string) error {
	_, err := d.Exec(`INSERT INTO place_reviews (place_id, user_id, rating, body) VALUES (?, ?, ?, ?)
		ON CONFLICT(place_id, user_id) DO UPDATE SET rating = excluded.rating, body = excluded.body,
			created_at = datetime('now')`, placeID, userID, rating, body)
	return err
}

func DeleteReview(d *sqlx.DB, placeID, userID int64) error {
	_, err := d.Exec(`DELETE FROM place_reviews WHERE place_id = ? AND user_id = ?`, placeID, userID)
	return err
}

func PlaceReviews(d *sqlx.DB, placeID int64) []Review {
	var out []Review
	_ = d.Select(&out, `SELECT r.*, CASE WHEN u.name <> '' THEN u.name ELSE 'Użytkownik' END AS author
		FROM place_reviews r JOIN users u ON u.id = r.user_id WHERE r.place_id = ? ORDER BY r.created_at DESC`, placeID)
	return out
}
