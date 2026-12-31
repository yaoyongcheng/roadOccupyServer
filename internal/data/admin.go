package data

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
)

/* ------------------------------- 账号管理 ------------------------------- */

type AdminAccountFilter struct {
	Keyword string
	Role    string
	// BaseRole 按生效的基础角色筛选（自定义角色按 sys_role.base_role 归类）
	BaseRole string
	Enabled  *bool
	Page     int
	Size     int
}

func adminAccountWhere(ctx context.Context, filter AdminAccountFilter) (string, []any) {
	clauses := make([]string, 0, 5)
	args := make([]any, 0, 10)
	clauses = append(clauses, "sys_user.project_code = ?")
	args = append(args, projectCode(ctx))
	if keyword := strings.ToLower(strings.TrimSpace(filter.Keyword)); keyword != "" {
		like := "%" + keyword + "%"
		clauses = append(clauses,
			"(lower(account) like ? or lower(name) like ? or lower(unit) like ? or lower(phone) like ? or lower(title) like ?)")
		for i := 0; i < 5; i++ {
			args = append(args, like)
		}
	}
	if role := strings.TrimSpace(filter.Role); role != "" {
		clauses = append(clauses, "role = ?")
		args = append(args, role)
	}
	if baseRole := strings.TrimSpace(filter.BaseRole); baseRole != "" {
		clauses = append(clauses,
			"(sys_user.role = ? or exists (select 1 from sys_role sr where sr.code = sys_user.role and sr.base_role = ?))")
		args = append(args, baseRole, baseRole)
	}
	if filter.Enabled != nil {
		clauses = append(clauses, "enabled = ?")
		args = append(args, *filter.Enabled)
	}
	return " where " + strings.Join(clauses, " and "), args
}

