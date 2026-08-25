package identity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) CreateUserWithSession(ctx context.Context, user User, session Session) error {
	return r.withTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (id,email,password_hash,display_name,timezone,language,default_currency,date_format,token_version,created_at,updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10)`,
			user.ID, user.Email, user.PasswordHash, user.DisplayName, user.Timezone, user.Language, user.DefaultCurrency, user.DateFormat, user.TokenVersion, user.CreatedAt)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrEmailExists
			}
			return err
		}
		if err := insertDefaultCategories(ctx, tx, user.ID); err != nil {
			return err
		}
		return insertSession(ctx, tx, session)
	})
}

func insertDefaultCategories(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error {
	income := []string{"Salary", "Bonus", "Overtime", "Freelance", "Business", "Investment", "Interest", "Dividend", "Rental", "Gift", "Other Income"}
	expense := []string{"Food", "Transportation", "Housing", "Utilities", "Internet", "Phone", "Health", "Education", "Shopping", "Entertainment", "Travel", "Insurance", "Family", "Pet", "Debt", "Investment", "Subscription", "Tax", "Gift", "Charity", "Other"}
	for _, name := range income {
		if _, err := tx.Exec(ctx, `INSERT INTO categories (user_id,kind,name,is_builtin) VALUES ($1,'income',$2,true) ON CONFLICT (user_id,kind,name) DO NOTHING`, userID, name); err != nil {
			return err
		}
	}
	for _, name := range expense {
		if _, err := tx.Exec(ctx, `INSERT INTO categories (user_id,kind,name,is_builtin) VALUES ($1,'expense',$2,true) ON CONFLICT (user_id,kind,name) DO NOTHING`, userID, name); err != nil {
			return err
		}
	}
	return nil
}

func (r *PostgresRepository) FindUserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(r.pool.QueryRow(ctx, `
		SELECT id,email,password_hash,display_name,timezone,language,default_currency,date_format,token_version,created_at
		FROM users WHERE lower(email)=lower($1) AND deleted_at IS NULL`, email))
}

func (r *PostgresRepository) CreateSessionWithLogin(ctx context.Context, session Session, attempt LoginAttempt) error {
	return r.withTx(ctx, func(tx pgx.Tx) error {
		if err := insertSession(ctx, tx, session); err != nil {
			return err
		}
		return insertLoginAttempt(ctx, tx, attempt)
	})
}

func (r *PostgresRepository) RecordLoginAttempt(ctx context.Context, attempt LoginAttempt) error {
	return insertLoginAttempt(ctx, r.pool, attempt)
}

func (r *PostgresRepository) RotateSession(ctx context.Context, oldHash, newHash []byte, expiresAt, now time.Time) (User, Session, error) {
	var resultUser User
	var resultSession Session
	var terminalErr error
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		var revokedAt *time.Time
		var currentExpiry time.Time
		err := tx.QueryRow(ctx, `
			SELECT s.id,s.user_id,s.token_family_id,s.expires_at,s.revoked_at,
			       u.email,u.password_hash,u.display_name,u.timezone,u.language,u.default_currency,u.date_format,u.token_version,u.created_at
			FROM sessions s JOIN users u ON u.id=s.user_id
			WHERE s.refresh_token_hash=$1 AND u.deleted_at IS NULL
			FOR UPDATE`, oldHash).Scan(
			&resultSession.ID, &resultSession.UserID, &resultSession.TokenFamilyID, &currentExpiry, &revokedAt,
			&resultUser.Email, &resultUser.PasswordHash, &resultUser.DisplayName, &resultUser.Timezone, &resultUser.Language,
			&resultUser.DefaultCurrency, &resultUser.DateFormat, &resultUser.TokenVersion, &resultUser.CreatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidRefresh
		}
		if err != nil {
			return err
		}
		resultUser.ID = resultSession.UserID
		if revokedAt != nil {
			if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=COALESCE(revoked_at,$1),revoke_reason='refresh_reuse' WHERE token_family_id=$2`, now, resultSession.TokenFamilyID); err != nil {
				return err
			}
			terminalErr = ErrRefreshReused
			return nil
		}
		if !currentExpiry.After(now) {
			if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=$1,revoke_reason='expired' WHERE id=$2`, now, resultSession.ID); err != nil {
				return err
			}
			terminalErr = ErrInvalidRefresh
			return nil
		}
		commandTag, err := tx.Exec(ctx, `UPDATE sessions SET refresh_token_hash=$1,expires_at=$2,last_used_at=$3 WHERE id=$4 AND revoked_at IS NULL`, newHash, expiresAt, now, resultSession.ID)
		if err != nil {
			return err
		}
		if commandTag.RowsAffected() != 1 {
			return ErrInvalidRefresh
		}
		resultSession.RefreshTokenHash = newHash
		resultSession.ExpiresAt = expiresAt
		return nil
	})
	if err == nil && terminalErr != nil {
		err = terminalErr
	}
	return resultUser, resultSession, err
}

func (r *PostgresRepository) RevokeSession(ctx context.Context, hash []byte, now time.Time, reason string) error {
	_, err := r.pool.Exec(ctx, `UPDATE sessions SET revoked_at=COALESCE(revoked_at,$1),revoke_reason=COALESCE(revoke_reason,$2) WHERE refresh_token_hash=$3`, now, reason, hash)
	return err
}

func (r *PostgresRepository) RevokeAllSessions(ctx context.Context, userID uuid.UUID, now time.Time, reason string) error {
	_, err := r.pool.Exec(ctx, `UPDATE sessions SET revoked_at=COALESCE(revoked_at,$1),revoke_reason=COALESCE(revoke_reason,$2) WHERE user_id=$3`, now, reason, userID)
	return err
}

func (r *PostgresRepository) GetUser(ctx context.Context, userID uuid.UUID) (User, error) {
	return scanUser(r.pool.QueryRow(ctx, `
		SELECT id,email,password_hash,display_name,timezone,language,default_currency,date_format,token_version,created_at
		FROM users WHERE id=$1 AND deleted_at IS NULL`, userID))
}

func (r *PostgresRepository) SessionActive(ctx context.Context, sessionID, userID uuid.UUID, now time.Time) (bool, error) {
	var active bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE id=$1 AND user_id=$2 AND revoked_at IS NULL AND expires_at>$3)`, sessionID, userID, now).Scan(&active)
	return active, err
}

