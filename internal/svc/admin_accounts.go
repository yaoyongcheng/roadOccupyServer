package svc

import (
	"context"
	"strings"
	"time"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// AdminService 管理员桌面管理台：账号、权限、地图、申请流程节点。
//
// 权限控制由路由层的 requireRole(core.RoleSuperAdmin, ...) 统一收口（仅管理台专属超级管理员），
// 内部只做业务校验与数据读写，不改动现有申请 / 审批 / 地图接口的行为。
type AdminService struct {
	store     *data.Store
	cfg       *config.Config
	snapshots *MapSnapshotService
}

func NewAdminService(store *data.Store, cfg *config.Config, snapshots *MapSnapshotService) *AdminService {
	return &AdminService{store: store, cfg: cfg, snapshots: snapshots}
}

// adminAccountVO 用户实体 -> 管理台账号出参。
// role 为该账号绑定的 sys_role 行（自定义角色显示其名称与基础角色）。
func adminAccountVO(user *core.User, role *core.RoleVO) core.AdminAccountVO {
	roleCode := string(user.Role)
	roleLabel := core.AdminRoleLabel(user.Role)
	baseRole := roleCode
	if user.Role == core.RoleSuperAdmin {
		roleLabel = core.AdminRoleLabel(core.RoleSuperAdmin)
		baseRole = string(core.RoleSuperAdmin)
	} else if role != nil {
		if role.Name != "" {
			roleLabel = role.Name
		}
		if role.BaseRole != "" {
			baseRole = role.BaseRole
		}
	}
	return core.AdminAccountVO{
		ID:        user.ID,
		Account:   user.Account,
		Name:      user.Name,
		Unit:      user.Unit,
		UnitShort: user.UnitShort,
		Phone:     user.Phone,
		Title:     user.Title,
		Role:      roleCode,
		RoleLabel: roleLabel,
		BaseRole:  baseRole,
		Enabled:   user.Enabled,
		CreatedAt: core.Stamp(user.CreatedAt),
		UpdatedAt: core.Stamp(user.UpdatedAt),
	}
}

// resolveAdminUnitShort 按既有规则为新单位生成 / 沿用四字别名（与个人中心修改资料同一套口径）。
func resolveAdminUnitShort(ctx context.Context, ex data.Ex, unit string, excludeUserID int64) (string, error) {
	aliases, err := data.UserUnitAliasMap(ctx, ex, excludeUserID)
	if err != nil {
		return "", err
	}
	appAliases, err := data.UnitAliasMap(ctx, ex, 0)
	if err != nil {
		return "", err
	}
	for name, alias := range appAliases {
		if _, exists := aliases[name]; !exists {
			aliases[name] = alias
		}
	}
	return core.UnitAliasResolve(unit, aliases), nil
}

/* -------------------------------- 账号管理 -------------------------------- */

// ListAccounts 账号列表：关键字（账号 / 姓名 / 单位 / 电话 / 职务）、角色、启用状态筛选 + 分页。
// baseRole 按生效基础角色筛选（供划片区等按片区经理口径选账号，自定义角色按基础角色归类）。
func (s *AdminService) ListAccounts(ctx context.Context, keyword, role, baseRole string, enabled *bool,
	page, size int) (*core.PageResult[core.AdminAccountVO], error) {
	role = strings.ToUpper(strings.TrimSpace(role))
	baseRole = strings.ToUpper(strings.TrimSpace(baseRole))
	var (
		list  []*core.User
		total int64
		roles map[string]core.RoleVO
	)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loadedRoles, err := data.ListRoles(ctx, ex)
		if err != nil {
			return err
		}
		roles = make(map[string]core.RoleVO, len(loadedRoles))
		for _, item := range loadedRoles {
			roles[item.Code] = item
		}
		if role != "" && role != string(core.RoleSuperAdmin) {
			if _, ok := roles[role]; !ok {
				return core.Invalid("角色筛选值不正确")
			}
		}
		loaded, count, err := data.ListAdminAccounts(ctx, ex, data.AdminAccountFilter{
			Keyword:  strings.TrimSpace(keyword),
			Role:     role,
			BaseRole: baseRole,
			Enabled:  enabled,
			Page:     page,
			Size:     size,
		})
		list, total = loaded, count
		return err
	})
	if err != nil {
		return nil, err
	}
	items := make([]core.AdminAccountVO, 0, len(list))
	for _, user := range list {
		var meta *core.RoleVO
		if item, ok := roles[string(user.Role)]; ok {
			copyItem := item
			meta = &copyItem
		}
		items = append(items, adminAccountVO(user, meta))
	}
	result := core.NewPage(items, page, size, total)
	return &result, nil
}