// ListAdminAccounts 分页查询账号，按 id 倒序（新账号在前）。
func ListAdminAccounts(ctx context.Context, ex Ex, filter AdminAccountFilter) ([]*core.User, int64, error) {
	where, args := adminAccountWhere(ctx, filter)
	var total int64
	if err := ex.QueryRowContext(ctx, `select count(*) from sys_user`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	list := make([]*core.User, 0, filter.Size)
	if total == 0 {
		return list, total, nil
	}
	queryArgs := append(append([]any{}, args...), filter.Size, filter.Page*filter.Size)
	rows, err := ex.QueryContext(ctx,
		`select `+userColumns+` from sys_user`+where+` order by id desc limit ? offset ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, user)
	}
	return list, total, rows.Err()
}

// ListAllAdminAccounts 不分页查询账号（账号授权列表用），按 id 正序。
func ListAllAdminAccounts(ctx context.Context, ex Ex, keyword string) ([]*core.User, error) {
	where, args := adminAccountWhere(ctx, AdminAccountFilter{Keyword: keyword})
	rows, err := ex.QueryContext(ctx, `select `+userColumns+` from sys_user`+where+` order by id asc`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]*core.User, 0, 32)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, user)
	}
	return list, rows.Err()
}

func InsertUser(ctx context.Context, ex Ex, user *core.User) (int64, error) {
	userProject := strings.TrimSpace(user.ProjectCode)
	if userProject == "" {
		userProject = projectCode(ctx)
	}
	res, err := ex.ExecContext(ctx,
		`insert into sys_user (project_code, account, password_hash, name, unit, unit_short, phone, title, role, enabled,
			created_at, updated_at) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userProject, user.Account, user.PasswordHash, user.Name, user.Unit, user.UnitShort, user.Phone, user.Title,
		string(user.Role), user.Enabled, user.CreatedAt, user.UpdatedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// UpdateUserAdmin 管理台编辑账号资料（不改启用状态，启停走单独的接口）。
func UpdateUserAdmin(ctx context.Context, ex Ex, user *core.User) error {
	_, err := ex.ExecContext(ctx,
		`update sys_user set account = ?, password_hash = ?, name = ?, unit = ?, unit_short = ?, phone = ?,
			title = ?, role = ?, updated_at = ? where id = ? and project_code = ?`,
		user.Account, user.PasswordHash, user.Name, user.Unit, user.UnitShort, user.Phone, user.Title,
		string(user.Role), user.UpdatedAt, user.ID, projectCode(ctx))
	return err
}

func UpdateUserEnabled(ctx context.Context, ex Ex, id int64, enabled bool, updatedAt time.Time) error {
	_, err := ex.ExecContext(ctx, `update sys_user set enabled = ?, updated_at = ? where id = ? and project_code = ?`,
		enabled, updatedAt, id, projectCode(ctx))
	return err
}

func DeleteUserByID(ctx context.Context, ex Ex, id int64) error {
	_, err := ex.ExecContext(ctx, `delete from sys_user where id = ? and project_code = ?`, id, projectCode(ctx))
	return err
}

// CountUserBusinessRefs 统计账号被业务单据引用的次数（外键无级联，有引用时不能删除）。
func CountUserBusinessRefs(ctx context.Context, ex Ex, id int64) (int64, error) {
	var count int64
	err := ex.QueryRowContext(ctx,
		`select
			(select count(*) from occupy_application
			  where project_code = ? and (owner_id = ? or approver_id = ? or area_approver_id = ?))
			+ (select count(*) from complaint where project_code = ? and owner_id = ?)`,
		projectCode(ctx), id, id, id, projectCode(ctx), id).Scan(&count)
	return count, err
}

// CountEnabledManagers 统计除 excludeID 外仍处于启用状态、生效基础角色为场保部管理员的账号数量
// （含以 MANAGER 为基础角色的自定义角色，保证两级审批与管理员桌面的管理口径不中断）。
func CountEnabledManagers(ctx context.Context, ex Ex, excludeID int64) (int64, error) {
	var count int64
	err := ex.QueryRowContext(ctx,
		`select count(*) from sys_user u
		 left join sys_role r on r.code = u.role
		 where u.project_code = ? and u.enabled = true and u.id <> ?
		   and (u.role = ? or r.base_role = ?)`,
		projectCode(ctx), excludeID, string(core.RoleManager), string(core.RoleManager)).Scan(&count)
	return count, err
}

/* ------------------------------- 权限管理 ------------------------------- */

func ListPermissions(ctx context.Context, ex Ex) ([]core.PermissionVO, error) {
	rows, err := ex.QueryContext(ctx,
		`select code, module_code, module_name, name, description, sort_no
		 from sys_permission order by sort_no asc, code asc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]core.PermissionVO, 0, 16)
	for rows.Next() {
		var item core.PermissionVO
		if err := rows.Scan(&item.Code, &item.Module, &item.ModuleName, &item.Name, &item.Description, &item.SortNo); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func rolePermissionMap(ctx context.Context, ex Ex) (map[string][]string, error) {
	rows, err := ex.QueryContext(ctx,
		`select rp.role_code, rp.permission_code
		 from sys_role_permission rp
		 join sys_permission p on p.code = rp.permission_code
		 order by rp.role_code asc, p.sort_no asc, p.code asc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string][]string)
	for rows.Next() {
		var roleCode, permissionCode string
		if err := rows.Scan(&roleCode, &permissionCode); err != nil {
			return nil, err
		}
		result[roleCode] = append(result[roleCode], permissionCode)
	}
	return result, rows.Err()
}

func ListRoles(ctx context.Context, ex Ex) ([]core.RoleVO, error) {
	permissions, err := rolePermissionMap(ctx, ex)
	if err != nil {
		return nil, err
	}
	rows, err := ex.QueryContext(ctx,
		`select code, name, description, base_role, builtin, enabled, sort_no
		 from sys_role order by sort_no asc, code asc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]core.RoleVO, 0, 3)
	for rows.Next() {
		var role core.RoleVO
		if err := rows.Scan(&role.Code, &role.Name, &role.Description, &role.BaseRole,
			&role.Builtin, &role.Enabled, &role.SortNo); err != nil {
			return nil, err
		}
		role.BaseRoleLabel = core.RoleBaseLabel(role.BaseRole)
		role.Permissions = make([]string, 0)
		if granted, ok := permissions[role.Code]; ok {
			role.Permissions = append(role.Permissions, granted...)
		}
		list = append(list, role)
	}
	return list, rows.Err()
}

func FindRoleByCode(ctx context.Context, ex Ex, code string) (*core.RoleVO, error) {
	var role core.RoleVO
	err := ex.QueryRowContext(ctx,
		`select code, name, description, base_role, builtin, enabled, sort_no
		 from sys_role where code = ?`, code).
		Scan(&role.Code, &role.Name, &role.Description, &role.BaseRole,
			&role.Builtin, &role.Enabled, &role.SortNo)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	role.BaseRoleLabel = core.RoleBaseLabel(role.BaseRole)
	role.Permissions = make([]string, 0)
	rows, err := ex.QueryContext(ctx,
		`select rp.permission_code from sys_role_permission rp
		 join sys_permission p on p.code = rp.permission_code
		 where rp.role_code = ? order by p.sort_no asc, p.code asc`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var permissionCode string
		if err := rows.Scan(&permissionCode); err != nil {
			return nil, err
		}
		role.Permissions = append(role.Permissions, permissionCode)
	}
	return &role, rows.Err()
}

// NextRoleSortNo 新角色的排序号（追加在列表末尾）。
func NextRoleSortNo(ctx context.Context, ex Ex) (int, error) {
	var next int
	err := ex.QueryRowContext(ctx,
		`select coalesce(max(sort_no), 0) + 1 from sys_role`).Scan(&next)
	return next, err
}

// InsertRole 新增自定义角色（权限由 ReplaceRolePermissions 单独写入）。
func InsertRole(ctx context.Context, ex Ex, role *core.RoleVO) error {
	_, err := ex.ExecContext(ctx,
		`insert into sys_role (code, name, description, base_role, builtin, enabled, sort_no, created_at, updated_at)
		 values (?, ?, ?, ?, ?, ?, ?, now(), now())`,
		role.Code, role.Name, role.Description, role.BaseRole, role.Builtin, role.Enabled, role.SortNo)
	return err
}

// DeleteRole 删除自定义角色（sys_role_permission 级联清理）。
func DeleteRole(ctx context.Context, ex Ex, code string) error {
	_, err := ex.ExecContext(ctx, `delete from sys_role where code = ?`, code)
	return err
}

// CountUsersByRole 统计仍使用该角色的账号数量（阻止删除仍被账号引用的角色）。
func CountUsersByRole(ctx context.Context, ex Ex, code string) (int64, error) {
	var count int64
	err := ex.QueryRowContext(ctx, `select count(*) from sys_user where role = ?`, code).Scan(&count)
	return count, err
}

// CountProcessNodesByRole 统计仍绑定该角色的流程节点数量。
func CountProcessNodesByRole(ctx context.Context, ex Ex, code string) (int64, error) {
	var count int64
	err := ex.QueryRowContext(ctx, `select count(*) from process_node where role_code = ?`, code).Scan(&count)
	return count, err
}

// ResolveBaseRole 将账号角色解析为实际生效的基础角色：
// 内置角色与超级管理员返回自身；自定义角色返回 sys_role.base_role（缺失/脏值回退原角色）。
func ResolveBaseRole(ctx context.Context, ex Ex, roleCode string) (core.Role, error) {
	roleCode = strings.ToUpper(strings.TrimSpace(roleCode))
	switch core.Role(roleCode) {
	case core.RoleSuperAdmin, core.RoleLabor, core.RoleAreaManager, core.RoleManager:
		return core.Role(roleCode), nil
	}
	var base string
	err := ex.QueryRowContext(ctx, `select base_role from sys_role where code = ?`, roleCode).Scan(&base)
	if errors.Is(err, sql.ErrNoRows) {
		return core.Role(roleCode), nil
	}
	if err != nil {
		return "", err
	}
	switch core.Role(strings.ToUpper(strings.TrimSpace(base))) {
	case core.RoleLabor, core.RoleAreaManager, core.RoleManager:
		return core.Role(strings.ToUpper(strings.TrimSpace(base))), nil
	}
	return core.Role(roleCode), nil
}

func ReplaceRolePermissions(ctx context.Context, ex Ex, roleCode string, codes []string, now time.Time) error {
	if _, err := ex.ExecContext(ctx, `delete from sys_role_permission where role_code = ?`, roleCode); err != nil {
		return err
	}
	for _, code := range codes {
		if _, err := ex.ExecContext(ctx,
			`insert into sys_role_permission (role_code, permission_code, created_at) values (?, ?, ?)`,
			roleCode, code, now); err != nil {
			return err
		}
	}
	return nil
}

// AllUserPermissions 全部账号的额外授权（按权限目录顺序排列）。
func AllUserPermissions(ctx context.Context, ex Ex) (map[int64][]string, error) {
	rows, err := ex.QueryContext(ctx,
		`select up.user_id, up.permission_code
		 from sys_user_permission up
		 join sys_permission p on p.code = up.permission_code
		 order by up.user_id asc, p.sort_no asc, p.code asc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64][]string)
	for rows.Next() {
		var userID int64
		var permissionCode string
		if err := rows.Scan(&userID, &permissionCode); err != nil {
			return nil, err
		}
		result[userID] = append(result[userID], permissionCode)
	}
	return result, rows.Err()
}

func UserPermissions(ctx context.Context, ex Ex, userID int64) ([]string, error) {
	rows, err := ex.QueryContext(ctx,
		`select up.permission_code
		 from sys_user_permission up
		 join sys_permission p on p.code = up.permission_code
		 where up.user_id = ? order by p.sort_no asc, p.code asc`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]string, 0)
	for rows.Next() {
		var permissionCode string
		if err := rows.Scan(&permissionCode); err != nil {
			return nil, err
		}
		list = append(list, permissionCode)
	}
	return list, rows.Err()
}

