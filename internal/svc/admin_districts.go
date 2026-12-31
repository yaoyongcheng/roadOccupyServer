package svc

import (
	"context"
	"math"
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

// 手动分段阈值（地图坐标单位，当前地图 viewBox 宽 400）：
//   - splitClickTolerance：点击位置到道路中心线的最大距离，超过视为没点在路上；
//   - splitMinPieceLength：分段后每一段的最短长度，点太靠近端点时不产生退化段。
const (
	splitClickTolerance = 8.0
	splitMinPieceLength = 1.0
)

// SplitDistrictRoad 在指定位置把一条道路 / 路段人为打断为两段，并把其中一段划入当前片区：
//   - 两段名称均与原道路完全一致（数据库里仍是同一个路名）；
//   - take=before 表示「道路起点到断点」那一段划入当前片区，after 表示「断点到道路终点」；
//   - 原片区对整条道路的覆盖保持不变（两段都保留原片区归属，交界共用道路拆分后仍是共用）；
//   - 分段 id = 原始道路 id + "-" + 段序号；原道路行保留供历史单据引用，地图上用分段替换。
func (s *AdminService) SplitDistrictRoad(ctx context.Context, id int64,
	req *DistrictRoadSplitRequest) (*core.DistrictRoadSplitResultVO, error) {
	take := strings.ToLower(strings.TrimSpace(req.Take))
	if take == "" {
		take = "after"
	}
	if take != "before" && take != "after" {
		return nil, core.Invalid("分段选择方式不正确")
	}
	var result *core.DistrictRoadSplitResultVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		district, err := data.FindDistrictByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if district == nil {
			return core.NotFound("道路片区不存在")
		}
		road, err := data.FindRoad(ctx, ex, req.FeatureID)
		if err != nil {
			return err
		}
		if road == nil {
			return core.Invalid("道路要素不存在：" + req.FeatureID)
		}
		points := ParseJSONPoints(road.PointsJSON)
		if len(points) < 2 {
			return core.State("该道路缺少几何数据，无法分段")
		}
		total := polylineLength(points)
		arc, distance := nearestArcOnPolyline(points, [2]float64{req.X, req.Y})
		if distance > splitClickTolerance {
			return core.Invalid("点击位置不在该道路上，请在道路上重新点击")
		}
		if arc < splitMinPieceLength || total-arc < splitMinPieceLength {
			return core.State("点击位置太靠近道路端点，无法在该处分段")
		}
		parentID := road.FeatureID
		if trimmed := strings.TrimSpace(road.ParentFeatureID); trimmed != "" {
			parentID = trimmed
		}
		nextNo, err := data.MaxRoadSegmentNo(ctx, ex, parentID)
		if err != nil {
			return err
		}
		noBefore, err := nextFreeSegmentNo(ctx, ex, parentID, nextNo+1)
		if err != nil {
			return err
		}
		noAfter, err := nextFreeSegmentNo(ctx, ex, parentID, noBefore+1)
		if err != nil {
			return err
		}
		beforePoints := slicePolylineByArc(points, 0, arc)
		afterPoints := slicePolylineByArc(points, arc, total)
		if len(beforePoints) < 2 || len(afterPoints) < 2 {
			return core.State("点击位置无法分段，请重新点击")
		}
		// 分段长度按原道路的长度比例换算为真实米数，与原始道路 / 自动分段口径一致
		mapLength := polylineLength(points)
		lengthScale := 1.0
		if mapLength > 0 && road.LengthM > 0 {
			lengthScale = road.LengthM / mapLength
		}
		makeSegment := func(segmentNo int, piecePoints [][2]float64) *core.Road {
			return &core.Road{
				FeatureID:       segmentFeatureID(parentID, segmentNo),
				ParentFeatureID: parentID,
				SegmentNo:       segmentNo,
				Name:            road.Name,
				Area:            road.Area,
				RoadType:        road.RoadType,
				PointsJSON:      PointsJSON(piecePoints),
				LengthM:         math.Round(polylineLength(piecePoints)*lengthScale*10) / 10,
				WidthM:          road.WidthM,
				AllowHalf:       road.AllowHalf,
				SortNo:          road.SortNo,
				BuildingName:    road.BuildingName,
				NameSource:      road.NameSource,
			}
		}
		beforeSegment := makeSegment(noBefore, beforePoints)
		afterSegment := makeSegment(noAfter, afterPoints)
		taken, kept := afterSegment, beforeSegment
		if take == "before" {
			taken, kept = beforeSegment, afterSegment
		}
		owners, err := data.DistrictIDsByRoad(ctx, ex, road.FeatureID)
		if err != nil {
			return err
		}
		if err := data.UpsertRoad(ctx, ex, beforeSegment); err != nil {
			return err
		}
		if err := data.UpsertRoad(ctx, ex, afterSegment); err != nil {
			return err
		}
		if strings.TrimSpace(road.ParentFeatureID) != "" {
			// 被拆分的本身是分段：旧分段行不再出现在地图上（有历史引用则转为普通历史道路）
			if err := data.RemoveRoadSegmentRow(ctx, ex, road.FeatureID); err != nil {
				return err
			}
		}
		now := time.Now()
		if err := data.DetachDistrictRoad(ctx, ex, road.FeatureID); err != nil {
			return err
		}
		if err := data.AttachDistrictRoad(ctx, ex, district.ID, taken.FeatureID, now); err != nil {
			return err
		}
		seen := make(map[int64]bool, len(owners))
		for _, owner := range owners {
			if seen[owner] {
				continue
			}
			seen[owner] = true
			// 原片区对整条道路的覆盖不因分段丢失：两段都保留原片区归属（交界共用道路拆分后
			// 两段仍同时归属原片区）；当前片区只拿走其中一段（若当前片区原本就是归属方则两段都归它）
			if err := data.AttachDistrictRoad(ctx, ex, owner, beforeSegment.FeatureID, now); err != nil {
				return err
			}
			if err := data.AttachDistrictRoad(ctx, ex, owner, afterSegment.FeatureID, now); err != nil {
				return err
			}
		}
		if err := data.AttachDistrictRoad(ctx, ex, district.ID, taken.FeatureID, now); err != nil {
			return err
		}
		if err := data.UpdateDistrict(ctx, ex, district.ID, district.Name, district.Description, district.Color, now); err != nil {
			return err
		}
		saved, err := data.FindDistrictByID(ctx, ex, district.ID)
		if err != nil {
			return err
		}
		if saved == nil {
			return core.NotFound("道路片区不存在")
		}
		result = &core.DistrictRoadSplitResultVO{
			District: saved,
			Split: &core.DistrictRoadSplitVO{
				ParentFeatureID: parentID,
				Name:            road.Name,
				TakenFeatureID:  taken.FeatureID,
				KeptFeatureID:   kept.FeatureID,
				Segments: []core.DistrictRoadSplitSegmentVO{
					{FeatureID: beforeSegment.FeatureID, Name: beforeSegment.Name, LengthM: beforeSegment.LengthM, SegmentNo: beforeSegment.SegmentNo},
					{FeatureID: afterSegment.FeatureID, Name: afterSegment.Name, LengthM: afterSegment.LengthM, SegmentNo: afterSegment.SegmentNo},
				},
			},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if s.snapshots != nil {
		s.snapshots.RefreshDerivedRoads(ctx)
	}
	return result, nil
}

// nextFreeSegmentNo 从 start 开始找一个未被占用的分段序号（feature_id 不与现有道路冲突）。
func nextFreeSegmentNo(ctx context.Context, ex data.Ex, parentID string, start int) (int, error) {
	for segmentNo := start; ; segmentNo++ {
		existing, err := data.FindRoad(ctx, ex, segmentFeatureID(parentID, segmentNo))
		if err != nil {
			return 0, err
		}
		if existing == nil {
			return segmentNo, nil
		}
	}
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
// 交界处的道路允许同时归属多个片区：保存时只覆盖当前片区自己的道路集合，
// 不影响其它片区已有的归属（见 data.ReplaceDistrictRoads）。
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
	user, err := data.FindUserByIDInProject(ctx, ex, accountID)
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
