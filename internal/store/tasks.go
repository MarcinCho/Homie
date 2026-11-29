package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"mealplan/internal/domain"
)

const taskCols = `id, household_id, title, description, assignee_id, due_date, priority, category,
	recurrence_interval, recurrence_unit, status, done_at, done_by, created_at, updated_at, created_by`

func nullableInt(n int) any {
	if n <= 0 {
		return nil
	}
	return n
}

func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return ts(*t)
}

func scanTask(r scanner) (domain.Task, error) {
	var t domain.Task
	var assignee, due, priority, category, recUnit, status, doneBy, createdBy sql.NullString
	var recInterval, doneAt sql.NullInt64
	var createdAt, updatedAt int64
	if err := r.Scan(
		&t.ID, &t.HouseholdID, &t.Title, &t.Description,
		&assignee, &due, &priority, &category,
		&recInterval, &recUnit, &status, &doneAt, &doneBy,
		&createdAt, &updatedAt, &createdBy,
	); err != nil {
		return domain.Task{}, mapErr(err)
	}
	t.AssigneeID = assignee.String
	t.DueDate = due.String
	t.Priority = domain.TaskPriority(priority.String)
	t.Category = domain.TaskCategory(category.String)
	if recInterval.Valid {
		t.RecurrenceInterval = int(recInterval.Int64)
	}
	t.RecurrenceUnit = domain.RecurrenceUnit(recUnit.String)
	t.Status = domain.TaskStatus(status.String)
	if doneAt.Valid {
		tm := fromTS(doneAt.Int64)
		t.DoneAt = &tm
	}
	t.DoneBy = doneBy.String
	t.CreatedAt = fromTS(createdAt)
	t.UpdatedAt = fromTS(updatedAt)
	t.CreatedBy = createdBy.String
	return t, nil
}

// checkTaskAssignee weryfikuje w transakcji, że przypisany wykonawca należy do gospodarstwa.
func (s *Store) checkTaskAssignee(ctx context.Context, tx *sql.Tx, householdID, assigneeID string) error {
	if assigneeID == "" {
		return nil
	}
	var n int
	if err := tx.QueryRowContext(ctx, s.db.Rebind(`SELECT COUNT(*) FROM membership WHERE user_id = ? AND household_id = ?`), assigneeID, householdID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// IsHouseholdMember sprawdza, czy użytkownik jest członkiem wskazanego gospodarstwa.
func (s *Store) IsHouseholdMember(ctx context.Context, householdID, userID string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, s.db.Rebind(`SELECT COUNT(*) FROM membership WHERE user_id = ? AND household_id = ?`), userID, householdID).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *Store) insertTaskTx(ctx context.Context, tx *sql.Tx, t domain.Task) error {
	if err := s.checkTaskAssignee(ctx, tx, t.HouseholdID, t.AssigneeID); err != nil {
		return err
	}
	return s.exec(ctx, tx, `INSERT INTO task (`+taskCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.HouseholdID, t.Title, t.Description,
		nullable(t.AssigneeID), nullable(t.DueDate), string(t.Priority), string(t.Category),
		nullableInt(t.RecurrenceInterval), nullable(string(t.RecurrenceUnit)), string(t.Status),
		nullableTime(t.DoneAt), nullable(t.DoneBy),
		ts(t.CreatedAt), ts(t.UpdatedAt), nullable(t.CreatedBy),
	)
}

func (s *Store) updateTaskTx(ctx context.Context, tx *sql.Tx, t domain.Task) error {
	if err := s.checkTaskAssignee(ctx, tx, t.HouseholdID, t.AssigneeID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, s.db.Rebind(
		`UPDATE task SET title = ?, description = ?, assignee_id = ?, due_date = ?, priority = ?, category = ?,
			recurrence_interval = ?, recurrence_unit = ?, status = ?, done_at = ?, done_by = ?, updated_at = ?
		WHERE id = ? AND household_id = ?`),
		t.Title, t.Description, nullable(t.AssigneeID), nullable(t.DueDate), string(t.Priority), string(t.Category),
		nullableInt(t.RecurrenceInterval), nullable(string(t.RecurrenceUnit)), string(t.Status),
		nullableTime(t.DoneAt), nullable(t.DoneBy), ts(t.UpdatedAt),
		t.ID, t.HouseholdID,
	)
	if err != nil {
		return mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// InsertTask zapisuje nowe zadanie w bazie.
func (s *Store) InsertTask(ctx context.Context, t domain.Task) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return s.insertTaskTx(ctx, tx, t)
	})
}

// TaskByID zwraca zadanie należące do podanego gospodarstwa albo ErrNotFound.
func (s *Store) TaskByID(ctx context.Context, householdID, id string) (domain.Task, error) {
	return scanTask(s.db.QueryRowContext(ctx, s.db.Rebind(
		`SELECT `+taskCols+` FROM task WHERE id = ? AND household_id = ?`), id, householdID))
}

// UpdateTask aktualizuje zadanie należące do podanego gospodarstwa.
func (s *Store) UpdateTask(ctx context.Context, t domain.Task) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return s.updateTaskTx(ctx, tx, t)
	})
}

// CompleteTask oznacza zadanie jako ukończone i opcjonalnie tworzy następną instancję
// zadania cyklicznego w tej samej transakcji.
func (s *Store) CompleteTask(ctx context.Context, done domain.Task, next *domain.Task) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.updateTaskTx(ctx, tx, done); err != nil {
			return err
		}
		if next != nil {
			if err := s.insertTaskTx(ctx, tx, *next); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteTask usuwa zadanie należące do podanego gospodarstwa.
func (s *Store) DeleteTask(ctx context.Context, householdID, id string) error {
	res, err := s.db.ExecContext(ctx, s.db.Rebind(`DELETE FROM task WHERE id = ? AND household_id = ?`), id, householdID)
	if err != nil {
		return mapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListTasks zwraca listę zadań gospodarstwa spełniających filtry, posortowaną po due_date
// (puste na końcu) rosnąco, a następnie po created_at malejąco.
func (s *Store) ListTasks(ctx context.Context, householdID string, f domain.TaskFilter) ([]domain.Task, error) {
	var conds []string
	var args []any

	conds = append(conds, `household_id = ?`)
	args = append(args, householdID)

	if f.Overdue {
		conds = append(conds, `status = ?`, `due_date IS NOT NULL`, `due_date < ?`)
		args = append(args, string(domain.TaskStatusOpen), f.Today)
	} else {
		status := f.Status
		if status == "" {
			status = string(domain.TaskStatusOpen)
		}
		if status != "all" {
			conds = append(conds, `status = ?`)
			args = append(args, status)
		}
	}

	if f.AssigneeID != "" {
		conds = append(conds, `assignee_id = ?`)
		args = append(args, f.AssigneeID)
	}
	if f.Category != "" {
		conds = append(conds, `category = ?`)
		args = append(args, f.Category)
	}
	if f.DueBefore != "" {
		conds = append(conds, `due_date IS NOT NULL`, `due_date < ?`)
		args = append(args, f.DueBefore)
	}

	q := `SELECT ` + taskCols + ` FROM task WHERE ` + strings.Join(conds, ` AND `) +
		` ORDER BY CASE WHEN due_date IS NULL THEN 1 ELSE 0 END ASC, due_date ASC, created_at DESC`

	rows, err := s.db.QueryContext(ctx, s.db.Rebind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
