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

/* --------------------------- 地图道路划片区管理 --------------------------- */

const defaultDistrictColor = "#3b7cff"

// ListDistricts 道路片区列表：关键字（名称 / 说明）、绑定账号筛选 + 分页。
func (s *AdminService) ListDistricts(ctx context.Context, keyword string, accountID *int64,
	page, size int) (*core.PageResult[core.RoadDistrictVO], error) {
	if accountID != nil && *accountID <= 0 {
		return nil, core.Invalid("账号筛选值不正确")
	}
	var (
		list  []*core.RoadDistrictVO
		total int64
	)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, count, err := data.ListDistricts(ctx, ex, data.DistrictFilter{
			Keyword:   strings.TrimSpace(keyword),
			AccountID: accountID,
			Page:      page,
			Size:      size,
		})
		list, total = loaded, count
		return err
	})
	if err != nil {
		return nil, err
	}
	items := make([]core.RoadDistrictVO, 0, len(list))
	for _, district := range list {
		items = append(items, *district)
	}
	result := core.NewPage(items, page, size, total)
	return &result, nil
}

// District 查看单个道路片区（含道路范围与绑定账号）。
func (s *AdminService) District(ctx context.Context, id int64) (*core.RoadDistrictVO, error) {
	var vo *core.RoadDistrictVO
	err := s.store.Read(ctx, func(ex data.Ex) error {
		district, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if district == nil {
			return core.NotFound("道路片区不存在")
		}
		vo = district
		return nil
	})
	return vo, err
}

// CreateDistrict 新增道路片区：名称唯一，可同时指定道路范围与绑定账号。
func (s *AdminService) CreateDistrict(ctx context.Context,
	req *RoadDistrictSaveRequest) (*core.RoadDistrictVO, error) {
	name := strings.TrimSpace(req.Name)
	description := strings.TrimSpace(req.Description)
	color := normalizeDistrictColor(req.Color)
	var vo *core.RoadDistrictVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		duplicate, err := data.DistrictNameExists(ctx, ex, name, 0)
		if err != nil {
			return err
		}
		if duplicate {
			return core.State("已存在同名片区，请更换名称")
		}
		roadIDs := make([]string, 0)
		if req.RoadIDs != nil {
			roadIDs, err = s.prepareDistrictRoads(ctx, ex, *req.RoadIDs, 0)
			if err != nil {
				return err
			}
		}
		accountIDs := make([]int64, 0)
		if req.AccountIDs != nil {
			accountIDs, err = s.prepareDistrictAccounts(ctx, ex, *req.AccountIDs)
			if err != nil {
				return err
			}
		}
		now := time.Now()
		id, err := data.InsertDistrict(ctx, ex, name, description, color, now)
		if err != nil {
			if data.IsForeignKeyError(err) {
				return core.State("已存在同名片区，请更换名称")
			}
			return err
		}
		if err := data.ReplaceDistrictRoads(ctx, ex, id, roadIDs, now); err != nil {
			return err
		}
		if err := data.ReplaceDistrictAccounts(ctx, ex, id, accountIDs, now); err != nil {
			return err
		}
		saved, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("道路片区创建失败")
		}
		vo = saved
		return nil
	})
	return vo, err
}

// UpdateDistrict 编辑道路片区信息；未传 roadIds / accountIds 时保留原绑定关系。
func (s *AdminService) UpdateDistrict(ctx context.Context, id int64,
	req *RoadDistrictSaveRequest) (*core.RoadDistrictVO, error) {
	name := strings.TrimSpace(req.Name)
	description := strings.TrimSpace(req.Description)
	color := normalizeDistrictColor(req.Color)
	var vo *core.RoadDistrictVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		district, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if district == nil {
			return core.NotFound("道路片区不存在")
		}
		duplicate, err := data.DistrictNameExists(ctx, ex, name, id)
		if err != nil {
			return err
		}
		if duplicate {
			return core.State("已存在同名片区，请更换名称")
		}
		var roadIDs []string
		if req.RoadIDs != nil {
			roadIDs, err = s.prepareDistrictRoads(ctx, ex, *req.RoadIDs, id)
			if err != nil {
				return err
			}
		}
		var accountIDs []int64
		if req.AccountIDs != nil {
			accountIDs, err = s.prepareDistrictAccounts(ctx, ex, *req.AccountIDs)
			if err != nil {
				return err
			}
		}
		now := time.Now()
		if err := data.UpdateDistrict(ctx, ex, id, name, description, color, now); err != nil {
			if data.IsForeignKeyError(err) {
				return core.State("已存在同名片区，请更换名称")
			}
			return err
		}
		if req.RoadIDs != nil {
			if err := data.ReplaceDistrictRoads(ctx, ex, id, roadIDs, now); err != nil {
				return err
			}
		}
		if req.AccountIDs != nil {
			if err := data.ReplaceDistrictAccounts(ctx, ex, id, accountIDs, now); err != nil {
				return err
			}
		}
		saved, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("道路片区不存在")
		}
		vo = saved
		return nil
	})
	return vo, err
}

