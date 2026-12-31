package svc

import (
	"context"
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
	"roadoccupy.local/server/internal/project"
)

// AuthService 登录、刷新令牌轮换、登出。
type AuthService struct {
	store  *data.Store
	tokens *JwtProvider
}

func NewAuthService(store *data.Store, tokens *JwtProvider) *AuthService {
	return &AuthService{store: store, tokens: tokens}
}

// Login 账号密码登录，返回访问令牌与刷新令牌。
func (s *AuthService) Login(ctx context.Context, req *LoginRequest) (*core.LoginVO, error) {
	account := strings.TrimSpace(req.Account)
	// 角色字段在 Java 侧是枚举，非法取值会直接反序列化失败（400）
	if role := strings.TrimSpace(req.Role); role != "" && role != string(core.RoleLabor) &&
		role != string(core.RoleManager) && role != string(core.RoleAreaManager) &&
		role != string(core.RoleSuperAdmin) {
		return nil, core.Invalid("请求参数格式不正确")
	}

	// 目标项目：请求体 projectCode 优先（校验存在且启用），未传时取当前请求上下文项目（缺省默认项目）。
	target := project.Effective(ctx)
	if rawProject := strings.TrimSpace(req.ProjectCode); rawProject != "" {
		resolved := project.Current().ResolveActive(rawProject)
		if resolved == nil {
			return nil, core.Invalid("项目不存在或已停用")
		}
		target = resolved
	}
	ctx = project.WithContext(ctx, target)

	var vo *core.LoginVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		// 账号在项目内唯一：先在目标项目查找；找不到再看是否属于其它项目。
		user, err := data.FindUserByAccountInProject(ctx, ex, target.Code, account)
		if err != nil {
			return err
		}
		projectMismatch := false
		if user == nil {
			fallback, err := data.FindUserByAccountGlobal(ctx, ex, account)
			if err != nil {
				return err
			}
			if fallback == nil {
				return core.NewError(core.CodeBadCredentials)
			}
			if fallback.Role == core.RoleSuperAdmin {
				// 超级管理员可在任意启用项目的管理台登录。
				user = fallback
			} else {
				// 仍先校验密码与停用状态，再提示切换项目，避免被用来探测账号是否存在。
				if !VerifyPassword(fallback.PasswordHash, req.Password) {
					return core.NewError(core.CodeBadCredentials)
				}
				if !fallback.Enabled {
					return core.Forbidden("账号已停用，请联系场保部")
				}
				projectMismatch = true
			}
		}
		if projectMismatch {
			return core.Forbidden("账号不属于当前项目，请切换到所属项目后登录")
		}
		if !user.Enabled {
			return core.Forbidden("账号已停用，请联系场保部")
		}
		if !VerifyPassword(user.PasswordHash, req.Password) {
			return core.NewError(core.CodeBadCredentials)
		}
		// 自定义角色按基础角色生效（登录入口与审批口径），内置角色 / 超级管理员保持原值
		effectiveRole, err := data.ResolveBaseRole(ctx, ex, string(user.Role))
		if err != nil {
			return err
		}
		// 超级管理员仅允许从管理台登录页（role=SUPER_ADMIN）登录；
		// 业务登录页始终带具体业务角色，未带角色同样拒绝，避免从业务端进入。
		if reqRole := strings.TrimSpace(req.Role); user.Role == core.RoleSuperAdmin && reqRole != string(core.RoleSuperAdmin) {
			return core.Forbidden("超级管理员账号仅允许从管理台登录")
		}
		if role := strings.TrimSpace(req.Role); role != "" && roleGroup(core.Role(role)) != roleGroup(effectiveRole) {
			return core.Forbidden("账号与所选角色不匹配，请重新选择身份")
		}
		issued, err := s.issueTokens(ctx, ex, user, effectiveRole)
		if err != nil {
			return err
		}
		vo = issued
		return nil
	})
	return vo, err
}

// Refresh 用刷新令牌换取新的访问令牌（刷新令牌同时轮换）。
func (s *AuthService) Refresh(ctx context.Context, rawToken string) (*core.LoginVO, error) {
	hash := HashToken(rawToken)
	var vo *core.LoginVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		userID, revoked, expiresAt, found, err := data.RefreshTokenValidity(ctx, ex, hash)
		if err != nil {
			return err
		}
		if !found {
			return core.NewErrorMsg(core.CodeUnauthorized, "刷新令牌无效，请重新登录")
		}
		if revoked || (expiresAt.Valid && expiresAt.Time.Before(time.Now())) {
			return core.NewErrorMsg(core.CodeUnauthorized, "刷新令牌已失效，请重新登录")
		}
		user, err := data.FindUserByID(ctx, ex, userID)
		if err != nil {
			return err
		}
		if user == nil || !user.Enabled {
			return core.NewErrorMsg(core.CodeUnauthorized, "账号不存在或已停用")
		}
		effectiveRole, err := data.ResolveBaseRole(ctx, ex, string(user.Role))
		if err != nil {
			return err
		}
		// 轮换：旧令牌立即失效，防止重放
		if err := data.RevokeRefreshTokenByHash(ctx, ex, hash); err != nil {
			return err
		}
		issued, err := s.issueTokens(ctx, ex, user, effectiveRole)
		if err != nil {
			return err
		}
		vo = issued
		return nil
	})
	return vo, err
}

