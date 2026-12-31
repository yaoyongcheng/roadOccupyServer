package svc

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

/* -------------------------------- 权限管理 -------------------------------- */

// PermissionConfig 权限目录 + 全部角色及其权限（管理台「角色权限」页）。
func (s *AdminService) PermissionConfig(ctx context.Context) (*core.PermissionConfigVO, error) {
	var config *core.PermissionConfigVO
	err := s.store.Read(ctx, func(ex data.Ex) error {
		permissions, err := data.ListPermissions(ctx, ex)
		if err != nil {
			return err
		}
		roles, err := data.ListRoles(ctx, ex)
		if err != nil {
			return err
		}
		config = &core.PermissionConfigVO{
			Permissions: permissions,
			Tree:        buildPermissionTree(permissions),
			Roles:       roles,
		}
		return nil
	})
	return config, err
}

// Roles 角色列表（管理台下拉选择使用：账号角色、流程节点处理角色）。
func (s *AdminService) Roles(ctx context.Context) ([]core.RoleVO, error) {
	var roles []core.RoleVO
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.ListRoles(ctx, ex)
		if err != nil {
			return err
		}
		roles = loaded
		return nil
	})
	return roles, err
}

// CreateRole 新增自定义角色：绑定一个基础角色（决定登录入口与审批口径），可复制某个现有角色的权限作为初始配置。
func (s *AdminService) CreateRole(ctx context.Context, req *RoleCreateRequest) (*core.RoleVO, error) {
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	name := strings.TrimSpace(req.Name)
	description := strings.TrimSpace(req.Description)
	baseRole := strings.ToUpper(strings.TrimSpace(req.BaseRole))
	copyFrom := strings.ToUpper(strings.TrimSpace(req.CopyFrom))
	if code == string(core.RoleSuperAdmin) {
		return nil, core.State("角色编码 SUPER_ADMIN 为系统保留，请更换编码")
	}
	if !IsAdminRole(baseRole) {
		return nil, core.Invalid("基础角色只能是劳务分包、片区经理或场保部管理员")
	}
	if !roleCodePattern.MatchString(code) {
		return nil, core.Invalid("角色编码格式不正确")
	}
	var created *core.RoleVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		existing, err := data.FindRoleByCode(ctx, ex, code)
		if err != nil {
			return err
		}
		if existing != nil {
			return core.State("角色编码已存在，请更换编码")
		}
		allRoles, err := data.ListRoles(ctx, ex)
		if err != nil {
			return err
		}
		for _, item := range allRoles {
			if strings.EqualFold(strings.TrimSpace(item.Name), name) {
				return core.State("角色名称已存在，请更换名称")
			}
		}
		permissions := make([]string, 0)
		if copyFrom != "" {
			source, err := data.FindRoleByCode(ctx, ex, copyFrom)
			if err != nil {
				return err
			}
			if source == nil {
				return core.Invalid("复制权限的来源角色不存在")
			}
			permissions = append(permissions, source.Permissions...)
		}
		sortNo, err := data.NextRoleSortNo(ctx, ex)
		if err != nil {
			return err
		}
		role := &core.RoleVO{
			Code:        code,
			Name:        name,
			Description: description,
			BaseRole:    baseRole,
			Builtin:     false,
			Enabled:     true,
			SortNo:      sortNo,
		}
		if err := data.InsertRole(ctx, ex, role); err != nil {
			if data.IsForeignKeyError(err) {
				return core.State("角色编码已存在，请更换编码")
			}
			return err
		}
		// 劳务分包基础角色在移动端固定可只读查看占道总图：新建时自动补齐 map.overview
		permissions = withRequiredRolePermissions(baseRole, permissions)
		if len(permissions) > 0 {
			codes, err := validatePermissionCodes(ctx, ex, permissions)
			if err != nil {
				return err
			}
			if err := data.ReplaceRolePermissions(ctx, ex, code, codes, time.Now()); err != nil {
				return err
			}
		}
		saved, err := data.FindRoleByCode(ctx, ex, code)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("角色创建失败")
		}
		created = saved
		return nil
	})
	return created, err
}