func (r *PostgresRepository) ChangePassword(ctx context.Context, userID uuid.UUID, passwordHash string, now time.Time) error {
	return r.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE users SET password_hash=$1,token_version=token_version+1,updated_at=$2 WHERE id=$3 AND deleted_at IS NULL`, passwordHash, now, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrUserNotFound
		}
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=COALESCE(revoked_at,$1),revoke_reason=COALESCE(revoke_reason,'password_change') WHERE user_id=$2`, now, userID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit_logs(user_id,actor_user_id,action,resource_type,resource_id) VALUES($1,$1,'identity.password_change','user',$1)`, userID)
		return err
	})
}
func (r *PostgresRepository) ListSessions(ctx context.Context, userID uuid.UUID, now time.Time) ([]SessionInfo, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,COALESCE(user_agent,''),created_at,last_used_at,expires_at FROM sessions WHERE user_id=$1 AND revoked_at IS NULL AND expires_at>$2 ORDER BY last_used_at DESC,id`, userID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []SessionInfo{}
	for rows.Next() {
		var item SessionInfo
		if err := rows.Scan(&item.ID, &item.UserAgent, &item.CreatedAt, &item.LastUsedAt, &item.ExpiresAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
func (r *PostgresRepository) RevokeSessionByID(ctx context.Context, userID, sessionID uuid.UUID, now time.Time, reason string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE sessions SET revoked_at=COALESCE(revoked_at,$1),revoke_reason=COALESCE(revoke_reason,$2) WHERE user_id=$3 AND id=$4 AND revoked_at IS NULL`, now, reason, userID, sessionID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidAccess
	}
	return nil
}
func (r *PostgresRepository) DeleteUser(ctx context.Context, userID uuid.UUID, replacementHash string, now time.Time) error {
	return r.withTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE users SET email='deleted+'||id::text||'@invalid.local',display_name='Deleted user',password_hash=$1,token_version=token_version+1,deleted_at=$2,updated_at=$2 WHERE id=$3 AND deleted_at IS NULL`, replacementHash, now, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrUserNotFound
		}
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=COALESCE(revoked_at,$1),revoke_reason=COALESCE(revoke_reason,'account_deleted') WHERE user_id=$2`, now, userID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit_logs(user_id,actor_user_id,action,resource_type,resource_id,metadata) VALUES($1,$1,'identity.account_delete','user',$1,jsonb_build_object('mode','soft_delete_retained_financial_records'))`, userID)
		return err
	})
}