// Logout 登出，吊销当前账号所有刷新令牌（无有效令牌时幂等返回成功）。
func (s *AuthService) Logout(ctx context.Context, principal *core.Principal) error {
	if principal == nil {
		return nil
	}
	return s.store.Write(ctx, func(ex data.Ex) error {
		return data.RevokeRefreshTokensOfUser(ctx, ex, principal.ID)
	})
}

// Me 当前登录用户信息。
func (s *AuthService) Me(ctx context.Context, principal *core.Principal) (*core.UserVO, error) {
	var vo *core.UserVO
	err := s.store.Read(ctx, func(ex data.Ex) error {
		user, err := data.FindUserByID(ctx, ex, principal.ID)
		if err != nil {
			return err
		}
		if user == nil {
			return core.NewErrorMsg(core.CodeUnauthorized, "账号不存在")
		}
		value, err := userVOWithEffectiveRole(ctx, ex, user)
		if err != nil {
			return err
		}
		vo = &value
		return nil
	})
	return vo, err
}

// roleGroup 角色归类。
// 片区经理在业务上属于「项目管理人员」，登录页也只提供「劳务分包 / 项目管理人员」两个身份，
// 所以登录时把 AREA_MANAGER 与 MANAGER 归为同一组做匹配；
// 系统内部仍保留 AREA_MANAGER 原值，用于判断先批哪一级。
func roleGroup(r core.Role) core.Role {
	if r == core.RoleAreaManager {
		return core.RoleManager
	}
	return r
}

func (s *AuthService) issueTokens(ctx context.Context, ex data.Ex, user *core.User,
	effectiveRole core.Role) (*core.LoginVO, error) {
	principal := PrincipalOfWithRole(user, effectiveRole)
	accessToken, err := s.tokens.CreateAccessToken(principal)
	if err != nil {
		return nil, err
	}
	refreshToken, err := s.tokens.NewRefreshToken()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if err := data.InsertRefreshToken(ctx, ex, user.ID, HashToken(refreshToken),
		s.tokens.RefreshTokenExpiry(), now); err != nil {
		return nil, err
	}
	userVO, err := userVOWithEffectiveRole(ctx, ex, user)
	if err != nil {
		return nil, err
	}
	return &core.LoginVO{
		TokenType:    "Bearer",
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    s.tokens.AccessTokenSeconds(),
		User:         userVO,
	}, nil
}

// PrincipalOf 用户实体 -> 登录上下文（角色为库中原值）。
func PrincipalOf(user *core.User) *core.Principal {
	return &core.Principal{
		ID:          user.ID,
		ProjectCode: user.ProjectCode,
		Account:     user.Account,
		Name:        user.Name,
		Unit:        user.Unit,
		UnitShort:   user.UnitShort,
		Phone:       user.Phone,
		Title:       user.Title,
		Role:        user.Role,
	}
}

// PrincipalOfWithRole 用户实体 + 生效基础角色 -> 登录上下文。
// 自定义角色在鉴权与业务流转中使用其基础角色（内置角色保持自身）。
func PrincipalOfWithRole(user *core.User, role core.Role) *core.Principal {
	principal := PrincipalOf(user)
	principal.Role = role
	return principal
}

// userVOWithEffectiveRole 用户出参：角色按生效基础角色返回（自定义角色登录后按基础角色进入对应业务端）。
func userVOWithEffectiveRole(ctx context.Context, ex data.Ex, user *core.User) (core.UserVO, error) {
	role, err := data.ResolveBaseRole(ctx, ex, string(user.Role))
	if err != nil {
		return core.UserVO{}, err
	}
	value := ToUserVO(user)
	value.Role = string(role)
	value.RoleLabel = role.Label()
	return value, nil
}

// ToUserVO 用户实体 -> 出参。
func ToUserVO(user *core.User) core.UserVO {
	return core.UserVO{
		ID:          user.ID,
		ProjectCode: user.ProjectCode,
		Account:     user.Account,
		Name:        user.Name,
		Unit:        user.Unit,
		UnitShort:   user.UnitShort,
		Phone:       user.Phone,
		Title:       user.Title,
		Role:        string(user.Role),
		RoleLabel:   user.Role.Label(),
	}
}