// DeleteRole 删除自定义角色：内置角色不可删除；仍有账号或流程节点引用时拒绝删除。
func (s *AdminService) DeleteRole(ctx context.Context, roleCode string) error {
	roleCode = strings.ToUpper(strings.TrimSpace(roleCode))
	return s.store.Write(ctx, func(ex data.Ex) error {
		role, err := data.FindRoleByCode(ctx, ex, roleCode)
		if err != nil {
			return err
		}
		if role == nil {
			return core.NotFound("角色不存在")
		}
		if role.Builtin {
			return core.State("系统内置角色与登录及审批流程绑定，不可删除")
		}
		users, err := data.CountUsersByRole(ctx, ex, roleCode)
		if err != nil {
			return err
		}
		if users > 0 {
			return core.State("仍有 " + strconv.FormatInt(users, 10) + " 个账号使用该角色，请先调整账号角色后再删除")
		}
		nodes, err := data.CountProcessNodesByRole(ctx, ex, roleCode)
		if err != nil {
			return err
		}
		if nodes > 0 {
			return core.State("仍有 " + strconv.FormatInt(nodes, 10) + " 个流程节点使用该角色，请先调整处理角色后再删除")
		}
		if err := data.DeleteRole(ctx, ex, roleCode); err != nil {
			if data.IsForeignKeyError(err) {
				return core.State("该角色仍被账号或流程节点使用，无法删除")
			}
			return err
		}
		return nil
	})
}

// UpdateRolePermissions 覆盖保存某个角色勾选的权限集合（内置角色与自定义角色均只调整权限）。
func (s *AdminService) UpdateRolePermissions(ctx context.Context, roleCode string,
	req *RolePermissionUpdateRequest) (*core.RoleVO, error) {
	roleCode = strings.ToUpper(strings.TrimSpace(roleCode))
	var updated *core.RoleVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		role, err := data.FindRoleByCode(ctx, ex, roleCode)
		if err != nil {
			return err
		}
		if role == nil {
			return core.NotFound("角色不存在")
		}
		codes, err := validatePermissionCodes(ctx, ex, req.PermissionCodes)
		if err != nil {
			return err
		}
		// 管理台授权结果需与移动端可见性一致：劳务分包口径角色必须保留 map.overview
		if err := validateRolePermissionConsistency(role, codes); err != nil {
			return err
		}
		if err := data.ReplaceRolePermissions(ctx, ex, roleCode, codes, time.Now()); err != nil {
			return err
		}
		saved, err := data.FindRoleByCode(ctx, ex, roleCode)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("角色不存在")
		}
		updated = saved
		return nil
	})
	return updated, err
}