func (r *PostgresRepository) CreatePasswordReset(ctx context.Context, email string, tokenHash []byte, expiresAt, now time.Time) (string, error) {
	var recipient string
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		var userID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id,email FROM users WHERE lower(email)=lower($1) AND deleted_at IS NULL`, email).Scan(&userID, &recipient); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				recipient = ""
				return nil
			}
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE password_reset_tokens SET used_at=$1 WHERE user_id=$2 AND used_at IS NULL`, now, userID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO password_reset_tokens(user_id,token_hash,expires_at,created_at) VALUES($1,$2,$3,$4)`, userID, tokenHash, expiresAt, now)
		return err
	})
	return recipient, err
}

func (r *PostgresRepository) ConsumePasswordReset(ctx context.Context, tokenHash []byte, passwordHash string, now time.Time) error {
	return r.withTx(ctx, func(tx pgx.Tx) error {
		var tokenID, userID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id,user_id FROM password_reset_tokens WHERE token_hash=$1 AND used_at IS NULL AND expires_at>$2 FOR UPDATE`, tokenHash, now).Scan(&tokenID, &userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidRefresh
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE password_reset_tokens SET used_at=$1 WHERE id=$2`, now, tokenID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash=$1,token_version=token_version+1,updated_at=$2 WHERE id=$3 AND deleted_at IS NULL`, passwordHash, now, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=COALESCE(revoked_at,$1),revoke_reason=COALESCE(revoke_reason,'password_reset') WHERE user_id=$2`, now, userID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit_logs(user_id,actor_user_id,action,resource_type,resource_id) VALUES($1,$1,'identity.password_reset','user',$1)`, userID)
		return err
	})
}

func (r *PostgresRepository) CreateEmailVerification(ctx context.Context, userID uuid.UUID, tokenHash []byte, expiresAt, now time.Time) (string, error) {
	var recipient string
	err := r.withTx(ctx, func(tx pgx.Tx) error {
		var verifiedAt *time.Time
		if err := tx.QueryRow(ctx, `SELECT email,email_verified_at FROM users WHERE id=$1 AND deleted_at IS NULL`, userID).Scan(&recipient, &verifiedAt); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrUserNotFound
			}
			return err
		}
		if verifiedAt != nil {
			recipient = ""
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE email_verification_tokens SET used_at=$1 WHERE user_id=$2 AND used_at IS NULL`, now, userID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO email_verification_tokens(user_id,token_hash,expires_at,created_at) VALUES($1,$2,$3,$4)`, userID, tokenHash, expiresAt, now)
		return err
	})
	return recipient, err
}

func (r *PostgresRepository) ConsumeEmailVerification(ctx context.Context, tokenHash []byte, now time.Time) error {
	return r.withTx(ctx, func(tx pgx.Tx) error {
		var tokenID, userID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id,user_id FROM email_verification_tokens WHERE token_hash=$1 AND used_at IS NULL AND expires_at>$2 FOR UPDATE`, tokenHash, now).Scan(&tokenID, &userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidRefresh
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE email_verification_tokens SET used_at=$1 WHERE id=$2`, now, tokenID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET email_verified_at=COALESCE(email_verified_at,$1),updated_at=$1 WHERE id=$2 AND deleted_at IS NULL`, now, userID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit_logs(user_id,actor_user_id,action,resource_type,resource_id) VALUES($1,$1,'identity.email_verified','user',$1)`, userID)
		return err
	})
}

type rowScanner interface {
	Scan(...any) error
}

func scanUser(row rowScanner) (User, error) {
	var user User
	err := row.Scan(&user.ID, &user.Email, &user.PasswordHash, &user.DisplayName, &user.Timezone, &user.Language, &user.DefaultCurrency, &user.DateFormat, &user.TokenVersion, &user.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("scan user: %w", err)
	}
	return user, nil
}

type sessionExecer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func insertSession(ctx context.Context, execer sessionExecer, session Session) error {
	_, err := execer.Exec(ctx, `
		INSERT INTO sessions (id,user_id,refresh_token_hash,token_family_id,user_agent,ip_hash,expires_at,created_at,last_used_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$8)`,
		session.ID, session.UserID, session.RefreshTokenHash, session.TokenFamilyID, session.UserAgent, session.IPHash, session.ExpiresAt, session.CreatedAt)
	return err
}

func insertLoginAttempt(ctx context.Context, execer sessionExecer, attempt LoginAttempt) error {
	_, err := execer.Exec(ctx, `
		INSERT INTO login_history (user_id,email_normalized,succeeded,failure_code,user_agent,ip_hash,occurred_at)
		VALUES ($1,$2,$3,NULLIF($4,''),NULLIF($5,''),$6,$7)`,
		attempt.UserID, attempt.EmailNormalized, attempt.Succeeded, attempt.FailureCode, attempt.UserAgent, attempt.IPHash, attempt.OccurredAt)
	return err
}

func (r *PostgresRepository) withTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