// DeleteDistrict 删除道路片区：道路范围与账号绑定随外键级联清理。
func (s *AdminService) DeleteDistrict(ctx context.Context, id int64) error {
	return s.store.Write(ctx, func(ex data.Ex) error {
		district, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if district == nil {
			return core.NotFound("道路片区不存在")
		}
		return data.DeleteDistrict(ctx, ex, id)
	})
}

// UpdateDistrictRoads 覆盖片区的道路范围（地图上勾选 / 取消勾选后保存）。
func (s *AdminService) UpdateDistrictRoads(ctx context.Context, id int64,
	req *DistrictRoadsUpdateRequest) (*core.RoadDistrictVO, error) {
	var vo *core.RoadDistrictVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		district, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if district == nil {
			return core.NotFound("道路片区不存在")
		}
		roadIDs, err := s.prepareDistrictRoads(ctx, ex, req.RoadIDs, id)
		if err != nil {
			return err
		}
		now := time.Now()
		if err := data.ReplaceDistrictRoads(ctx, ex, id, roadIDs, now); err != nil {
			return err
		}
		// 道路范围变化同步刷新片区更新时间
		if err := data.UpdateDistrict(ctx, ex, id, district.Name, district.Description, district.Color, now); err != nil {
			return err
		}
		saved, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("道路片区不存在")
		}
		vo = saved
		return nil
	})
	return vo, err
}

// UpdateDistrictAccounts 覆盖片区的绑定账号（弹窗内批量勾选后保存）。
func (s *AdminService) UpdateDistrictAccounts(ctx context.Context, id int64,
	req *DistrictAccountsUpdateRequest) (*core.RoadDistrictVO, error) {
	var vo *core.RoadDistrictVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		district, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if district == nil {
			return core.NotFound("道路片区不存在")
		}
		accountIDs, err := s.prepareDistrictAccounts(ctx, ex, req.AccountIDs)
		if err != nil {
			return err
		}
		now := time.Now()
		if err := data.ReplaceDistrictAccounts(ctx, ex, id, accountIDs, now); err != nil {
			return err
		}
		if err := data.UpdateDistrict(ctx, ex, id, district.Name, district.Description, district.Color, now); err != nil {
			return err
		}
		saved, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("道路片区不存在")
		}
		vo = saved
		return nil
	})
	return vo, err
}

// AddDistrictAccount 为片区新增绑定一个片区经理账号（账号须存在且角色为 AREA_MANAGER）。
func (s *AdminService) AddDistrictAccount(ctx context.Context, id int64,
	req *DistrictAccountAddRequest) (*core.RoadDistrictVO, error) {
	accountID := req.AccountID
	var vo *core.RoadDistrictVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		district, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if district == nil {
			return core.NotFound("道路片区不存在")
		}
		if err := validateDistrictAccount(ctx, ex, accountID); err != nil {
			return err
		}
		bound, err := data.DistrictAccountBound(ctx, ex, id, accountID)
		if err != nil {
			return err
		}
		if bound {
			return core.State("该账号已绑定当前片区，无需重复绑定")
		}
		now := time.Now()
		if err := data.InsertDistrictAccount(ctx, ex, id, accountID, now); err != nil {
			if data.IsForeignKeyError(err) {
				return core.State("该账号已绑定当前片区，请刷新后重试")
			}
			return err
		}
		if err := data.UpdateDistrict(ctx, ex, id, district.Name, district.Description, district.Color, now); err != nil {
			return err
		}
		saved, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("道路片区不存在")
		}
		vo = saved
		return nil
	})
	return vo, err
}