// Authorizations 账号授权列表：账号 + 角色自带权限 + 额外授权 + 生效权限。
func (s *AdminService) Authorizations(ctx context.Context, keyword string) ([]core.AccountAuthorizationVO, error) {
	list := make([]core.AccountAuthorizationVO, 0, 16)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		permissions, err := data.ListPermissions(ctx, ex)
		if err != nil {
			return err
		}
		roles, err := data.ListRoles(ctx, ex)
		if err != nil {
			return err
		}
		users, err := data.ListAllAdminAccounts(ctx, ex, keyword)
		if err != nil {
			return err
		}
		grants, err := data.AllUserPermissions(ctx, ex)
		if err != nil {
			return err
		}
		rolePermissions := make(map[string][]string, len(roles))
		roleByCode := make(map[string]core.RoleVO, len(roles))
		for _, role := range roles {
			rolePermissions[role.Code] = role.Permissions
			roleByCode[role.Code] = role
		}
		list = make([]core.AccountAuthorizationVO, 0, len(users))
		for _, user := range users {
			// 超级管理员拥有全部管理台权限，不参与角色/额外授权配置，列表不展示
			if user.Role == core.RoleSuperAdmin {
				continue
			}
			var roleMeta *core.RoleVO
			if meta, ok := roleByCode[string(user.Role)]; ok {
				copyMeta := meta
				roleMeta = &copyMeta
			}
			list = append(list, buildAuthorization(user, roleMeta, permissions,
				rolePermissions[string(user.Role)], grants[user.ID]))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}

// UpdateAccountPermissions 保存单个账号的额外授权（不改角色自带权限）。
func (s *AdminService) UpdateAccountPermissions(ctx context.Context, id int64,
	req *AccountPermissionUpdateRequest, operator *core.Principal) (*core.AccountAuthorizationVO, error) {
	grantedBy := ""
	if operator != nil {
		grantedBy = operator.Account
	}
	var result *core.AccountAuthorizationVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		user, err := data.FindUserByIDInProject(ctx, ex, id)
		if err != nil {
			return err
		}
		if user == nil {
			return core.NotFound("账号不存在")
		}
		if user.Role == core.RoleSuperAdmin {
			return core.State("超级管理员拥有全部管理台权限，无需单独授权")
		}
		codes, err := validatePermissionCodes(ctx, ex, req.PermissionCodes)
		if err != nil {
			return err
		}
		if err := data.ReplaceUserPermissions(ctx, ex, id, codes, grantedBy, time.Now()); err != nil {
			return err
		}
		permissions, err := data.ListPermissions(ctx, ex)
		if err != nil {
			return err
		}
		role, err := data.FindRoleByCode(ctx, ex, string(user.Role))
		if err != nil {
			return err
		}
		rolePermissions := make([]string, 0)
		if role != nil {
			rolePermissions = role.Permissions
		}
		value := buildAuthorization(user, role, permissions, rolePermissions, codes)
		result = &value
		return nil
	})
	return result, err
}

/* -------------------------------- 内部辅助 -------------------------------- */

// normalizePermissionCodes 去空白、去重并保持输入顺序。
func normalizePermissionCodes(codes []string) []string {
	out := make([]string, 0, len(codes))
	seen := make(map[string]bool, len(codes))
	for _, raw := range codes {
		code := strings.TrimSpace(raw)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	return out
}

// sortPermissionCodes 按权限目录顺序重排（未知标识排在最后按字典序，保证输出稳定）。
func sortPermissionCodes(codes []string, permissions []core.PermissionVO) []string {
	order := make(map[string]int, len(permissions))
	for index, permission := range permissions {
		order[permission.Code] = index
	}
	out := normalizePermissionCodes(codes)
	sort.SliceStable(out, func(i, j int) bool {
		left, okLeft := order[out[i]]
		right, okRight := order[out[j]]
		if okLeft && okRight {
			return left < right
		}
		if okLeft != okRight {
			return okLeft
		}
		return out[i] < out[j]
	})
	return out
}

// validatePermissionCodes 校验权限标识必须存在于权限目录，返回按目录排序后的去重结果。
func validatePermissionCodes(ctx context.Context, ex data.Ex, codes []string) ([]string, error) {
	permissions, err := data.ListPermissions(ctx, ex)
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(permissions))
	for _, permission := range permissions {
		known[permission.Code] = true
	}
	normalized := normalizePermissionCodes(codes)
	for _, code := range normalized {
		if !known[code] {
			return nil, core.Invalid("权限标识不存在：" + code)
		}
	}
	return sortPermissionCodes(normalized, permissions), nil
}

// buildAuthorization 生成账号授权视图：生效权限 = 角色权限 ∪ 额外授权。
func buildAuthorization(user *core.User, role *core.RoleVO, permissions []core.PermissionVO,
	rolePermissions, grantedPermissions []string) core.AccountAuthorizationVO {
	roleCodes := sortPermissionCodes(rolePermissions, permissions)
	grantedCodes := sortPermissionCodes(grantedPermissions, permissions)
	merged := make([]string, 0, len(roleCodes)+len(grantedCodes))
	merged = append(merged, roleCodes...)
	merged = append(merged, grantedCodes...)
	return core.AccountAuthorizationVO{
		Account:              adminAccountVO(user, role),
		RolePermissions:      roleCodes,
		GrantedPermissions:   grantedCodes,
		EffectivePermissions: sortPermissionCodes(merged, permissions),
	}
}
