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

func SaveAIPrefs(d *sqlx.DB, id int64, prefsJSON string) error {
	_, err := d.Exec(`UPDATE users SET ai_prefs = ? WHERE id = ?`, prefsJSON, id)
	return err
}

func UpdateProfile(d *sqlx.DB, id int64, name string, isCoach bool) error {
	_, err := d.Exec(`UPDATE users SET name = ?, is_coach = ? WHERE id = ?`, strings.TrimSpace(name), isCoach, id)
	return err
}
