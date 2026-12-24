package svc

import (
	"context"
	"strings"
	"time"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// UserService 个人中心。
type UserService struct {
	store *data.Store
}

func NewUserService(store *data.Store) *UserService {
	return &UserService{store: store}
}

// Profile 查看个人信息。
func (s *UserService) Profile(ctx context.Context, principal *core.Principal) (*core.UserVO, error) {
	var vo *core.UserVO
	err := s.store.Read(ctx, func(ex data.Ex) error {
		user, err := data.FindUserByID(ctx, ex, principal.ID)
		if err != nil {
			return err
		}
		if user == nil {
			return core.NewErrorMsg(core.CodeNotFound, "用户不存在")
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

// UpdateProfile 修改姓名 / 单位 / 电话。
func (s *UserService) UpdateProfile(ctx context.Context, principal *core.Principal,
	req *ProfileUpdateRequest) (*core.UserVO, error) {
	var vo *core.UserVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		user, err := data.FindUserByID(ctx, ex, principal.ID)
		if err != nil {
			return err
		}
		if user == nil {
			return core.NewErrorMsg(core.CodeNotFound, "用户不存在")
		}
		user.Name = strings.TrimSpace(req.Name)
		user.Unit = strings.TrimSpace(req.Unit)
		user.Phone = strings.TrimSpace(req.Phone)
		// 单位全称保存在 unit；四字别名单独维护在 unit_short，供申请单/气泡读取
		aliases, err := data.UserUnitAliasMap(ctx, ex, user.ID)
		if err != nil {
			return err
		}
		if appAliases, err := data.UnitAliasMap(ctx, ex, 0); err != nil {
			return err
		} else {
			for unit, alias := range appAliases {
				if _, exists := aliases[unit]; !exists {
					aliases[unit] = alias
				}
			}
		}
		user.UnitShort = core.UnitAliasResolve(user.Unit, aliases)
		now := time.Now()
		user.UpdatedAt = now
		if err := data.UpdateUserProfile(ctx, ex, user.ID, user.Name, user.Unit, user.UnitShort, user.Phone, now); err != nil {
			return err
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
