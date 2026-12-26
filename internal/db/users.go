package db

import (
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/Oskarovsky/vigor/internal/models"
)

func CreateUser(d *sqlx.DB, email, passwordHash, name string) (int64, error) {
	res, err := d.Exec(
		`INSERT INTO users (email, password_hash, name) VALUES (?, ?, ?)`,
		strings.ToLower(strings.TrimSpace(email)), passwordHash, strings.TrimSpace(name))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func GetUserByEmail(d *sqlx.DB, email string) (*models.User, error) {
	var u models.User
	if err := d.Get(&u, `SELECT * FROM users WHERE email = ?`, strings.ToLower(strings.TrimSpace(email))); err != nil {
		return nil, err
	}
	return &u, nil
}

func GetUser(d *sqlx.DB, id int64) (*models.User, error) {
	var u models.User
	if err := d.Get(&u, `SELECT * FROM users WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return &u, nil
}

// BodyWeight: ostatnia znana waga ciała — z treningów (przed/po), potem z profilu; 0 = nieznana.
func BodyWeight(d *sqlx.DB, id int64) float64 {
	var w float64
	_ = d.Get(&w, `SELECT CASE WHEN weight_before > 0 THEN weight_before ELSE weight_after END FROM workouts
		WHERE user_id = ? AND (weight_before > 0 OR weight_after > 0) ORDER BY date DESC, id DESC LIMIT 1`, id)
	if w > 0 {
		return w
	}
	_ = d.Get(&w, `SELECT weight_kg FROM users WHERE id = ?`, id)
	return w
}

func SetPassword(d *sqlx.DB, id int64, hash string) error {
	_, err := d.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, hash, id)
	return err
}

func SaveAIPrefs(d *sqlx.DB, id int64, prefsJSON string) error {
	_, err := d.Exec(`UPDATE users SET ai_prefs = ? WHERE id = ?`, prefsJSON, id)
	return err
}

func UpdateProfile(d *sqlx.DB, id int64, name string, isCoach bool, weightKg float64) error {
	_, err := d.Exec(`UPDATE users SET name = ?, is_coach = ?, weight_kg = ? WHERE id = ?`,
		strings.TrimSpace(name), isCoach, weightKg, id)
	return err
}