func ReplaceUserPermissions(ctx context.Context, ex Ex, userID int64, codes []string, grantedBy string, now time.Time) error {
	if _, err := ex.ExecContext(ctx, `delete from sys_user_permission where user_id = ?`, userID); err != nil {
		return err
	}
	for _, code := range codes {
		if _, err := ex.ExecContext(ctx,
			`insert into sys_user_permission (user_id, permission_code, granted_by, created_at) values (?, ?, ?, ?)`,
			userID, code, grantedBy, now); err != nil {
			return err
		}
	}
	return nil
}

/* ------------------------------- 流程节点 ------------------------------- */

const processNodeSelect = `select n.id, n.node_key, n.name, n.node_type,
	n.before_status, n.approve_status, n.reject_status,
	n.role_code, coalesce(r.name, n.role_code) as role_label, n.description, n.enabled, n.builtin, n.sort_no,
	n.created_at, n.updated_at
	from process_node n left join sys_role r on r.code = n.role_code`

func scanProcessNode(row interface{ Scan(...any) error }) (*core.ProcessNodeVO, error) {
	var node core.ProcessNodeVO
	var createdAt, updatedAt time.Time
	err := row.Scan(&node.ID, &node.NodeKey, &node.Name, &node.NodeType,
		&node.BeforeStatus, &node.ApproveStatus, &node.RejectStatus,
		&node.RoleCode, &node.RoleLabel, &node.Description, &node.Enabled, &node.Builtin, &node.SortNo,
		&createdAt, &updatedAt)
	if err != nil {
		return nil, err
	}
	node.NodeTypeLabel = core.ProcessNodeTypeLabel(node.NodeType)
	node.BeforeStatusLabel = core.ProcessNodeStatusLabel(node.BeforeStatus)
	node.ApproveStatusLabel = core.ProcessNodeStatusLabel(node.ApproveStatus)
	node.RejectStatusLabel = core.ProcessNodeStatusLabel(node.RejectStatus)
	node.CreatedAt = core.Stamp(createdAt)
	node.UpdatedAt = core.Stamp(updatedAt)
	return &node, nil
}

