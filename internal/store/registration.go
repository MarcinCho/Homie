package store

import (
	"context"
	"database/sql"
	"time"

	"mealplan/internal/domain"
)

// CreatePendingRegistration stores a pending registration, removing any expired entry for the
// same login first. If an unexpired entry for that login already exists, it returns ErrConflict.
func (s *Store) CreatePendingRegistration(ctx context.Context, p domain.PendingRegistration, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.exec(ctx, tx, `DELETE FROM pending_registration WHERE login = ? AND expires_at <= ?`, p.Login, ts(now)); err != nil {
			return err
		}
		return s.exec(ctx, tx,
			`INSERT INTO pending_registration (login, password_hash, household_name, display_name, token_hash, expires_at, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			p.Login, p.PasswordHash, p.HouseholdName, p.DisplayName, p.TokenHash, ts(p.ExpiresAt), ts(p.CreatedAt))
	})
}

// CompleteRegistration atomically consumes a valid pending registration token and creates the
// household, admin user, and membership. Returns ErrNotFound if the token is missing or expired,
// and ErrConflict if the login is already taken in app_user.
func (s *Store) CompleteRegistration(ctx context.Context, tokenHash, householdID, userID string, now time.Time) (domain.PendingRegistration, error) {
	var p domain.PendingRegistration
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var expires, created int64
		err := tx.QueryRowContext(ctx, s.db.Rebind(
			`SELECT login, password_hash, household_name, display_name, token_hash, expires_at, created_at
			   FROM pending_registration WHERE token_hash = ?`), tokenHash).
			Scan(&p.Login, &p.PasswordHash, &p.HouseholdName, &p.DisplayName, &p.TokenHash, &expires, &created)
		if err != nil {
			return mapErr(err)
		}
		p.ExpiresAt, p.CreatedAt = fromTS(expires), fromTS(created)
		res, err := tx.ExecContext(ctx, s.db.Rebind(
			`DELETE FROM pending_registration WHERE token_hash = ? AND expires_at > ?`), tokenHash, ts(now))
		if err != nil {
			return mapErr(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if err := s.exec(ctx, tx, `INSERT INTO household (id, name, created_at) VALUES (?, ?, ?)`,
			householdID, p.HouseholdName, ts(now)); err != nil {
			return err
		}
		u := domain.User{
			ID:           userID,
			Login:        p.Login,
			PasswordHash: p.PasswordHash,
			DisplayName:  p.DisplayName,
			CreatedAt:    now,
		}
		if err := s.insertUser(ctx, tx, u); err != nil {
			return err
		}
		return s.exec(ctx, tx, `INSERT INTO membership (user_id, household_id, role) VALUES (?, ?, ?)`,
			userID, householdID, string(domain.RoleAdmin))
	})
	return p, err
}

// SetUserPassword updates a user's password hash without invalidating existing sessions.
func (s *Store) SetUserPassword(ctx context.Context, userID, passwordHash string) error {
	res, err := s.db.ExecContext(ctx, s.db.Rebind(`UPDATE app_user SET password_hash = ? WHERE id = ?`), passwordHash, userID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ResetUserPasswordByLogin updates the user's password hash and deletes all their sessions.
// Returns the user ID or ErrNotFound if the login does not exist.
func (s *Store) ResetUserPasswordByLogin(ctx context.Context, login, passwordHash string) (string, error) {
	var userID string
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, s.db.Rebind(`SELECT id FROM app_user WHERE login = ?`), login).Scan(&userID); err != nil {
			return mapErr(err)
		}
		if err := s.exec(ctx, tx, `UPDATE app_user SET password_hash = ? WHERE id = ?`, passwordHash, userID); err != nil {
			return err
		}
		return s.exec(ctx, tx, `DELETE FROM session WHERE user_id = ?`, userID)
	})
	return userID, err
}

// CreatePasswordReset stores a single-use password reset token.
func (s *Store) CreatePasswordReset(ctx context.Context, r domain.PasswordReset) error {
	return s.exec(ctx, s.db,
		`INSERT INTO password_reset (id, user_id, token_hash, expires_at) VALUES (?, ?, ?, ?)`,
		r.ID, r.UserID, r.TokenHash, ts(r.ExpiresAt))
}

// CompletePasswordReset atomically consumes a valid password reset token, updates the user's
// password hash, and deletes all sessions for that user. Returns the user ID or ErrNotFound.
func (s *Store) CompletePasswordReset(ctx context.Context, tokenHash, newPasswordHash string, now time.Time) (string, error) {
	var userID string
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var id string
		err := tx.QueryRowContext(ctx, s.db.Rebind(
			`SELECT id, user_id FROM password_reset WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?`),
			tokenHash, ts(now)).Scan(&id, &userID)
		if err != nil {
			return mapErr(err)
		}
		res, err := tx.ExecContext(ctx, s.db.Rebind(
			`UPDATE password_reset SET used_at = ? WHERE id = ? AND used_at IS NULL AND expires_at > ?`),
			ts(now), id, ts(now))
		if err != nil {
			return mapErr(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if err := s.exec(ctx, tx, `UPDATE app_user SET password_hash = ? WHERE id = ?`, newPasswordHash, userID); err != nil {
			return err
		}
		return s.exec(ctx, tx, `DELETE FROM session WHERE user_id = ?`, userID)
	})
	return userID, err
}

// OpsStats holds read-only operational counters for `homie ops`.
type OpsStats struct {
	ActiveHouseholds     int
	DisabledHouseholds   int
	Users                int
	PendingRegistrations int
	PushSubscriptions    int
}

// OpsStats queries read-only operational counters from the database.
func (s *Store) OpsStats(ctx context.Context) (OpsStats, error) {
	var out OpsStats
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM household WHERE disabled = 0`).Scan(&out.ActiveHouseholds); err != nil {
		return OpsStats{}, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM household WHERE disabled = 1`).Scan(&out.DisabledHouseholds); err != nil {
		return OpsStats{}, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_user`).Scan(&out.Users); err != nil {
		return OpsStats{}, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pending_registration`).Scan(&out.PendingRegistrations); err != nil {
		return OpsStats{}, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM push_subscription`).Scan(&out.PushSubscriptions); err != nil {
		return OpsStats{}, err
	}
	return out, nil
}
