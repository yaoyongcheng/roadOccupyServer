package data

import (
	"context"
	"database/sql"
	"errors"
)

type RefreshTokenRow struct {
	ID        int64
	UserID    int64
	TokenHash string
	Revoked   bool
}

func InsertRefreshToken(ctx context.Context, ex Ex, userID int64, hash string, expiresAt, createdAt any) error {
	_, err := ex.ExecContext(ctx,
		`insert into auth_refresh_token (user_id, token_hash, expires_at, revoked, created_at) values (?, ?, ?, false, ?)`,
		userID, hash, expiresAt, createdAt)
	return err
}

func FindRefreshTokenByHash(ctx context.Context, ex Ex, hash string) (int64, int64, bool, error) {
	var id, userID int64
	var revoked bool
	err := ex.QueryRowContext(ctx,
		`select id, user_id, revoked from auth_refresh_token where token_hash = ?`, hash).
		Scan(&id, &userID, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	return id, userID, revoked, err
}

func RefreshTokenValidity(ctx context.Context, ex Ex, hash string) (userID int64, revoked bool, expiresAt sql.NullTime, found bool, err error) {
	row := ex.QueryRowContext(ctx,
		`select user_id, revoked, expires_at from auth_refresh_token where token_hash = ?`, hash)
	err = row.Scan(&userID, &revoked, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, sql.NullTime{}, false, nil
	}
	if err != nil {
		return 0, false, sql.NullTime{}, false, err
	}
	return userID, revoked, expiresAt, true, nil
}

func RevokeRefreshTokenByHash(ctx context.Context, ex Ex, hash string) error {
	_, err := ex.ExecContext(ctx, `update auth_refresh_token set revoked = true where token_hash = ?`, hash)
	return err
}

func RevokeRefreshTokensOfUser(ctx context.Context, ex Ex, userID int64) error {
	_, err := ex.ExecContext(ctx, `update auth_refresh_token set revoked = true where user_id = ? and revoked = false`, userID)
	return err
}
