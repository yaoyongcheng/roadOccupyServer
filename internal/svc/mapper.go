package svc

import (
	"context"

	"roadoccupy.local/server/internal/core"
)

// ApplicationMapper 实体到 VO 的装配，集中处理展示文本与按钮状态。
type ApplicationMapper struct {
	roads *RoadCatalog
}

func NewApplicationMapper(roads *RoadCatalog) *ApplicationMapper {
	return &ApplicationMapper{roads: roads}
}

func (m *ApplicationMapper) ToSummary(ctx context.Context, app *core.Application, conflict bool, severity *string) (core.ApplicationSummaryVO, error) {
	occupyType := ""
	occupyText := ""
	if len(app.Segments) == 0 {
		occupyType = string(app.DefaultOccupy)
		occupyText = core.OccupyText(app.DefaultOccupy)
	} else {
		types := make([]core.OccupyType, 0, len(app.Segments))
		seen := make(map[core.OccupyType]bool, 2)
		for _, segment := range app.Segments {
			if !seen[segment.OccupyType] {
				seen[segment.OccupyType] = true
				types = append(types, segment.OccupyType)
			}
		}
		if len(types) == 1 {
			occupyType = string(types[0])
			occupyText = types[0].Label()
		} else {
			occupyType = "MIXED"
			occupyText = "全占/半占"
		}
	}

	roadNames, err := m.RoadNames(ctx, app)
	if err != nil {
		return core.ApplicationSummaryVO{}, err
	}
	segments, err := m.Segments(ctx, app)
	if err != nil {
		return core.ApplicationSummaryVO{}, err
	}

	return core.ApplicationSummaryVO{
		ID:               app.ID,
		Code:             app.Code,
		OwnerID:          app.OwnerID,
		Status:           string(app.Status),
		StatusLabel:      app.Status.Label(),
		Source:           string(app.Source),
		SourceLabel:      app.Source.Label(),
		OccupyType:       occupyType,
		OccupyText:       occupyText,
		RoadNames:        roadNames,
		ApplyDate:        app.ApplyDate,
		ApplyEndDate:     app.ApplyEndDate,
		StartTime:        app.StartTime,
		EndTime:          app.EndTime,
		SlotText:         SlotText(app),
		ApplicantUnit:    app.ApplicantUnit,
		UnitShort:        app.UnitShort,
		Contact:          app.Contact,
		Phone:            app.Phone,
		Purpose:          app.Purpose,
		Reason:           app.Reason,
		Segments:         segments,
		Vehicles:         m.Vehicles(app),
		SubmittedAt:      app.SubmittedAt,
		CreatedAt:        stampPtr(app.CreatedAt),
		UpdatedAt:        stampPtr(app.UpdatedAt),
		Conflict:         conflict,
		ConflictSeverity: severity,
	}, nil
}

func (m *ApplicationMapper) ToDetail(ctx context.Context, app *core.Application, complaints []core.ComplaintVO,
	conflicts []core.ConflictHitVO, user *core.Principal) (core.ApplicationDetailVO, error) {
	segments, err := m.Segments(ctx, app)
	if err != nil {
		return core.ApplicationDetailVO{}, err
	}
	if complaints == nil {
		complaints = make([]core.ComplaintVO, 0)
	}
	if conflicts == nil {
		conflicts = make([]core.ConflictHitVO, 0)
	}
	safety := make([]string, 0, len(app.Safety))
	for _, measure := range app.Safety {
		safety = append(safety, measure.Measure)
	}
	return core.ApplicationDetailVO{
		ID:                app.ID,
		Code:              app.Code,
		Status:            string(app.Status),
		StatusLabel:       app.Status.Label(),
		StatusSentence:    statusSentence(app),
		Source:            string(app.Source),
		SourceLabel:       app.Source.Label(),
		OwnerID:           app.OwnerID,
		ApplicantUnit:     app.ApplicantUnit,
		UnitShort:         app.UnitShort,
		Contact:           app.Contact,
		Phone:             app.Phone,
		Reason:            app.Reason,
		Purpose:           app.Purpose,
		ApplyDate:         app.ApplyDate,
		ApplyEndDate:      app.ApplyEndDate,
		StartTime:         app.StartTime,
		EndTime:           app.EndTime,
		SlotText:          SlotText(app),
		DefaultOccupy:     string(app.DefaultOccupy),
		DefaultOccupyText: core.OccupyText(app.DefaultOccupy),
		Remark:            app.Remark,
		SubmittedAt:       app.SubmittedAt,
		CreatedAt:         stampPtr(app.CreatedAt),
		UpdatedAt:         stampPtr(app.UpdatedAt),
		Segments:          segments,
		Vehicles:          m.Vehicles(app),
		Safety:            safety,
		History:           m.History(app),
		Complaints:        complaints,
		Conflicts:         conflicts,
		AreaApproval:      m.AreaApproval(app),
		Approval:          m.Approval(app),
		Actions:           Actions(app, user),
		Conflict:          len(conflicts) > 0,
	}, nil
}

