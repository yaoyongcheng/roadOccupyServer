package data

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"roadoccupy.local/server/internal/core"
)

const userColumns = `id, project_code, account, password_hash, name, unit, unit_short, phone, title, role, enabled, created_at, updated_at`

func scanUser(row interface{ Scan(...any) error }) (*core.User, error) {
	var u core.User
	var role string
	err := row.Scan(&u.ID, &u.ProjectCode, &u.Account, &u.PasswordHash, &u.Name, &u.Unit, &u.UnitShort, &u.Phone, &u.Title,
		&role, &u.Enabled, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	u.Role = core.Role(role)
	return &u, nil
}

// FindUserByAccount 在当前请求项目内按登录账号查找（账号在项目内唯一）。
func FindUserByAccount(ctx context.Context, ex Ex, account string) (*core.User, error) {
	return FindUserByAccountInProject(ctx, ex, projectCode(ctx), account)
}

// FindUserByAccountInProject 在指定项目内按登录账号查找。
func FindUserByAccountInProject(ctx context.Context, ex Ex, code, account string) (*core.User, error) {
	row := ex.QueryRowContext(ctx,
		`select `+userColumns+` from sys_user where project_code = ? and account = ? limit 1`, code, account)
	user, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return user, err
}

// FindUserByAccountGlobal 跨项目按登录账号查找，用于登录时识别账号是否属于其它项目。
// 同名账号跨项目存在时优先返回超级管理员，保证超管可在任意启用项目登录管理台。
func FindUserByAccountGlobal(ctx context.Context, ex Ex, account string) (*core.User, error) {
	row := ex.QueryRowContext(ctx,
		`select `+userColumns+` from sys_user where account = ?
		 order by (role = 'SUPER_ADMIN') desc, id asc limit 1`, account)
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

// FindUserByIDInProject 在当前请求项目内按主键查找账号，管理台按 ID 操作时使用，
// 避免通过其它项目的账号 ID 越权查看或修改账号。
func FindUserByIDInProject(ctx context.Context, ex Ex, id int64) (*core.User, error) {
	row := ex.QueryRowContext(ctx,
		`select `+userColumns+` from sys_user where id = ? and project_code = ?`, id, projectCode(ctx))
	user, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return user, err
}

func UpdateUserProfile(ctx context.Context, ex Ex, id int64, name, unit, unitShort, phone string, updatedAt any) error {
	_, err := ex.ExecContext(ctx,
		`update sys_user set name = ?, unit = ?, unit_short = ?, phone = ?, updated_at = ? where id = ? and project_code = ?`,
		name, unit, unitShort, phone, updatedAt, id, projectCode(ctx))
	return err
}

// UserUnitAliasMap 读取 sys_user 已落库的单位四字别名映射（单位全称 -> 别名），
// excludeUserID 排除当前账号自身，避免把自身旧别名当作别人占用。
func UserUnitAliasMap(ctx context.Context, ex Ex, excludeUserID int64) (map[string]string, error) {
	rows, err := ex.QueryContext(ctx,
		`select unit, unit_short from sys_user where project_code = ? and id <> ? and unit_short <> '' order by id`, projectCode(ctx), excludeUserID)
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
		`select unit_short from sys_user where project_code = ? and unit = ? and unit_short <> '' order by id limit 1`,
		projectCode(ctx), strings.TrimSpace(unit)).Scan(&alias)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(alias), nil
}
