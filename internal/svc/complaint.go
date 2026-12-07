package svc

import (
	"context"
	"strings"
	"time"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// ComplaintService 现场投诉：劳务提交、列表、详情、管理员回复。
type ComplaintService struct {
	store      *data.Store
	mapper     *ApplicationMapper
	properties *config.Config
}

func NewComplaintService(store *data.Store, mapper *ApplicationMapper, cfg *config.Config) *ComplaintService {
	return &ComplaintService{store: store, mapper: mapper, properties: cfg}
}

// Create 对本单提交现场投诉。
func (s *ComplaintService) Create(ctx context.Context, applicationID int64, req *ComplaintCreateRequest,
	user *core.Principal) (core.ComplaintVO, error) {
	var vo core.ComplaintVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		app, err := data.FindApplicationByID(ctx, ex, applicationID)
		if err != nil {
			return err
		}
		if app == nil {
			return core.NotFound("申请单不存在")
		}
		if app.OwnerID != user.ID {
			return core.Forbidden("只能对本人提交的申请进行投诉")
		}
		if app.Status == core.StatusDraft {
			return core.State("草稿状态的申请不能投诉")
		}
		photos := req.Photos
		if photos == nil {
			photos = make([]string, 0)
		}
		maxPhotos := s.properties.Occupy.MaxPhotos
		if len(photos) > maxPhotos {
			return core.Invalid("最多 " + itoa(maxPhotos) + " 张照片")
		}

		roadText, err := s.roadTextOf(ctx, app)
		if err != nil {
			return err
		}
		now := time.Now()
		complaint := &core.Complaint{
			ApplicationID: app.ID,
			AppCode:       app.Code,
			OwnerID:       app.OwnerID,
			ApplicantUnit: app.ApplicantUnit,
			Contact:       app.Contact,
			Phone:         app.Phone,
			RoadText:      roadText,
			OccupyDate:    app.ApplyDate,
			StartTime:     app.StartTime,
			EndTime:       app.EndTime,
			Reason:        strings.TrimSpace(req.Reason),
			Status:        core.ComplaintSubmitted,
			CreatedAt:     now,
			Photos:        make([]core.ComplaintPhoto, 0, len(photos)),
		}
		photoIndex := 0
		for _, url := range photos {
			if isBlank(url) {
				continue
			}
			complaint.Photos = append(complaint.Photos, core.ComplaintPhoto{
				PhotoURL: strings.TrimSpace(url),
				SortNo:   photoIndex,
			})
			photoIndex++
		}
		id, err := data.InsertComplaint(ctx, ex, complaint)
		if err != nil {
			return err
		}
		complaint.ID = id

		base := len(app.History)
		app.History = append(app.History, historyEntry("提交现场投诉", user, nil, now))
		app.UpdatedAt = core.Timestamp{Time: now}
		if err := s.saveHistoryOnly(ctx, ex, app, base); err != nil {
			return err
		}
		vo = ToComplaintVO(complaint)
		return nil
	})
	return vo, err
}

// List 投诉列表（劳务只看本人，管理员看全部）。
func (s *ComplaintService) List(ctx context.Context, user *core.Principal, status *core.ComplaintStatus,
	page, size int) (core.PageResult[core.ComplaintVO], error) {
	filter := data.ComplaintFilter{Status: status, Page: page, Size: size}
	if !user.IsManager() {
		owner := user.ID
		filter.OwnerID = &owner
	}
	var complaints []*core.Complaint
	var total int64
	if err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, count, err := data.ListComplaints(ctx, ex, filter)
		if err != nil {
			return err
		}
		complaints, total = loaded, count
		return nil
	}); err != nil {
		return core.PageResult[core.ComplaintVO]{}, err
	}
	items := make([]core.ComplaintVO, 0, len(complaints))
	for _, complaint := range complaints {
		items = append(items, ToComplaintVO(complaint))
	}
	effectivePage := page
	if effectivePage < 0 {
		effectivePage = 0
	}
	effectiveSize := size
	if effectiveSize < 1 {
		effectiveSize = 1
	}
	if effectiveSize > 100 {
		effectiveSize = 100
	}
	return core.NewPage(items, effectivePage, effectiveSize, total), nil
}

// Detail 投诉详情。
func (s *ComplaintService) Detail(ctx context.Context, id int64, user *core.Principal) (core.ComplaintVO, error) {
	var vo core.ComplaintVO
	err := s.store.Read(ctx, func(ex data.Ex) error {
		complaint, err := data.FindComplaintByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if complaint == nil {
			return core.NotFound("投诉单不存在")
		}
		if !user.IsManager() && complaint.OwnerID != user.ID {
			return core.Forbidden("无权查看他人的投诉")
		}
		vo = ToComplaintVO(complaint)
		return nil
	})
	return vo, err
}

// Reply 管理员回复投诉（仅待回复状态）。
func (s *ComplaintService) Reply(ctx context.Context, id int64, opinion string,
	user *core.Principal) (core.ComplaintVO, error) {
	var vo core.ComplaintVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		complaint, err := data.FindComplaintByID(ctx, ex, id)
		if err != nil {
			return err
		}
		if complaint == nil {
			return core.NotFound("投诉单不存在")
		}
		if complaint.Status == core.ComplaintReplied {
			return core.NewError(core.CodeComplaintAlreadyReplied)
		}
		now := time.Now()
		operatorID := user.ID
		operatorName := user.Name
		operatorUnit := user.Unit
		text := strings.TrimSpace(opinion)
		complaint.Status = core.ComplaintReplied
		complaint.ReplyOperatorID = &operatorID
		complaint.ReplyOperator = &operatorName
		complaint.ReplyDept = &operatorUnit
		complaint.ReplyAt = core.Stamp(now)
		complaint.ReplyOpinion = &text
		if err := data.UpdateComplaintReply(ctx, ex, complaint); err != nil {
			return err
		}

		// 回复动作同样记进申请单历史（申请单可能已被删除，忽略即可）
		app, err := data.FindApplicationByID(ctx, ex, complaint.ApplicationID)
		if err != nil {
			return err
		}
		if app != nil {
			base := len(app.History)
			app.History = append(app.History, historyEntry("回复现场投诉", user, nil, now))
			app.UpdatedAt = core.Timestamp{Time: now}
			if err := s.saveHistoryOnly(ctx, ex, app, base); err != nil {
				return err
			}
		}
		vo = ToComplaintVO(complaint)
		return nil
	})
	return vo, err
}

// roadTextOf 路段文本（含占道类型），与申请详情里的写法一致。
func (s *ComplaintService) roadTextOf(ctx context.Context, app *core.Application) (string, error) {
	segments, err := s.mapper.Segments(ctx, app)
	if err != nil {
		return "", err
	}
	if len(segments) == 0 {
		return "未选路段", nil
	}
	parts := make([]string, 0, len(segments))
	for _, segment := range segments {
		parts = append(parts, segment.ChainageText+"（"+segment.OccupyText+"）")
	}
	return join(parts, "；"), nil
}

func (s *ComplaintService) saveHistoryOnly(ctx context.Context, ex data.Ex, app *core.Application,
	historyBase int) error {
	if err := data.UpdateApplication(ctx, ex, app); err != nil {
		return err
	}
	if historyBase >= len(app.History) {
		return nil
	}
	entries := make([]core.ApplicationHistory, 0, len(app.History)-historyBase)
	for _, entry := range app.History[historyBase:] {
		if entry.ApplicationID == 0 {
			entry.ApplicationID = app.ID
		}
		entries = append(entries, entry)
	}
	return data.InsertHistory(ctx, ex, app.ID, entries)
}