func ListProcessNodes(ctx context.Context, ex Ex) ([]*core.ProcessNodeVO, error) {
	rows, err := ex.QueryContext(ctx, processNodeSelect+` where n.project_code = ? order by n.sort_no asc, n.id asc`, projectCode(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]*core.ProcessNodeVO, 0, 8)
	for rows.Next() {
		node, err := scanProcessNode(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, node)
	}
	return list, rows.Err()
}

func FindProcessNodeByID(ctx context.Context, ex Ex, id int64) (*core.ProcessNodeVO, error) {
	node, err := scanProcessNode(ex.QueryRowContext(ctx, processNodeSelect+` where n.id = ? and n.project_code = ?`, id, projectCode(ctx)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return node, err
}

// FindProcessNodeByKey 按 node_key 读取流程节点（内置节点 key 固定）。
func FindProcessNodeByKey(ctx context.Context, ex Ex, nodeKey string) (*core.ProcessNodeVO, error) {
	node, err := scanProcessNode(ex.QueryRowContext(ctx, processNodeSelect+` where n.node_key = ? and n.project_code = ?`, nodeKey, projectCode(ctx)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return node, err
}

func ProcessNodeNameExists(ctx context.Context, ex Ex, name string, excludeID int64) (bool, error) {
	var count int
	err := ex.QueryRowContext(ctx,
		`select count(*) from process_node where project_code = ? and lower(name) = lower(?) and id <> ?`,
		projectCode(ctx), strings.TrimSpace(name), excludeID).Scan(&count)
	return count > 0, err
}

func NextProcessNodeSortNo(ctx context.Context, ex Ex) (int, error) {
	var next int
	err := ex.QueryRowContext(ctx, `select coalesce(max(sort_no), 0) + 1 from process_node where project_code = ?`, projectCode(ctx)).Scan(&next)
	return next, err
}

func InsertProcessNode(ctx context.Context, ex Ex, node *core.ProcessNodeVO, now time.Time) (int64, error) {
	res, err := ex.ExecContext(ctx,
		`insert into process_node (project_code, node_key, name, node_type, before_status, approve_status, reject_status,
			role_code, description, enabled, builtin, sort_no, created_at, updated_at)
		values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectCode(ctx), node.NodeKey, node.Name, node.NodeType, node.BeforeStatus, node.ApproveStatus, node.RejectStatus,
		node.RoleCode, node.Description, node.Enabled, node.Builtin, node.SortNo, now, now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func UpdateProcessNode(ctx context.Context, ex Ex, node *core.ProcessNodeVO, now time.Time) error {
	_, err := ex.ExecContext(ctx,
		`update process_node set name = ?, node_type = ?, before_status = ?, approve_status = ?, reject_status = ?,
			role_code = ?, description = ?, enabled = ?, updated_at = ? where id = ? and project_code = ?`,
		node.Name, node.NodeType, node.BeforeStatus, node.ApproveStatus, node.RejectStatus,
		node.RoleCode, node.Description, node.Enabled, now, node.ID, projectCode(ctx))
	return err
}

func UpdateProcessNodeEnabled(ctx context.Context, ex Ex, id int64, enabled bool, now time.Time) error {
	_, err := ex.ExecContext(ctx, `update process_node set enabled = ?, updated_at = ? where id = ? and project_code = ?`,
		enabled, now, id, projectCode(ctx))
	return err
}

func UpdateProcessNodeSortNo(ctx context.Context, ex Ex, id int64, sortNo int, now time.Time) error {
	_, err := ex.ExecContext(ctx, `update process_node set sort_no = ?, updated_at = ? where id = ? and project_code = ?`,
		sortNo, now, id, projectCode(ctx))
	return err
}

func DeleteProcessNode(ctx context.Context, ex Ex, id int64) error {
	_, err := ex.ExecContext(ctx, `delete from process_node where id = ? and project_code = ?`, id, projectCode(ctx))
	return err
}

/* ------------------------------- 地图管理 ------------------------------- */

type MapVersionRow struct {
	ID              int64
	SystemCode      string
	ProjectID       string
	VersionID       int64
	VersionName     *string
	VersionDesc     *string
	SourceUpdatedAt *core.Timestamp
	FetchedAt       core.Timestamp
	ViewW           int
	ViewH           int
	PolygonCount    int
	LineCount       int
	PointCount      int
	RoadCount       int
	Current         bool
	PictureName     *string
	PictureBytes    *int
}

func CountMapSnapshots(ctx context.Context, ex Ex, systemCode string) (int64, error) {
	var total int64
	err := ex.QueryRowContext(ctx,
		`select count(*) from map_snapshot where project_code = ? and system_code = ?`, projectCode(ctx), systemCode).Scan(&total)
	return total, err
}

// ListMapVersions 地图版本列表（按快照 id 倒序，最新版本在前），带预览图元信息。
func ListMapVersions(ctx context.Context, ex Ex, systemCode string) ([]*MapVersionRow, error) {
	rows, err := ex.QueryContext(ctx,
		`select s.id, s.system_code, s.project_id, s.version_id, s.version_name, s.version_desc,
			s.source_updated_at, s.fetched_at, s.view_w, s.view_h,
			s.polygon_count, s.line_count, s.point_count, s.road_count, s.is_current,
			(select p.picture_name from map_snapshot_picture p where p.snapshot_id = s.id order by p.id desc limit 1),
			(select p.byte_size from map_snapshot_picture p where p.snapshot_id = s.id order by p.id desc limit 1)
		 from map_snapshot s where s.project_code = ? and s.system_code = ? order by s.id desc limit 100`, projectCode(ctx), systemCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]*MapVersionRow, 0, 16)
	for rows.Next() {
		var row MapVersionRow
		var versionName, versionDesc, pictureName sql.NullString
		var sourceUpdatedAt, fetchedAt sql.NullTime
		var pictureBytes sql.NullInt64
		if err := rows.Scan(&row.ID, &row.SystemCode, &row.ProjectID, &row.VersionID, &versionName, &versionDesc,
			&sourceUpdatedAt, &fetchedAt, &row.ViewW, &row.ViewH,
			&row.PolygonCount, &row.LineCount, &row.PointCount, &row.RoadCount, &row.Current,
			&pictureName, &pictureBytes); err != nil {
			return nil, err
		}
		row.VersionName = strPtr(versionName)
		row.VersionDesc = strPtr(versionDesc)
		row.SourceUpdatedAt = stampOf(sourceUpdatedAt)
		if fetchedAt.Valid {
			row.FetchedAt = core.Timestamp{Time: fetchedAt.Time}
		}
		row.PictureName = strPtr(pictureName)
		if pictureBytes.Valid {
			value := int(pictureBytes.Int64)
			row.PictureBytes = &value
		}
		list = append(list, &row)
	}
	return list, rows.Err()
}

type MapSyncRecordRow struct {
	ID           int64
	SystemCode   string
	Status       string
	VersionID    *int64
	VersionName  *string
	SnapshotID   *int64
	OperatorID   *int64
	OperatorName string
	Message      string
	DurationMs   int
	StartedAt    time.Time
	FinishedAt   *time.Time
}

const mapSyncRecordColumns = `id, system_code, status, version_id, version_name, snapshot_id,
	operator_id, operator_name, message, duration_ms, started_at, finished_at`

func scanMapSyncRecord(row interface{ Scan(...any) error }) (*MapSyncRecordRow, error) {
	var record MapSyncRecordRow
	var versionID, snapshotID, operatorID sql.NullInt64
	var versionName sql.NullString
	var finishedAt sql.NullTime
	err := row.Scan(&record.ID, &record.SystemCode, &record.Status, &versionID, &versionName, &snapshotID,
		&operatorID, &record.OperatorName, &record.Message, &record.DurationMs, &record.StartedAt, &finishedAt)
	if err != nil {
		return nil, err
	}
	record.VersionID = int64Ptr(versionID)
	record.VersionName = strPtr(versionName)
	record.SnapshotID = int64Ptr(snapshotID)
	record.OperatorID = int64Ptr(operatorID)
	if finishedAt.Valid {
		value := finishedAt.Time
		record.FinishedAt = &value
	}
	return &record, nil
}

func InsertMapSyncRecord(ctx context.Context, ex Ex, record *MapSyncRecordRow) (int64, error) {
	res, err := ex.ExecContext(ctx,
		`insert into map_sync_record (project_code, system_code, status, version_id, version_name, snapshot_id,
			operator_id, operator_name, message, duration_ms, started_at, finished_at)
		 values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectCode(ctx), record.SystemCode, record.Status, nullableID(record.VersionID), nullableString(record.VersionName),
		nullableID(record.SnapshotID), nullableID(record.OperatorID), record.OperatorName,
		record.Message, record.DurationMs, record.StartedAt, nullableTime(record.FinishedAt))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func MapSyncRecords(ctx context.Context, ex Ex, page, size int) ([]*MapSyncRecordRow, int64, error) {
	var total int64
	if err := ex.QueryRowContext(ctx, `select count(*) from map_sync_record where project_code = ?`, projectCode(ctx)).Scan(&total); err != nil {
		return nil, 0, err
	}
	list := make([]*MapSyncRecordRow, 0, size)
	if total == 0 {
		return list, total, nil
	}
	rows, err := ex.QueryContext(ctx,
		`select `+mapSyncRecordColumns+` from map_sync_record where project_code = ?
		 order by started_at desc, id desc limit ? offset ?`, projectCode(ctx), size, page*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		record, err := scanMapSyncRecord(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, record)
	}
	return list, total, rows.Err()
}

func LatestMapSyncRecord(ctx context.Context, ex Ex) (*MapSyncRecordRow, error) {
	record, err := scanMapSyncRecord(ex.QueryRowContext(ctx,
		`select `+mapSyncRecordColumns+` from map_sync_record where project_code = ? order by id desc limit 1`, projectCode(ctx)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return record, err
}

func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return *value
}
