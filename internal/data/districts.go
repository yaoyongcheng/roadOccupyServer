package data

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
)

/* --------------------------- 地图道路划片区管理 --------------------------- */

// DistrictFilter 道路片区列表筛选：关键字（名称 / 说明）+ 绑定账号 + 分页。
type DistrictFilter struct {
	Keyword   string
	AccountID *int64
	Page      int
	Size      int
}

const districtColumns = `id, name, description, color, created_at, updated_at`

func scanDistrict(row interface{ Scan(...any) error }) (*core.RoadDistrictVO, error) {
	var district core.RoadDistrictVO
	var createdAt, updatedAt time.Time
	if err := row.Scan(&district.ID, &district.Name, &district.Description, &district.Color,
		&createdAt, &updatedAt); err != nil {
		return nil, err
	}
	district.CreatedAt = core.Stamp(createdAt)
	district.UpdatedAt = core.Stamp(updatedAt)
	district.RoadIDs = make([]string, 0)
	district.Roads = make([]core.DistrictRoadVO, 0)
	district.AccountIDs = make([]int64, 0)
	district.Accounts = make([]core.DistrictAccountVO, 0)
	return &district, nil
}

func buildDistrictWhere(filter DistrictFilter) (string, []any) {
	clauses := make([]string, 0, 2)
	args := make([]any, 0, 5)
	if keyword := strings.ToLower(strings.TrimSpace(filter.Keyword)); keyword != "" {
		like := "%" + keyword + "%"
		clauses = append(clauses, "(lower(d.name) like ? or lower(d.description) like ?)")
		args = append(args, like, like)
	}
	if filter.AccountID != nil {
		clauses = append(clauses,
			"exists (select 1 from road_district_user rdu where rdu.district_id = d.id and rdu.user_id = ?)")
		args = append(args, *filter.AccountID)
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " where " + strings.Join(clauses, " and "), args
}

// ListDistricts 分页查询道路片区（按 id 正序），附带道路范围与绑定账号。
func ListDistricts(ctx context.Context, ex Ex, filter DistrictFilter) ([]*core.RoadDistrictVO, int64, error) {
	where, args := buildDistrictWhere(filter)
	var total int64
	if err := ex.QueryRowContext(ctx, `select count(*) from road_district d`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	list := make([]*core.RoadDistrictVO, 0, filter.Size)
	if total == 0 {
		return list, total, nil
	}
	queryArgs := append(append([]any{}, args...), filter.Size, filter.Page*filter.Size)
	rows, err := ex.QueryContext(ctx,
		`select d.id, d.name, d.description, d.color, d.created_at, d.updated_at
		 from road_district d`+where+` order by d.id asc limit ? offset ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		district, err := scanDistrict(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, district)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := loadDistrictRelations(ctx, ex, list); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// FindDistrictByID 按 id 查询道路片区（含道路范围与绑定账号），不存在返回 nil。
func FindDistrictByID(ctx context.Context, ex Ex, id int64) (*core.RoadDistrictVO, error) {
	district, err := scanDistrict(ex.QueryRowContext(ctx,
		`select `+districtColumns+` from road_district where id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := loadDistrictRelations(ctx, ex, []*core.RoadDistrictVO{district}); err != nil {
		return nil, err
	}
	return district, nil
}

// DistrictNameExists 判断是否存在同名片区（不区分大小写），excludeID 用于编辑时排除自身。
func DistrictNameExists(ctx context.Context, ex Ex, name string, excludeID int64) (bool, error) {
	var count int
	err := ex.QueryRowContext(ctx,
		`select count(*) from road_district where lower(name) = lower(?) and id <> ?`,
		strings.TrimSpace(name), excludeID).Scan(&count)
	return count > 0, err
}

func InsertDistrict(ctx context.Context, ex Ex, name, description, color string, now time.Time) (int64, error) {
	res, err := ex.ExecContext(ctx,
		`insert into road_district (name, description, color, created_at, updated_at) values (?, ?, ?, ?, ?)`,
		name, description, color, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateDistrict(ctx context.Context, ex Ex, id int64, name, description, color string, now time.Time) error {
	_, err := ex.ExecContext(ctx,
		`update road_district set name = ?, description = ?, color = ?, updated_at = ? where id = ?`,
		name, description, color, now, id)
	return err
}

func DeleteDistrict(ctx context.Context, ex Ex, id int64) error {
	_, err := ex.ExecContext(ctx, `delete from road_district where id = ?`, id)
	return err
}

// ReplaceDistrictRoads 覆盖片区道路范围（调用方负责事务与道路归属校验）。
func ReplaceDistrictRoads(ctx context.Context, ex Ex, districtID int64, featureIDs []string, now time.Time) error {
	if _, err := ex.ExecContext(ctx, `delete from road_district_road where district_id = ?`, districtID); err != nil {
		return err
	}
	for _, featureID := range featureIDs {
		if _, err := ex.ExecContext(ctx,
			`insert into road_district_road (district_id, feature_id, created_at) values (?, ?, ?)`,
			districtID, featureID, now); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceDistrictAccounts 覆盖片区绑定账号（调用方负责事务与账号角色校验）。
func ReplaceDistrictAccounts(ctx context.Context, ex Ex, districtID int64, userIDs []int64, now time.Time) error {
	if _, err := ex.ExecContext(ctx, `delete from road_district_user where district_id = ?`, districtID); err != nil {
		return err
	}
	for _, userID := range userIDs {
		if _, err := ex.ExecContext(ctx,
			`insert into road_district_user (district_id, user_id, created_at) values (?, ?, ?)`,
			districtID, userID, now); err != nil {
			return err
		}
	}
	return nil
}

func DistrictAccountBound(ctx context.Context, ex Ex, districtID, userID int64) (bool, error) {
	var count int
	err := ex.QueryRowContext(ctx,
		`select count(*) from road_district_user where district_id = ? and user_id = ?`,
		districtID, userID).Scan(&count)
	return count > 0, err
}

func InsertDistrictAccount(ctx context.Context, ex Ex, districtID, userID int64, now time.Time) error {
	_, err := ex.ExecContext(ctx,
		`insert into road_district_user (district_id, user_id, created_at) values (?, ?, ?)`,
		districtID, userID, now)
	return err
}

func DeleteDistrictAccount(ctx context.Context, ex Ex, districtID, userID int64) error {
	_, err := ex.ExecContext(ctx,
		`delete from road_district_user where district_id = ? and user_id = ?`, districtID, userID)
	return err
}

// DistrictRoadOwners 查询给定道路已被哪些「其它片区」占用（feature_id → 片区名称）。
// 保留作历史查询辅助：边界道路现在允许同时归属多个片区，服务层不再用其拦截保存。
func DistrictRoadOwners(ctx context.Context, ex Ex, excludeDistrictID int64, featureIDs []string) (map[string]string, error) {
	result := make(map[string]string)
	if len(featureIDs) == 0 {
		return result, nil
	}
	placeholders := make([]string, 0, len(featureIDs))
	args := make([]any, 0, len(featureIDs)+1)
	args = append(args, excludeDistrictID)
	for _, featureID := range featureIDs {
		placeholders = append(placeholders, "?")
		args = append(args, featureID)
	}
	rows, err := ex.QueryContext(ctx,
		`select rdr.feature_id, d.name
		 from road_district_road rdr
		 join road_district d on d.id = rdr.district_id
		 where rdr.district_id <> ? and rdr.feature_id in (`+strings.Join(placeholders, ", ")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var featureID, districtName string
		if err := rows.Scan(&featureID, &districtName); err != nil {
			return nil, err
		}
		result[featureID] = districtName
	}
	return result, rows.Err()
}

// loadDistrictRelations 批量补齐片区的道路范围（含道路名称）与绑定账号。
func loadDistrictRelations(ctx context.Context, ex Ex, districts []*core.RoadDistrictVO) error {
	if len(districts) == 0 {
		return nil
	}
	byID := make(map[int64]*core.RoadDistrictVO, len(districts))
	ids := make([]any, 0, len(districts))
	placeholders := make([]string, 0, len(districts))
	for _, district := range districts {
		byID[district.ID] = district
		ids = append(ids, district.ID)
		placeholders = append(placeholders, "?")
	}
	in := strings.Join(placeholders, ", ")

	roadRows, err := ex.QueryContext(ctx,
		`select rdr.district_id, rdr.feature_id, coalesce(r.name, ''), coalesce(r.area, '')
		 from road_district_road rdr
		 left join road r on r.feature_id = rdr.feature_id
		 where rdr.district_id in (`+in+`)
		 order by rdr.district_id asc, coalesce(r.sort_no, 2147483647) asc, rdr.feature_id asc`, ids...)
	if err != nil {
		return err
	}
	defer roadRows.Close()
	for roadRows.Next() {
		var districtID int64
		var road core.DistrictRoadVO
		if err := roadRows.Scan(&districtID, &road.FeatureID, &road.Name, &road.Area); err != nil {
			return err
		}
		if district, ok := byID[districtID]; ok {
			district.RoadIDs = append(district.RoadIDs, road.FeatureID)
			district.Roads = append(district.Roads, road)
		}
	}
	if err := roadRows.Err(); err != nil {
		return err
	}

	accountRows, err := ex.QueryContext(ctx,
		`select rdu.district_id, u.id, u.account, u.name, u.role,
		        coalesce(r.name, u.role), coalesce(nullif(r.base_role, ''), u.role), u.enabled
		 from road_district_user rdu
		 join sys_user u on u.id = rdu.user_id
		 left join sys_role r on r.code = u.role
		 where rdu.district_id in (`+in+`)
		 order by rdu.district_id asc, u.id asc`, ids...)
	if err != nil {
		return err
	}
	defer accountRows.Close()
	for accountRows.Next() {
		var districtID int64
		var account core.DistrictAccountVO
		if err := accountRows.Scan(&districtID, &account.ID, &account.Account, &account.Name,
			&account.Role, &account.RoleLabel, &account.BaseRole, &account.Enabled); err != nil {
			return err
		}
		if district, ok := byID[districtID]; ok {
			district.AccountIDs = append(district.AccountIDs, account.ID)
			district.Accounts = append(district.Accounts, account)
		}
	}
	if err := accountRows.Err(); err != nil {
		return err
	}

	for _, district := range districts {
		district.RoadCount = len(district.RoadIDs)
		district.AccountCount = len(district.AccountIDs)
	}
	return nil
}
