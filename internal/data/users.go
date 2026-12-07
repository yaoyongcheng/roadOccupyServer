package data

import (
	"context"
	"database/sql"
	"errors"

	"roadoccupy.local/server/internal/core"
)

const userColumns = `id, account, password_hash, name, unit, phone, title, role, enabled, created_at, updated_at`

func scanUser(row interface{ Scan(...any) error }) (*core.User, error) {
	var u core.User
	var role string
	err := row.Scan(&u.ID, &u.Account, &u.PasswordHash, &u.Name, &u.Unit, &u.Phone, &u.Title,
		&role, &u.Enabled, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	u.Role = core.Role(role)
	return &u, nil
}

func FindUserByAccount(ctx context.Context, ex Ex, account string) (*core.User, error) {
	row := ex.QueryRowContext(ctx, `select `+userColumns+` from sys_user where account = ?`, account)
	user, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return user, err
}

func FindUserByID(ctx context.Context, ex Ex, id int64) (*core.User, error) {
	row := ex.QueryRowContext(ctx, `select `+userColumns+` from sys_user where id = ?`, id)
	user, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return user, err
}

func UpdateUserProfile(ctx context.Context, ex Ex, id int64, name, unit, phone string, updatedAt any) error {
	_, err := ex.ExecContext(ctx,
		`update sys_user set name = ?, unit = ?, phone = ?, updated_at = ? where id = ?`,
		name, unit, phone, updatedAt, id)
	return err
}