func (m *ApplicationMapper) Segments(ctx context.Context, app *core.Application) ([]core.SegmentVO, error) {
	list := make([]core.SegmentVO, 0, len(app.Segments))
	for _, segment := range app.Segments {
		road, err := m.roads.Find(ctx, segment.FeatureID)
		if err != nil {
			return nil, err
		}
		roadName := segment.FeatureID
		area := ""
		lengthM := 0.0
		if road != nil {
			roadName = road.Name
			area = road.Area
			lengthM = road.LengthM
		}
		rangeMode := string(segment.RangeMode)
		if rangeMode == "" {
			rangeMode = string(core.RangeAll)
		}
		list = append(list, core.SegmentVO{
			FeatureID:    segment.FeatureID,
			RoadName:     roadName,
			Area:         area,
			RoadLengthM:  lengthM,
			RangeMode:    rangeMode,
			StartM:       segment.StartM,
			EndM:         segment.EndM,
			OccupyType:   string(segment.OccupyType),
			OccupyText:   segment.OccupyType.Label(),
			ChainageText: core.SegmentText(road, segment.StartM, segment.EndM),
		})
	}
	return list, nil
}

func (m *ApplicationMapper) Vehicles(app *core.Application) []core.VehicleVO {
	// segment_id -> featureId，供前端按路段分组显示车辆。
	featureOf := make(map[int64]string, len(app.Segments))
	for _, segment := range app.Segments {
		if segment.ID != 0 {
			featureOf[segment.ID] = segment.FeatureID
		}
	}
	list := make([]core.VehicleVO, 0, len(app.Vehicles))
	for _, vehicle := range app.Vehicles {
		name := vehicle.VehicleType
		if vehicle.VehicleType == "其他" && vehicle.Note != nil && !isBlank(*vehicle.Note) {
			name = *vehicle.Note
		}
		vo := core.VehicleVO{
			Type:        vehicle.VehicleType,
			Count:       vehicle.Quantity,
			Note:        vehicle.Note,
			AtM:         vehicle.AtM,
			DisplayText: name + "×" + itoa(vehicle.Quantity),
		}
		if vehicle.SegmentID != nil {
			vo.FeatureID = featureOf[*vehicle.SegmentID]
		}
		if vehicle.StartTime != nil {
			vo.StartTime = *vehicle.StartTime
		}
		if vehicle.EndTime != nil {
			vo.EndTime = *vehicle.EndTime
		}
		if vehicle.OccupyType != nil {
			vo.OccupyType = string(*vehicle.OccupyType)
			vo.OccupyText = vehicle.OccupyType.Label()
		}
		list = append(list, vo)
	}
	return list
}

func (m *ApplicationMapper) History(app *core.Application) []core.HistoryVO {
	list := make([]core.HistoryVO, 0, len(app.History))
	for _, entry := range app.History {
		list = append(list, core.HistoryVO{
			Time:     core.Stamp(entry.OccurredAt),
			Operator: entry.OperatorName,
			Action:   entry.Action,
			Changes:  core.ReadChanges(entry.ChangesJSON),
		})
	}
	return list
}

func (m *ApplicationMapper) AreaApproval(app *core.Application) *core.ApprovalVO {
	if app.AreaApproverName == nil {
		return nil
	}
	vo := &core.ApprovalVO{
		ApproverID: app.AreaApproverID,
		Approver:   *app.AreaApproverName,
		Dept:       strValue(app.AreaApproverDept),
		Time:       app.AreaApprovedAt,
		Opinion:    app.AreaOpinion,
	}
	if app.AreaAction != nil {
		action := string(*app.AreaAction)
		vo.Action = &action
		vo.ActionText = app.AreaAction.Label()
	}
	return vo
}

func (m *ApplicationMapper) Approval(app *core.Application) *core.ApprovalVO {
	if app.ApproverName == nil {
		return nil
	}
	vo := &core.ApprovalVO{
		ApproverID: app.ApproverID,
		Approver:   *app.ApproverName,
		Dept:       strValue(app.ApproverDept),
		Time:       app.ApprovedAt,
		Opinion:    app.ApprovalOpinion,
		AdjustNote: app.AdjustNote,
	}
	if app.ApprovalAction != nil {
		action := string(*app.ApprovalAction)
		vo.Action = &action
		vo.ActionText = app.ApprovalAction.Label()
	}
	return vo
}