// CreateAccount 新增账号：账号唯一，密码 BCrypt 落库，单位四字别名自动维护。
func (s *AdminService) CreateAccount(ctx context.Context, req *AccountCreateRequest) (*core.AdminAccountVO, error) {
	account := strings.TrimSpace(req.Account)
	name := strings.TrimSpace(req.Name)
	unit := strings.TrimSpace(req.Unit)
	phone := strings.TrimSpace(req.Phone)
	title := strings.TrimSpace(req.Title)
	role := core.Role(strings.ToUpper(strings.TrimSpace(req.Role)))
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	passwordHash, err := HashPassword(req.Password)
	if err != nil {
		return nil, err
	}
	var vo *core.AdminAccountVO
	err = s.store.Write(ctx, func(ex data.Ex) error {
		existing, err := data.FindUserByAccount(ctx, ex, account)
		if err != nil {
			return err
		}
		if existing != nil {
			return core.State("登录账号已存在，请更换账号")
		}
		roleMeta, err := data.FindRoleByCode(ctx, ex, string(role))
		if err != nil {
			return err
		}
		if roleMeta == nil || !roleMeta.Enabled {
			return core.Invalid("账号角色不存在或已停用")
		}
		unitShort, err := resolveAdminUnitShort(ctx, ex, unit, 0)
		if err != nil {
			return err
		}
		now := time.Now()
		user := &core.User{
			Account:      account,
			PasswordHash: passwordHash,
			Name:         name,
			Unit:         unit,
			UnitShort:    unitShort,
			Phone:        phone,
			Title:        title,
			Role:         role,
			Enabled:      enabled,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		id, err := data.InsertUser(ctx, ex, user)
		if err != nil {
			if data.IsForeignKeyError(err) {
				return core.State("登录账号已存在，请更换账号")
			}
			return err
		}
		created, err := data.FindUserByIDInProject(ctx, ex, id)
		if err != nil {
			return err
		}
		if created == nil {
			return core.NotFound("账号创建失败")
		}
		value := adminAccountVO(created, roleMeta)
		vo = &value
		return nil
	})
	return vo, err
}

// UpdateAccount 编辑账号资料 / 角色 / 重置密码。
//
// 保护规则：不能修改当前登录账号的角色；场保部管理员被降级时至少保留一名启用的管理员。
func (s *AdminService) UpdateAccount(ctx context.Context, id int64, req *AccountUpdateRequest,
	operator *core.Principal) (*core.AdminAccountVO, error) {
	account := strings.TrimSpace(req.Account)
	name := strings.TrimSpace(req.Name)
	unit := strings.TrimSpace(req.Unit)
	phone := strings.TrimSpace(req.Phone)
	title := strings.TrimSpace(req.Title)
	role := core.Role(strings.ToUpper(strings.TrimSpace(req.Role)))
	var vo *core.AdminAccountVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		user, err := data.FindUserByIDInProject(ctx, ex, id)
		if err != nil {
			return err
		}
		if user == nil {
			return core.NotFound("账号不存在")
		}
		// 超级管理员账号（管理台专属）的角色与登录账号固定，不可通过管理台修改；
		// 普通业务账号也不允许被提升为超级管理员。
		if user.Role == core.RoleSuperAdmin {
			if role != user.Role {
				return core.State("超级管理员账号的角色不可修改")
			}
			if account != user.Account {
				return core.State("超级管理员账号的登录账号不可修改")
			}
		} else if role == core.RoleSuperAdmin {
			return core.State("不能将账号设置为超级管理员")
		}
		if operator != nil && operator.ID == user.ID && role != user.Role {
			return core.State("不能修改当前登录账号的角色")
		}
		var roleMeta *core.RoleVO
		if role != core.RoleSuperAdmin {
			loaded, err := data.FindRoleByCode(ctx, ex, string(role))
			if err != nil {
				return err
			}
			if loaded == nil || !loaded.Enabled {
				return core.Invalid("账号角色不存在或已停用")
			}
			roleMeta = loaded
		}
		if account != user.Account {
			duplicate, err := data.FindUserByAccount(ctx, ex, account)
			if err != nil {
				return err
			}
			if duplicate != nil && duplicate.ID != user.ID {
				return core.State("登录账号已存在，请更换账号")
			}
		}
		oldBase, err := data.ResolveBaseRole(ctx, ex, string(user.Role))
		if err != nil {
			return err
		}
		newBase := role
		if roleMeta != nil && roleMeta.BaseRole != "" {
			newBase = core.Role(roleMeta.BaseRole)
		}
		if user.Enabled && oldBase == core.RoleManager && newBase != core.RoleManager {
			remaining, err := data.CountEnabledManagers(ctx, ex, user.ID)
			if err != nil {
				return err
			}
			if remaining < 1 {
				return core.State("系统至少需要保留一名启用的场保部管理员")
			}
		}
		unitShort, err := resolveAdminUnitShort(ctx, ex, unit, user.ID)
		if err != nil {
			return err
		}
		if strings.TrimSpace(req.NewPassword) != "" {
			hash, err := HashPassword(req.NewPassword)
			if err != nil {
				return err
			}
			user.PasswordHash = hash
		}
		user.Account = account
		user.Name = name
		user.Unit = unit
		user.UnitShort = unitShort
		user.Phone = phone
		user.Title = title
		user.Role = role
		user.UpdatedAt = time.Now()
		if err := data.UpdateUserAdmin(ctx, ex, user); err != nil {
			if data.IsForeignKeyError(err) {
				return core.State("登录账号已存在，请更换账号")
			}
			return err
		}
		saved, err := data.FindUserByIDInProject(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("账号不存在")
		}
		value := adminAccountVO(saved, roleMeta)
		vo = &value
		return nil
	})
	return vo, err
}

