package svc

import (
	"context"
	"sort"
	"strconv"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// ConflictService 冲突引擎。
//
// 判定口径（两条同时成立才算冲突）：
//  1. 同一路段：两张单都存在同一条路段要素（featureId）的占道段；
//  2. 占道时间有重叠：在这条路段上各自车辆的占道起止时刻有交集（> 0 分钟）。
//
// 注意用的是「占道时间」（车辆级），不是「申请时段」（周期窗口 18:00 → 次日 18:00）；
// 用周期窗口判会把同一周期内先后错开的单子误判成冲突。
// 参与判定的状态：待审批 / 预审批 / 已审批（草稿、已驳回不占道）。
// 双方在该路段均为全幅 → 严重，其余 → 一般。冲突不阻断提交，留给协调会处理。
type ConflictService struct {
	store      *data.Store
	roads      *RoadCatalog
	properties *config.Config
}

func NewConflictService(store *data.Store, roads *RoadCatalog, cfg *config.Config) *ConflictService {
	return &ConflictService{store: store, roads: roads, properties: cfg}
}

// OpenStatuses 参与冲突判定的状态：待片区经理、待场保部、已审批。
func OpenStatuses() []core.AppStatus {
	return []core.AppStatus{core.StatusPending, core.StatusSitePending, core.StatusApproved}
}

// Hits 单张单据对外的冲突命中列表。
// 跨日单据要把覆盖到的每一天的池子合并起来判定，否则「昨天起跨到今天」的单
// 与「今天的单」之间只能单向判出冲突。
func (s *ConflictService) Hits(ctx context.Context, self *core.Application) ([]core.ConflictHitVO, error) {
	if self.ApplyDate.IsZero() {
		return []core.ConflictHitVO{}, nil
	}
	var pool []*core.Application
	err := s.store.Read(ctx, func(ex data.Ex) error {
		groups := make([][]*core.Application, 0, 2)
		for _, date := range slotDates(self) {
			loaded, err := data.FindApplicationsByDateAndStatuses(ctx, ex, date, OpenStatuses())
			if err != nil {
				return err
			}
			groups = append(groups, loaded)
		}
		pool = mergePools(groups...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.HitsIn(ctx, self, pool)
}

// HitsIn 在给定候选池内判定冲突（列表页批量读池后用这个，避免 N+1）。
func (s *ConflictService) HitsIn(ctx context.Context, self *core.Application, pool []*core.Application) ([]core.ConflictHitVO, error) {
	hits := make([]core.ConflictHitVO, 0)
	if len(self.Segments) == 0 {
		return hits, nil
	}
	seen := make(map[string]bool, len(self.Segments))
	for _, other := range pool {
		if other.ID != 0 && other.ID == self.ID {
			continue
		}
		if !other.Status.IsOpen() {
			continue
		}
		for _, segment := range self.Segments {
			// 同一路段在本单里可能重复出现（分段录入），只算一次
			key := otherKey(other.ID, segment.FeatureID)
			if seen[key] {
				continue
			}
			otherType, ok := other.TypeOn(segment.FeatureID)
			if !ok {
				continue
			}
			// 只有当两张单在这条路上的「占道时间」有交集才算冲突
			overlap := core.OccupyOverlapMinutes(self, other, segment.FeatureID)
			if !s.conflicting(overlap) {
				continue
			}
			seen[key] = true
			severity := core.SeverityGeneral
			if segment.OccupyType == core.OccupyFull && otherType == core.OccupyFull {
				severity = core.SeveritySevere
			}
			roadName := segment.FeatureID
			if road, err := s.roads.Find(ctx, segment.FeatureID); err != nil {
				return nil, err
			} else if road != nil {
				roadName = road.Name
			}
			// 冲突提示展示四字单位别名（完整全称仍保留在 applicant_unit）
			otherUnit := other.UnitShort
			if otherUnit == "" {
				otherUnit = other.ApplicantUnit
			}
			hits = append(hits, core.ConflictHitVO{
				OtherID:        other.ID,
				OtherCode:      other.Code,
				FeatureID:      segment.FeatureID,
				RoadName:       roadName,
				Severity:       string(severity),
				SeverityLabel:  severity.Label(),
				OverlapMinutes: overlap,
				OtherUnit:      otherUnit,
				OtherPurpose:   other.Purpose,
				OtherTime:      other.SlotText(),
				OtherType:      otherType.Label(),
				SelfTime:       self.SlotText(),
			})
		}
	}
	// 严重冲突优先，其次重叠时长倒序
	sort.SliceStable(hits, func(i, j int) bool {
		severeI := hits[i].Severity == string(core.SeveritySevere)
		severeJ := hits[j].Severity == string(core.SeveritySevere)
		if severeI != severeJ {
			return severeI
		}
		return hits[i].OverlapMinutes > hits[j].OverlapMinutes
	})
	return hits, nil
}

// conflicting 重叠分钟数是否构成冲突。
//
// 默认口径：同路段上占道时间只要有交集（> 0 分钟）就是冲突；
// 若把 OCCUPY_CONFLICT_OVERLAP_MINUTES 调成正数，则只在重叠达到该分钟数时才判冲突。
func (s *ConflictService) conflicting(overlap int) bool {
	if overlap <= 0 {
		return false
	}
	threshold := s.properties.Occupy.ConflictOverlapMinutes
	return threshold <= 0 || overlap >= threshold
}

// otherKey 冲突命中的去重键：对手单据 + 路段。
func otherKey(id int64, featureID string) string {
	return strconv.FormatInt(id, 10) + "|" + featureID
}

// IsConflicting 是否与池内任一单据冲突。
func (s *ConflictService) IsConflicting(ctx context.Context, self *core.Application, pool []*core.Application) (bool, error) {
	hits, err := s.HitsIn(ctx, self, pool)
	if err != nil {
		return false, err
	}
	return len(hits) > 0, nil
}

// Groups 某一天的全部冲突分组（协调会 / 冲突对比 / 管理端列表标记）。
func (s *ConflictService) Groups(ctx context.Context, date core.Date) ([]core.ConflictGroup, error) {
	pool, err := s.Pool(ctx, date)
	if err != nil {
		return nil, err
	}
	return s.GroupsIn(ctx, date, pool), nil
}

// GroupsIn 在给定候选池内做冲突分组。
func (s *ConflictService) GroupsIn(ctx context.Context, date core.Date, pool []*core.Application) []core.ConflictGroup {
	buckets := make(map[string][]*core.Application)
	order := make([]string, 0, len(pool))
	for _, app := range pool {
		if !app.Status.IsOpen() {
			continue
		}
		seen := make(map[string]bool, len(app.Segments))
		for _, segment := range app.Segments {
			if seen[segment.FeatureID] {
				continue
			}
			seen[segment.FeatureID] = true
			if _, ok := buckets[segment.FeatureID]; !ok {
				order = append(order, segment.FeatureID)
			}
			buckets[segment.FeatureID] = append(buckets[segment.FeatureID], app)
		}
	}

	groups := make([]core.ConflictGroup, 0)
	for _, featureID := range order {
		list := buckets[featureID]
		if len(list) < 2 {
			continue
		}
		involved := make(map[int64]bool, len(list))
		severe := false
		maxOverlap := 0
		for i := 0; i < len(list); i++ {
			for j := i + 1; j < len(list); j++ {
				a, b := list[i], list[j]
				// 这条路段上的占道时间重叠（不是申请时段）
				overlap := core.OccupyOverlapMinutes(a, b, featureID)
				if !s.conflicting(overlap) {
					continue
				}
				involved[a.ID] = true
				involved[b.ID] = true
				if overlap > maxOverlap {
					maxOverlap = overlap
				}
				typeA, okA := a.TypeOn(featureID)
				typeB, okB := b.TypeOn(featureID)
				if okA && okB && typeA == core.OccupyFull && typeB == core.OccupyFull {
					severe = true
				}
			}
		}
		if len(involved) == 0 {
			continue
		}
		apps := make([]*core.Application, 0, len(involved))
		for _, app := range list {
			if involved[app.ID] {
				apps = append(apps, app)
			}
		}
		sortBySubmitted(apps)
		severity := core.SeverityGeneral
		if severe {
			severity = core.SeveritySevere
		}
		groups = append(groups, core.ConflictGroup{
			Date:         date,
			FeatureID:    featureID,
			Severity:     severity,
			Applications: apps,
			MaxOverlap:   maxOverlap,
		})
	}

	// 严重分组优先，同级别按路段 id
	sort.SliceStable(groups, func(i, j int) bool {
		severeI := groups[i].Severity == core.SeveritySevere
		severeJ := groups[j].Severity == core.SeveritySevere
		if severeI != severeJ {
			return severeI
		}
		return groups[i].FeatureID < groups[j].FeatureID
	})
	return groups
}

// HasConflictOn 指定道路上这批申请之间是否存在冲突（总图着色用）。
func (s *ConflictService) HasConflictOn(featureID string, apps []*core.Application) bool {
	for i := 0; i < len(apps); i++ {
		for j := i + 1; j < len(apps); j++ {
			if !s.conflicting(core.OccupyOverlapMinutes(apps[i], apps[j], featureID)) {
				continue
			}
			_, okA := apps[i].TypeOn(featureID)
			_, okB := apps[j].TypeOn(featureID)
			if okA && okB {
				return true
			}
		}
	}
	return false
}

// Pool 某一天参与冲突判定的申请池。
func (s *ConflictService) Pool(ctx context.Context, date core.Date) ([]*core.Application, error) {
	var apps []*core.Application
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, err := data.FindApplicationsByDateAndStatuses(ctx, ex, date, OpenStatuses())
		if err != nil {
			return err
		}
		apps = loaded
		return nil
	})
	return apps, err
}

// sortBySubmitted 提交时间升序（空值排最后），再按创建时间升序（空值排最后）。
func sortBySubmitted(apps []*core.Application) {
	sort.SliceStable(apps, func(i, j int) bool {
		a, b := apps[i], apps[j]
		switch {
		case a.SubmittedAt != nil && b.SubmittedAt != nil:
			if !a.SubmittedAt.Time.Equal(b.SubmittedAt.Time) {
				return a.SubmittedAt.Time.Before(b.SubmittedAt.Time)
			}
		case a.SubmittedAt != nil:
			return true
		case b.SubmittedAt != nil:
			return false
		}
		return a.CreatedAt.Time.Before(b.CreatedAt.Time)
	})
}