func (m *ApplicationMapper) RoadNames(ctx context.Context, app *core.Application) (string, error) {
	if len(app.Segments) == 0 {
		return "未选路段", nil
	}
	names := make([]string, 0, len(app.Segments))
	for _, segment := range app.Segments {
		road, err := m.roads.Find(ctx, segment.FeatureID)
		if err != nil {
			return "", err
		}
		if road == nil {
			names = append(names, segment.FeatureID)
			continue
		}
		names = append(names, road.Name)
	}
	return join(names, "、"), nil
}

// SlotText 时段摘要：同日 12-08 08:00-12:00；跨日 12-08 18:00-12-09 18:00。
func SlotText(app *core.Application) string {
	if app.ApplyDate.IsZero() {
		return ""
	}
	raw := string(app.ApplyDate)
	if len(raw) < 10 {
		return ""
	}
	head := raw[5:7] + "-" + raw[8:10] + " " + app.StartTime
	if app.ApplyEndDate != nil && !app.ApplyEndDate.IsZero() {
		endRaw := string(*app.ApplyEndDate)
		if len(endRaw) >= 10 {
			head += "-" + endRaw[5:7] + "-" + endRaw[8:10] + " " + app.EndTime
			return head
		}
	}
	return head + "-" + app.EndTime
}

// Actions 按钮可用状态。
// 审批按钮按「当前处在哪一级」给：片区经理只能批 PENDING，场保部只能批 SITE_PENDING，
// 越级由服务层和这里双重拦住。
func Actions(app *core.Application, user *core.Principal) core.ActionFlagsVO {
	owner := app.OwnerID == user.ID
	approver := user.IsApprover()
	manager := user.IsManager()
	status := app.Status
	return core.ActionFlagsVO{
		CanWithdraw: owner && !approver && status == core.StatusPending,
		CanResubmit: owner && !approver && status == core.StatusRejected,
		CanContinue: owner && !approver && status == core.StatusDraft,
		CanComplain: owner && !approver && status != core.StatusDraft,
		CanApprove: (user.IsAreaManager() && status == core.StatusPending) ||
			(manager && status == core.StatusSitePending),
		CanEdit: manager && (status == core.StatusPending || status == core.StatusSitePending ||
			status == core.StatusApproved),
	}
}

func statusSentence(app *core.Application) string {
	switch app.Status {
	case core.StatusPending:
		return "待审批，等待片区经理审批"
	case core.StatusSitePending:
		return "待审批，片区经理已审批，等待场保部审批"
	case core.StatusApproved:
		if app.AdjustNote != nil && *app.AdjustNote != "" {
			return "已通过。场保部已调整本单，请按调整说明落实现场"
		}
		return "已通过，请按安全措施落实现场"
	case core.StatusRejected:
		return "已驳回，可修改后重新提交"
	case core.StatusExpired:
		return "占道已结束，本单已完成"
	default:
		return "草稿未提交"
	}
}

/* ------------------------------ 投诉单装配 ------------------------------ */

func ToComplaintVO(complaint *core.Complaint) core.ComplaintVO {
	photos := make([]string, 0, len(complaint.Photos))
	for _, photo := range complaint.Photos {
		photos = append(photos, photo.PhotoURL)
	}
	var reply *core.ComplaintReplyVO
	if complaint.Status == core.ComplaintReplied && complaint.ReplyAt != nil {
		reply = &core.ComplaintReplyVO{
			Operator: strValue(complaint.ReplyOperator),
			Dept:     strValue(complaint.ReplyDept),
			Time:     complaint.ReplyAt,
			Opinion:  complaint.ReplyOpinion,
		}
	}
	return core.ComplaintVO{
		ID:            complaint.ID,
		ApplicationID: complaint.ApplicationID,
		AppCode:       complaint.AppCode,
		ApplicantUnit: complaint.ApplicantUnit,
		Contact:       complaint.Contact,
		Phone:         complaint.Phone,
		RoadText:      complaint.RoadText,
		Date:          complaint.OccupyDate,
		StartTime:     complaint.StartTime,
		EndTime:       complaint.EndTime,
		Reason:        complaint.Reason,
		Photos:        photos,
		Status:        string(complaint.Status),
		StatusLabel:   complaint.Status.Label(),
		CreatedAt:     core.Stamp(complaint.CreatedAt),
		Reply:         reply,
	}
}

/* -------------------------------- 辅助 -------------------------------- */

func stampPtr(t core.Timestamp) *core.Timestamp {
	if t.Time.IsZero() {
		return nil
	}
	value := t
	return &value
}

func strValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func strPointer(value string) *string {
	if value == "" {
		return nil
	}
	copied := value
	return &copied
}

func join(values []string, sep string) string {
	text := ""
	for i, value := range values {
		if i > 0 {
			text += sep
		}
		text += value
	}
	return text
}
