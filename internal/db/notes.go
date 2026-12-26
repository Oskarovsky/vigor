package db

import (
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/Oskarovsky/vigor/internal/models"
)

func CreateNote(d *sqlx.DB, n models.Note) (int64, error) {
	res, err := d.Exec(`INSERT INTO notes (user_id, date, kind, title, body, pinned) VALUES (?, ?, ?, ?, ?, ?)`,
		n.UserID, n.Date, n.Kind, n.Title, n.Body, n.Pinned)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateNote(d *sqlx.DB, n models.Note) error {
	res, err := d.Exec(`UPDATE notes SET date = ?, kind = ?, title = ?, body = ?, pinned = ? WHERE id = ? AND user_id = ?`,
		n.Date, n.Kind, n.Title, n.Body, n.Pinned, n.ID, n.UserID)
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return ErrNotFound
	}
	return nil
}

func GetNote(d *sqlx.DB, userID, id int64) (*models.Note, error) {
	var n models.Note
	if err := d.Get(&n, `SELECT * FROM notes WHERE id = ? AND user_id = ?`, id, userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &n, nil
}

// ListNotes: kind = "" → wszystkie rodzaje. Przypięte na górze.
func ListNotes(d *sqlx.DB, userID int64, kind string) ([]models.Note, error) {
	var ns []models.Note
	q := `SELECT * FROM notes WHERE user_id = ?`
	args := []any{userID}
	if kind != "" {
		q += ` AND kind = ?`
		args = append(args, kind)
	}
	q += ` ORDER BY pinned DESC, date DESC, id DESC`
	err := d.Select(&ns, q, args...)
	return ns, err
}

func PinnedNotes(d *sqlx.DB, userID int64) ([]models.Note, error) {
	var ns []models.Note
	err := d.Select(&ns, `SELECT * FROM notes WHERE user_id = ? AND pinned = 1 ORDER BY date DESC, id DESC LIMIT 5`, userID)
	return ns, err
}

func SetNotePinned(d *sqlx.DB, userID, id int64, pinned bool) error {
	res, err := d.Exec(`UPDATE notes SET pinned = ? WHERE id = ? AND user_id = ?`, pinned, id, userID)
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return ErrNotFound
	}
	return nil
}

func DeleteNote(d *sqlx.DB, userID, id int64) error {
	res, err := d.Exec(`DELETE FROM notes WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if c, _ := res.RowsAffected(); c == 0 {
		return ErrNotFound
	}
	return nil
}
