package svc

import (
	"context"
	"time"

	"roadoccupy.local/server/internal/core"
)

// ConflictGroupService 占道冲突分组：按「道路 + 重叠时段」把同一天的单据聚成组。
//
// 协调会（次日占道总图确认）已下线，这里只保留冲突分组查询，供场保部工作台与
// /api/conflicts 使用；分组结果不落库，每次都按当前单据实时计算。
type ConflictGroupService struct {
	conflict *ConflictService
	mapper   *ApplicationMapper
	roads    *RoadCatalog
}

func NewConflictGroupService(conflict *ConflictService, mapper *ApplicationMapper,
	roads *RoadCatalog) *ConflictGroupService {
	return &ConflictGroupService{conflict: conflict, mapper: mapper, roads: roads}
}

// Groups 冲突分组列表。
func (s *ConflictGroupService) Groups(ctx context.Context, date *core.Date) ([]core.ConflictGroupVO, error) {
	groups, err := s.conflict.Groups(ctx, targetDate(date))
	if err != nil {
		return nil, err
	}
	return s.toVOs(ctx, groups)
}

// Group 单条道路的冲突分组。
func (s *ConflictGroupService) Group(ctx context.Context, date *core.Date, featureID string) (core.ConflictGroupVO, error) {
	list, err := s.Groups(ctx, date)
	if err != nil {
		return core.ConflictGroupVO{}, err
	}
	for _, group := range list {
		if group.FeatureID == featureID {
			return group, nil
		}
	}
	return core.ConflictGroupVO{}, core.NotFound("这组冲突已经处理完")
}

func (s *ConflictGroupService) toVOs(ctx context.Context, groups []core.ConflictGroup) ([]core.ConflictGroupVO, error) {
	list := make([]core.ConflictGroupVO, 0, len(groups))
	for _, group := range groups {
		apps := make([]core.ApplicationSummaryVO, 0, len(group.Applications))
		severity := string(group.Severity)
		for _, app := range group.Applications {
			severityValue := severity
			vo, err := s.mapper.ToSummary(ctx, app, true, &severityValue)
			if err != nil {
				return nil, err
			}
			apps = append(apps, vo)
		}
		roadName := group.FeatureID
		road, err := s.roads.Find(ctx, group.FeatureID)
		if err != nil {
			return nil, err
		}
		if road != nil {
			roadName = road.Name
		}
		list = append(list, core.ConflictGroupVO{
			Key:           group.GroupKey(),
			Date:          group.Date,
			FeatureID:     group.FeatureID,
			RoadName:      roadName,
			Severity:      severity,
			SeverityLabel: group.Severity.Label(),
			OverlapText:   group.OverlapText(),
			Applications:  apps,
		})
	}
	return list, nil
}

func targetDate(date *core.Date) core.Date {
	if date != nil && !date.IsZero() {
		return *date
	}
	// 劳务端按「当天 18:00 → 次日 18:00」申请，协调会默认看当天的单据
	return core.DateOf(time.Now())
}
