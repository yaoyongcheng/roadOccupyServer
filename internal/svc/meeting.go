package svc

import (
	"context"
	"time"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// MeetingService 次日协调会：冲突分组、通过原单、一键确认生成次日占道总图。
type MeetingService struct {
	store    *data.Store
	conflict *ConflictService
	mapper   *ApplicationMapper
	roads    *RoadCatalog
}

func NewMeetingService(store *data.Store, conflict *ConflictService, mapper *ApplicationMapper,
	roads *RoadCatalog) *MeetingService {
	return &MeetingService{store: store, conflict: conflict, mapper: mapper, roads: roads}
}

// Meeting 次日协调会视图（待审批数量 + 冲突分组）。
func (s *MeetingService) Meeting(ctx context.Context, date *core.Date) (core.MeetingVO, error) {
	target := targetDate(date)
	var vo core.MeetingVO
	err := s.store.Read(ctx, func(ex data.Ex) error {
		groups, err := s.conflict.Groups(ctx, target)
		if err != nil {
			return err
		}
		pending, err := data.CountApplicationsByDateAndStatus(ctx, ex, target, core.StatusPending)
		if err != nil {
			return err
		}
		pendingSite, err := data.CountApplicationsByDateAndStatus(ctx, ex, target, core.StatusSitePending)
		if err != nil {
			return err
		}
		pending += pendingSite
		groupVOs, err := s.toVOs(ctx, groups)
		if err != nil {
			return err
		}
		vo = core.MeetingVO{
			Date:          target,
			MeetingWindow: "16:00–17:00",
			PendingCount:  pending,
			ConflictCount: len(groupVOs),
			Groups:        groupVOs,
		}
		return nil
	})
	return vo, err
}

// Groups 冲突分组列表。
func (s *MeetingService) Groups(ctx context.Context, date *core.Date) ([]core.ConflictGroupVO, error) {
	groups, err := s.conflict.Groups(ctx, targetDate(date))
	if err != nil {
		return nil, err
	}
	return s.toVOs(ctx, groups)
}

// Group 单条道路的冲突分组。
func (s *MeetingService) Group(ctx context.Context, date *core.Date, featureID string) (core.ConflictGroupVO, error) {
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

// Confirm 全部确认并生成次日占道总图（仍有冲突时需 force=true）。
func (s *MeetingService) Confirm(ctx context.Context, date *core.Date, force bool,
	user *core.Principal) (core.MeetingResultVO, error) {
	target := targetDate(date)
	groups, err := s.conflict.Groups(ctx, target)
	if err != nil {
		return core.MeetingResultVO{}, err
	}
	var vo core.MeetingResultVO
	err = s.store.Write(ctx, func(ex data.Ex) error {
		if len(groups) > 0 && !force {
			groupVOs, err := s.toVOs(ctx, groups)
			if err != nil {
				return err
			}
			return core.NewErrorDetails(core.CodeConflictExists,
				"还有 "+itoa(len(groupVOs))+" 处冲突，确认后剩余待审批将全部置为已通过", groupVOs)
		}
		pending, err := data.FindApplicationsByDateAndStatus(ctx, ex, target, core.StatusPending)
		if err != nil {
			return err
		}
		// 已过片区经理、等场保部的单也要一起确认，否则协调会确认后还挂在待审批
		pendingSite, err := data.FindApplicationsByDateAndStatus(ctx, ex, target, core.StatusSitePending)
		if err != nil {
			return err
		}
		pending = append(pending, pendingSite...)
		now := time.Now()
		for _, app := range pending {
			base := len(app.History)
			app.Status = core.StatusApproved
			fillApproval(app, user, now, core.ActionApprove, "协调会确认", nil)
			app.UpdatedAt = core.Timestamp{Time: now}
			app.History = append(app.History, historyEntry("协调会确认通过", user, nil, now))
			if err := data.UpdateApplication(ctx, ex, app); err != nil {
				return err
			}
			if base < len(app.History) {
				entries := make([]core.ApplicationHistory, 0, len(app.History)-base)
				for _, entry := range app.History[base:] {
					if entry.ApplicationID == 0 {
						entry.ApplicationID = app.ID
					}
					entries = append(entries, entry)
				}
				if err := data.InsertHistory(ctx, ex, app.ID, entries); err != nil {
					return err
				}
			}
		}
		vo = core.MeetingResultVO{
			Date:          target,
			ApprovedCount: len(pending),
			ConflictCount: len(groups),
			Message:       "次日占道总图已生成",
		}
		return nil
	})
	return vo, err
}

func (s *MeetingService) toVOs(ctx context.Context, groups []core.ConflictGroup) ([]core.ConflictGroupVO, error) {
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
			Key:          group.GroupKey(),
			Date:         group.Date,
			FeatureID:    group.FeatureID,
			RoadName:     roadName,
			Severity:     severity,
			SeverityLabel: group.Severity.Label(),
			OverlapText:  group.OverlapText(),
			Applications: apps,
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