// SetAccountEnabled 启用 / 停用账号：停用同时吊销该账号全部刷新令牌，令牌校验每次回查启用状态，立即生效。
func (s *AdminService) SetAccountEnabled(ctx context.Context, id int64, enabled bool,
	operator *core.Principal) (*core.AdminAccountVO, error) {
	if operator != nil && operator.ID == id && !enabled {
		return nil, core.State("不能停用当前登录账号")
	}
	var vo *core.AdminAccountVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		user, err := data.FindUserByIDInProject(ctx, ex, id)
		if err != nil {
			return err
		}
		if user == nil {
			return core.NotFound("账号不存在")
		}
		if !enabled && user.Role == core.RoleSuperAdmin {
			return core.State("超级管理员账号用于登录管理台，不可停用")
		}
		baseRole, err := data.ResolveBaseRole(ctx, ex, string(user.Role))
		if err != nil {
			return err
		}
		if !enabled && user.Enabled && baseRole == core.RoleManager {
			remaining, err := data.CountEnabledManagers(ctx, ex, user.ID)
			if err != nil {
				return err
			}
			if remaining < 1 {
				return core.State("系统至少需要保留一名启用的场保部管理员")
			}
		}
		now := time.Now()
		if user.Enabled != enabled {
			if err := data.UpdateUserEnabled(ctx, ex, id, enabled, now); err != nil {
				return err
			}
		}
		if !enabled {
			if err := data.RevokeRefreshTokensOfUser(ctx, ex, id); err != nil {
				return err
			}
		}
		saved, err := data.FindUserByIDInProject(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("账号不存在")
		}
		roleMeta, err := data.FindRoleByCode(ctx, ex, string(saved.Role))
		if err != nil {
			return err
		}
		value := adminAccountVO(saved, roleMeta)
		vo = &value
		return nil
	})
	return vo, err
}

// DeleteAccount 删除账号：有业务单据引用时拒绝并建议改为停用；删除会级联清理令牌、原因历史、管辖道路与授权。
func (s *AdminService) DeleteAccount(ctx context.Context, id int64, operator *core.Principal) error {
	if operator != nil && operator.ID == id {
		return core.State("不能删除当前登录账号")
	}
	return s.store.Write(ctx, func(ex data.Ex) error {
		user, err := data.FindUserByIDInProject(ctx, ex, id)
		if err != nil {
			return err
		}
		if user == nil {
			return core.NotFound("账号不存在")
		}
		if user.Role == core.RoleSuperAdmin {
			return core.State("超级管理员账号用于登录管理台，不可删除")
		}
		baseRole, err := data.ResolveBaseRole(ctx, ex, string(user.Role))
		if err != nil {
			return err
		}
		if user.Enabled && baseRole == core.RoleManager {
			remaining, err := data.CountEnabledManagers(ctx, ex, user.ID)
			if err != nil {
				return err
			}
			if remaining < 1 {
				return core.State("系统至少需要保留一名启用的场保部管理员")
			}
		}
		references, err := data.CountUserBusinessRefs(ctx, ex, id)
		if err != nil {
			return err
		}
		if references > 0 {
			return core.State("该账号存在关联的占道申请或投诉记录，无法删除，建议改为停用")
		}
		if err := data.DeleteUserByID(ctx, ex, id); err != nil {
			if data.IsForeignKeyError(err) {
				return core.State("该账号存在关联业务数据，无法删除，建议改为停用")
			}
			return err
		}
		return nil
	})
}
