package data

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"roadoccupy.local/server/internal/core"
)

const userColumns = `id, account, password_hash, name, unit, unit_short, phone, title, role, enabled, created_at, updated_at`

func scanUser(row interface{ Scan(...any) error }) (*core.User, error) {
	var u core.User
	var role string
	err := row.Scan(&u.ID, &u.Account, &u.PasswordHash, &u.Name, &u.Unit, &u.UnitShort, &u.Phone, &u.Title,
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

func UpdateUserProfile(ctx context.Context, ex Ex, id int64, name, unit, unitShort, phone string, updatedAt any) error {
	_, err := ex.ExecContext(ctx,
		`update sys_user set name = ?, unit = ?, unit_short = ?, phone = ?, updated_at = ? where id = ?`,
		name, unit, unitShort, phone, updatedAt, id)
	return err
}

// UserUnitAliasMap 读取 sys_user 已落库的单位四字别名映射（单位全称 -> 别名），
// excludeUserID 排除当前账号自身，避免把自身旧别名当作别人占用。
func UserUnitAliasMap(ctx context.Context, ex Ex, excludeUserID int64) (map[string]string, error) {
	rows, err := ex.QueryContext(ctx,
		`select unit, unit_short from sys_user where id <> ? and unit_short <> '' order by id`, excludeUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	aliases := make(map[string]string)
	for rows.Next() {
		var unit, alias string
		if err := rows.Scan(&unit, &alias); err != nil {
			return nil, err
		}
		unit = strings.TrimSpace(unit)
		alias = strings.TrimSpace(alias)
		if unit == "" || alias == "" {
			continue
		}
		if _, exists := aliases[unit]; !exists {
			aliases[unit] = alias
		}
	}
	return aliases, rows.Err()
}

// UserUnitShort 按单位全称读取 sys_user 中维护的四字别名；无对应账号或未维护时返回空串。
func UserUnitShort(ctx context.Context, ex Ex, unit string) (string, error) {
	var alias string
	err := ex.QueryRowContext(ctx,
		`select unit_short from sys_user where unit = ? and unit_short <> '' order by id limit 1`,
		strings.TrimSpace(unit)).Scan(&alias)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(alias), nil
}
