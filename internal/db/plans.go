package db

import (
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/Oskarovsky/vigor/internal/models"
)

const planSelect = `
SELECT p.*,
       (SELECT COUNT(*) FROM plan_items i WHERE i.plan_id = p.id) AS item_count,
       (SELECT COUNT(DISTINCT day_label) FROM plan_items i WHERE i.plan_id = p.id) AS day_count
FROM plans p`

func insertPlanItems(tx *sqlx.Tx, planID int64, items []models.PlanItem) error {
	for i, it := range items {
		if _, err := tx.Exec(`INSERT INTO plan_items (plan_id, position, day_label, exercise, sets, reps, weight_kg, note)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, planID, i, it.DayLabel, it.Exercise, it.Sets, it.Reps, it.WeightKg, it.Note); err != nil {
			return err
		}
	}
	return nil
}

func CreatePlan(d *sqlx.DB, p models.Plan, items []models.PlanItem) (int64, error) {
	if p.Source != "ai" {
		p.Source = "manual"
	}
	tx, err := d.Beginx()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO plans (user_id, title, goal, description, source) VALUES (?, ?, ?, ?, ?)`,
		p.UserID, p.Title, p.Goal, p.Description, p.Source)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if err := insertPlanItems(tx, id, items); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func UpdatePlan(d *sqlx.DB, p models.Plan, items []models.PlanItem) error {
	tx, err := d.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE plans SET title = ?, goal = ?, description = ?, updated_at = datetime('now')
		WHERE id = ? AND user_id = ?`, p.Title, p.Goal, p.Description, p.ID, p.UserID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(`DELETE FROM plan_items WHERE plan_id = ?`, p.ID); err != nil {
		return err
	}
	if err := insertPlanItems(tx, p.ID, items); err != nil {
		return err
	}
	return tx.Commit()
}

func GetPlan(d *sqlx.DB, userID, id int64) (*models.Plan, []models.PlanItem, error) {
	var p models.Plan
	if err := d.Get(&p, planSelect+` WHERE p.id = ? AND p.user_id = ?`, id, userID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, ErrNotFound
		}
		return nil, nil, err
	}
	var items []models.PlanItem
	err := d.Select(&items, `SELECT * FROM plan_items WHERE plan_id = ? ORDER BY position, id`, id)
	return &p, items, err
}

func ListPlans(d *sqlx.DB, userID int64) ([]models.Plan, error) {
	var ps []models.Plan
	err := d.Select(&ps, planSelect+` WHERE p.user_id = ? ORDER BY p.active DESC, p.updated_at DESC, p.id DESC`, userID)
	return ps, err
}

func SetPlanActive(d *sqlx.DB, userID, id int64, active bool) error {
	res, err := d.Exec(`UPDATE plans SET active = ? WHERE id = ? AND user_id = ?`, active, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func DeletePlan(d *sqlx.DB, userID, id int64) error {
	res, err := d.Exec(`DELETE FROM plans WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