// RemoveDistrictAccount 解除片区与账号的绑定关系（跨片区绑定的账号仍可通过其他片区查看）。
func (s *AdminService) RemoveDistrictAccount(ctx context.Context, id, accountID int64) (*core.RoadDistrictVO, error) {
	var vo *core.RoadDistrictVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		district, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if district == nil {
			return core.NotFound("道路片区不存在")
		}
		bound, err := data.DistrictAccountBound(ctx, ex, id, accountID)
		if err != nil {
			return err
		}
		if !bound {
			return core.NotFound("该账号未绑定当前片区")
		}
		now := time.Now()
		if err := data.DeleteDistrictAccount(ctx, ex, id, accountID); err != nil {
			return err
		}
		if err := data.UpdateDistrict(ctx, ex, id, district.Name, district.Description, district.Color, now); err != nil {
			return err
		}
		saved, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("道路片区不存在")
		}
		vo = saved
		return nil
	})
	return vo, err
}

/* -------------------------------- 内部辅助 -------------------------------- */

// normalizeDistrictColor 颜色留空时使用默认主题蓝，统一小写十六进制。
func normalizeDistrictColor(color string) string {
	value := strings.ToLower(strings.TrimSpace(color))
	if value == "" {
		return defaultDistrictColor
	}
	return value
}

// prepareDistrictRoads 归一化片区道路范围：去空白 / 去重 / 排序，逐条校验道路存在。
//
// 位于两个片区交界处的道路允许同时归属多个片区（每个片区维护自己的道路集合），
// 因此这里不再拦截「已被其它片区占用」；道路落在哪些片区，对应片区的经理都能管理。
func (s *AdminService) prepareDistrictRoads(ctx context.Context, ex data.Ex,
	raw []string, _ int64) ([]string, error) {
	ids := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		featureID := strings.TrimSpace(item)
		if featureID == "" || seen[featureID] {
			continue
		}
		seen[featureID] = true
		ids = append(ids, featureID)
	}
	if len(ids) > maxDistrictRoads {
		return nil, core.Invalid("片区道路数量不能超过 " + strconv.Itoa(maxDistrictRoads) + " 条")
	}
	for _, featureID := range ids {
		road, err := data.FindRoad(ctx, ex, featureID)
		if err != nil {
			return nil, err
		}
		if road == nil {
			return nil, core.Invalid("道路要素不存在：" + featureID)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// prepareDistrictAccounts 归一化绑定账号：去重并校验角色均为片区经理（AREA_MANAGER）。
func (s *AdminService) prepareDistrictAccounts(ctx context.Context, ex data.Ex,
	raw []int64) ([]int64, error) {
	ids := make([]int64, 0, len(raw))
	seen := make(map[int64]bool, len(raw))
	for _, id := range raw {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) > maxDistrictAccounts {
		return nil, core.Invalid("绑定账号数量不能超过 " + strconv.Itoa(maxDistrictAccounts) + " 个")
	}
	for _, id := range ids {
		if err := validateDistrictAccount(ctx, ex, id); err != nil {
			return nil, err
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}

// validateDistrictAccount 绑定对象必须是已存在的片区经理账号（片区经理负责片区道路审核）。
func validateDistrictAccount(ctx context.Context, ex data.Ex, accountID int64) error {
	if accountID <= 0 {
		return core.Invalid("请选择要绑定的账号")
	}
	user, err := data.FindUserByID(ctx, ex, accountID)
	if err != nil {
		return err
	}
	if user == nil {
		return core.Invalid("绑定账号不存在：" + strconv.FormatInt(accountID, 10))
	}
	baseRole, err := data.ResolveBaseRole(ctx, ex, string(user.Role))
	if err != nil {
		return err
	}
	if baseRole != core.RoleAreaManager {
		return core.Invalid("只能绑定片区经理账号：" + user.Name + "（" + user.Account + "）")
	}
	return nil
}
