package svc

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// ApplicationService 占道申请全生命周期：创建、草稿、提交、撤回、审批、修改、取消、到期。
type ApplicationService struct {
	store      *data.Store
	roads      *RoadCatalog
	sequence   *SequenceService
	conflict   *ConflictService
	mapper     *ApplicationMapper
	properties *config.Config
}

func NewApplicationService(store *data.Store, roads *RoadCatalog, sequence *SequenceService,
	conflict *ConflictService, mapper *ApplicationMapper, cfg *config.Config) *ApplicationService {
	return &ApplicationService{
		store:      store,
		roads:      roads,
		sequence:   sequence,
		conflict:   conflict,
		mapper:     mapper,
		properties: cfg,
	}
}

/* ---------------------------------- 查询 ---------------------------------- */

// canAccessApplication 单据归属访问规则：劳务分包人员只能访问自己的单据，
// 参与审批的角色（片区经理 / 场保部）可以访问全部。列表过滤（resolveListOwner）
// 与详情/冲突读取共用这一口径，避免出现「列表看得到、点进去 403」的割裂。
func canAccessApplication(user *core.Principal, ownerID int64) bool {
	return user.IsApprover() || ownerID == user.ID
}

// resolveListOwner 决定列表的归属过滤条件：
//   - 返回 nil：不按账号过滤；
//   - 返回非 nil：只返回 owner_id = 该值的单据。
//
// 当前策略：只对劳务分包人员（LABOR）收口到本人，审批角色（片区经理 / 场保部）不过滤。
// 管理端页面即使误传 scope=MINE，也仍然返回全部，避免审批人只看到自己建的单。
// 若以后要给管理员加「只看自己」，需要另开 scope 值，而不是复用 MINE。
//   - 劳务：空/MINE = 本人；ALL 越权 403；
//   - 审批角色：空/MINE/ALL = 全部（scope 取值仍校验，非法值照常 400）。
func resolveListOwner(user *core.Principal, scope string) (*int64, error) {
	if user == nil {
		return nil, core.NewError(core.CodeUnauthorized)
	}
	normalized := strings.ToUpper(strings.TrimSpace(scope))
	if normalized != "" && normalized != "MINE" && normalized != "ALL" {
		return nil, core.Invalid("scope 只能是 MINE / ALL")
	}
	// 审批角色暂不做归属收口：任何 scope 都看全部
	if user.IsApprover() {
		return nil, nil
	}
	if normalized == "ALL" {
		return nil, core.Forbidden("无权查看他人的申请")
	}
	owner := user.ID
	return &owner, nil
}

// applyAreaManagerRoadScope 给片区经理的列表查询附加管辖道路范围：
// 只保留「第一条占道道路」（按 sort_no, id 的首段）落在其管辖道路上的申请，
// 跨片区单据归第一条道路所属片区；未配置道路时返回空集。
// 场保部（MANAGER）与劳务不受影响，仍按原归属规则查询。
func applyAreaManagerRoadScope(ctx context.Context, ex data.Ex, user *core.Principal, filter *data.AppFilter) error {
	if user == nil || !user.IsAreaManager() {
		return nil
	}
	ids, err := data.AreaManagerRoadIDs(ctx, ex, user.ID)
	if err != nil {
		return err
	}
	filter.HasRoadScope = true
	filter.RoadScopeIDs = ids
	return nil
}

// List 申请列表。
//
// 归属范围由 scope 显式决定（见 resolveListOwner），并且与状态、关键字、日期
// 等条件落在同一条 WHERE 上：分页、搜索、筛选、刷新都只在这批数据里进行，
// 任何一页都不会越界。
func (s *ApplicationService) List(ctx context.Context, user *core.Principal, statuses []core.AppStatus,
	keyword, occupyType string, date *core.Date, dateScope string, page, size int,
	sortName, scope string, excludeExpiredPending bool) (core.PageResult[core.ApplicationSummaryVO], error) {
	ownerID, err := resolveListOwner(user, scope)
	if err != nil {
		return core.PageResult[core.ApplicationSummaryVO]{}, err
	}
	effectiveDate, err := s.resolveDate(date, dateScope)
	if err != nil {
		return core.PageResult[core.ApplicationSummaryVO]{}, err
	}
	roadIDs, err := s.roads.IDsByName(ctx, keyword)
	if err != nil {
		return core.PageResult[core.ApplicationSummaryVO]{}, err
	}

	filter := data.AppFilter{
		Statuses:       statuses,
		ApplyDate:      effectiveDate,
		OccupyType:     occupyType,
		Keyword:        keyword,
		KeywordRoadIDs: roadIDs,
		Sort:           sortName,
		Page:           page,
		Size:           size,
	}
	// 审批列表「待审批」档：申请时段已结束的待审批 / 预审批单只在「全部」档展示
	if excludeExpiredPending {
		filter.ExcludeExpiredPending = true
		filter.Now = time.Now()
	}
	// 归属条件与状态/关键字/日期条件同一条 WHERE，分页只在这批数据里翻页
	if ownerID != nil {
		filter.OwnerID = ownerID
	}

	var apps []*core.Application
	var total int64
	if err := s.store.Read(ctx, func(ex data.Ex) error {
		// 片区经理只看管辖道路上的申请；范围条件与状态/关键字/日期一起落在同一 WHERE
		if err := applyAreaManagerRoadScope(ctx, ex, user, &filter); err != nil {
			return err
		}
		loaded, count, err := data.ListApplications(ctx, ex, filter)
		if err != nil {
			return err
		}
		apps, total = loaded, count
		return nil
	}); err != nil {
		return core.PageResult[core.ApplicationSummaryVO]{}, err
	}

	items, err := s.toSummaries(ctx, user, apps)
	if err != nil {
		return core.PageResult[core.ApplicationSummaryVO]{}, err
	}

	// 排序一律由 data.ListApplications 的 order by 决定，这里不再二次重排。
	//
	// 以前待审批档在这里按「冲突优先 → 开始时间」排一遍，看着是产品口径，实际是
	// 只排了当前这一页：分页游标仍按 SQL 的顺序翻页，页内再打乱只会让全局顺序更乱，
	// 而且「冲突优先」与「按占道开始时间正序」是两套互相打架的规则。现在统一由
	// sort=OCCUPY_START_ASC / OCCUPY_START_DESC 在 SQL 里排好，翻页与刷新天然连续。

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

// Detail 申请详情。
// Detail 申请详情。
//
// 归属校验与列表口径一致：只对劳务分包人员收口（只能打开自己的单据），
// 项目管理人员暂不收口——列表能看到全部，详情也必须能打开，
// 否则会出现「列表有、点进去 403」的割裂。
// mineOnly 参数保留给劳务端页面显式传参，管理员传了也不生效。
func (s *ApplicationService) Detail(ctx context.Context, id int64, user *core.Principal, mineOnly bool) (core.ApplicationDetailVO, error) {
	var vo core.ApplicationDetailVO
	err := s.store.Read(ctx, func(ex data.Ex) error {
		var err error
		vo, err = s.detailInTx(ctx, ex, id, user, nil)
		return err
	})
	return vo, err
}

// detailCache 批量查询时复用各日期的开放单据候选池，避免同批次每张单重复查同一天的数据。
type detailCache map[core.Date][]*core.Application

// detailInTx 在给定只读事务内装配单张详情，口径与 Detail 完全一致。
// cache 只有批量接口会传入；单查传 nil 时走原有 hitsOf，行为不变。
func (s *ApplicationService) detailInTx(ctx context.Context, ex data.Ex, id int64, user *core.Principal, cache detailCache) (core.ApplicationDetailVO, error) {
	app, _, err := s.loadApp(ctx, ex, id)
	if err != nil {
		return core.ApplicationDetailVO{}, err
	}
	if !canAccessApplication(user, app.OwnerID) {
		return core.ApplicationDetailVO{}, core.Forbidden("无权查看他人的申请")
	}
	complaints, err := s.loadComplaints(ctx, ex, app.ID)
	if err != nil {
		return core.ApplicationDetailVO{}, err
	}
	hits := make([]core.ConflictHitVO, 0)
	if user.IsApprover() && app.Status.IsOpen() {
		if cache != nil {
			hits, err = s.hitsOfCached(ctx, ex, app, cache)
		} else {
			hits, err = s.hitsOf(ctx, ex, app)
		}
		if err != nil {
			return core.ApplicationDetailVO{}, err
		}
	}
	return s.mapper.ToDetail(ctx, app, complaints, hits, user)
}

// hitsOfCached 与 hitsOf 同口径：跨日单据合并覆盖到的每天的候选池；
// 区别只是把每天的池子记进 cache，供同一批次的其它单据复用。
func (s *ApplicationService) hitsOfCached(ctx context.Context, ex data.Ex, app *core.Application,
	cache detailCache) ([]core.ConflictHitVO, error) {
	dates := slotDates(app)
	groups := make([][]*core.Application, 0, len(dates))
	for _, date := range dates {
		pool, ok := cache[date]
		if !ok {
			loaded, err := data.FindApplicationsByDateAndStatuses(ctx, ex, date, OpenStatuses())
			if err != nil {
				return nil, err
			}
			cache[date] = loaded
			pool = loaded
		}
		groups = append(groups, pool)
	}
	return s.conflict.HitsIn(ctx, app, mergePools(groups...))
}

// BatchDetail 批量取单据详情：一个只读事务内按 ids 顺序逐单装配，响应结构与单查详情同构。
// 单张不存在 / 无权限只记入 failed（code / message 与单查接口完全一致），不影响其它单据。
func (s *ApplicationService) BatchDetail(ctx context.Context, ids []int64, user *core.Principal) (core.ApplicationBatchVO, error) {
	out := core.ApplicationBatchVO{
		Items:  make([]core.ApplicationDetailVO, 0, len(ids)),
		Failed: make([]core.ApplicationBatchFailureVO, 0),
	}
	if len(ids) == 0 {
		return out, nil
	}
	cache := detailCache{}
	err := s.store.Read(ctx, func(ex data.Ex) error {
		for _, id := range ids {
			vo, err := s.detailInTx(ctx, ex, id, user, cache)
			if err != nil {
				if apiErr, ok := err.(*core.ApiError); ok {
					out.Failed = append(out.Failed, core.ApplicationBatchFailureVO{
						ID:      id,
						Code:    apiErr.Code.Code,
						Message: apiErr.Message,
					})
					continue
				}
				return err
			}
			out.Items = append(out.Items, vo)
		}
		return nil
	})
	if err != nil {
		return core.ApplicationBatchVO{}, err
	}
	return out, nil
}

// DayDetails 按申请日期批量取开放单据的完整详情，替代「先查列表拿 id 再逐单查详情」的 N+1 流程。
// 筛选口径与旧前端 ensureDayDetails 完全一致：状态 PENDING / SITE_PENDING / APPROVED，
// 每个日期最多 50 条、按更新时间倒序；劳务账号仍由 resolveListOwner 收口到本人单据。
func (s *ApplicationService) DayDetails(ctx context.Context, dates []core.Date, user *core.Principal) (core.ApplicationBatchVO, error) {
	ownerID, err := resolveListOwner(user, "")
	if err != nil {
		return core.ApplicationBatchVO{}, err
	}
	out := core.ApplicationBatchVO{
		Items:  make([]core.ApplicationDetailVO, 0),
		Failed: make([]core.ApplicationBatchFailureVO, 0),
	}
	if len(dates) == 0 {
		return out, nil
	}
	cache := detailCache{}
	err = s.store.Read(ctx, func(ex data.Ex) error {
		for index := range dates {
			date := dates[index]
			filter := data.AppFilter{
				Statuses:  OpenStatuses(),
				ApplyDate: &date,
				Sort:      "UPDATED_DESC",
				Page:      0,
				Size:      50,
			}
			if ownerID != nil {
				filter.OwnerID = ownerID
			}
			apps, _, err := data.ListApplications(ctx, ex, filter)
			if err != nil {
				return err
			}
			for _, app := range apps {
				vo, err := s.detailInTx(ctx, ex, app.ID, user, cache)
				if err != nil {
					if apiErr, ok := err.(*core.ApiError); ok {
						out.Failed = append(out.Failed, core.ApplicationBatchFailureVO{
							ID:      app.ID,
							Code:    apiErr.Code.Code,
							Message: apiErr.Message,
						})
						continue
					}
					return err
				}
				out.Items = append(out.Items, vo)
			}
		}
		return nil
	})
	if err != nil {
		return core.ApplicationBatchVO{}, err
	}
	return out, nil
}

// Conflicts 本单的冲突命中列表。
func (s *ApplicationService) Conflicts(ctx context.Context, id int64, user *core.Principal) ([]core.ConflictHitVO, error) {
	hits := make([]core.ConflictHitVO, 0)
	err := s.store.Read(ctx, func(ex data.Ex) error {
		app, _, err := s.loadApp(ctx, ex, id)
		if err != nil {
			return err
		}
		if !canAccessApplication(user, app.OwnerID) {
			return core.Forbidden("无权查看他人的申请")
		}
		if !app.Status.IsOpen() {
			return nil
		}
		hits, err = s.conflict.Hits(ctx, app)
		return err
	})
	return hits, err
}

// WorkbenchSummary 工作台指标：待审批、冲突申请、今日/明日已审批。
// 片区经理的统计同样按管辖道路收口，保证「待审批（N）」与列表里的实际张数一致。
func (s *ApplicationService) WorkbenchSummary(ctx context.Context, user *core.Principal) (core.WorkbenchSummaryVO, error) {
	var vo core.WorkbenchSummaryVO
	err := s.store.Read(ctx, func(ex data.Ex) error {
		scopeFilter := data.AppFilter{}
		if err := applyAreaManagerRoadScope(ctx, ex, user, &scopeFilter); err != nil {
			return err
		}

		// 待审批数按「当前账号要处理的那一级」统计：
		// 片区经理看 PENDING，场保部看 SITE_PENDING。
		pendingStatus := core.StatusPending
		if user.IsManager() {
			pendingStatus = core.StatusSitePending
		}
		now := time.Now()
		pending, err := data.CountApplications(ctx, ex, data.AppFilter{
			Statuses:              []core.AppStatus{pendingStatus},
			ExcludeExpiredPending: true,
			Now:                   now,
			HasRoadScope:          scopeFilter.HasRoadScope,
			RoadScopeIDs:          scopeFilter.RoadScopeIDs,
		})
		if err != nil {
			return err
		}
		today := core.DateOf(now)
		approvedFilter := data.AppFilter{
			Statuses:     []core.AppStatus{core.StatusApproved},
			ApplyDate:    &today,
			HasRoadScope: scopeFilter.HasRoadScope,
			RoadScopeIDs: scopeFilter.RoadScopeIDs,
		}
		approvedToday, err := data.CountApplications(ctx, ex, approvedFilter)
		if err != nil {
			return err
		}
		// 劳务端改为申请当天，这里统计当天已审批的单据（JSON 字段名保持不变）
		approvedTomorrow, err := data.CountApplications(ctx, ex, approvedFilter)
		if err != nil {
			return err
		}

		filter := data.AppFilter{
			Statuses:     []core.AppStatus{core.StatusPending, core.StatusSitePending},
			HasRoadScope: scopeFilter.HasRoadScope,
			RoadScopeIDs: scopeFilter.RoadScopeIDs,
		}
		if !user.IsApprover() {
			owner := user.ID
			filter.OwnerID = &owner
		}
		pendingApps, err := data.FindAllApplications(ctx, ex, filter)
		if err != nil {
			return err
		}
		pools, err := s.loadPools(ctx, ex, pendingApps)
		if err != nil {
			return err
		}
		conflicts := int64(0)
		for _, app := range pendingApps {
			hit, err := s.conflict.IsConflicting(ctx, app, pools[app.ApplyDate])
			if err != nil {
				return err
			}
			if hit {
				conflicts++
			}
		}
		vo = core.WorkbenchSummaryVO{
			PendingCount:     pending,
			ConflictCount:    conflicts,
			ApprovedToday:    approvedToday,
			ApprovedTomorrow: approvedTomorrow,
		}
		return nil
	})
	return vo, err
}

/* -------------------------------- 创建 / 修改 -------------------------------- */

// Create 新建申请（submit=true 直接提交，否则保存草稿）。
func (s *ApplicationService) Create(ctx context.Context, req *ApplicationSaveRequest, user *core.Principal) (core.ApplicationDetailVO, error) {
	if err := s.validate(ctx, req, user); err != nil {
		return core.ApplicationDetailVO{}, err
	}
	var vo core.ApplicationDetailVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		now := time.Now()
		applyDate, err := core.ParseDate(req.ApplyDate)
		if err != nil {
			return core.Invalid("申请日期格式不正确，应为 yyyy-MM-dd")
		}
		code, err := s.sequence.NextCode(ctx, ex, applyDate)
		if err != nil {
			return err
		}
		app := &core.Application{
			Code:     code,
			OwnerID:  user.ID,
			Source:   core.SourceLabor,
			Status:   core.StatusDraft,
			Segments: make([]core.ApplicationSegment, 0),
			Vehicles: make([]core.ApplicationVehicle, 0),
			Safety:   make([]core.ApplicationSafety, 0),
			History:  make([]core.ApplicationHistory, 0),
		}
		if req.Submit {
			app.Status = core.StatusPending
		}
		app.CreatedAt = core.Timestamp{Time: now}
		app.UpdatedAt = core.Timestamp{Time: now}
		if err := s.applyFields(ctx, app, req, now); err != nil {
			return err
		}
		if req.Submit {
			app.SubmittedAt = core.Stamp(now)
		}
		action := "保存草稿"
		if req.Submit {
			action = "提交申请"
		}
		app.History = append(app.History, historyEntry(action, user, nil, now))

		id, err := data.InsertApplication(ctx, ex, app)
		if err != nil {
			return err
		}
		app.ID = id
		if err := s.saveChildren(ctx, ex, app, 0, true); err != nil {
			return err
		}
		// 保存 / 提交成功后记入当前用户的申请原因历史（失败不影响主流程）
		rememberReason(ctx, ex, user.ID, app.Reason, now)

		hits, err := s.hitsIfOpen(ctx, ex, app)
		if err != nil {
			return err
		}
		vo, err = s.mapper.ToDetail(ctx, app, nil, hits, user)
		return err
	})
	return vo, err
}

// Update 修改草稿 / 已驳回单据（可同时提交）。
func (s *ApplicationService) Update(ctx context.Context, id int64, req *ApplicationSaveRequest,
	user *core.Principal) (core.ApplicationDetailVO, error) {
	var vo core.ApplicationDetailVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		app, historyBase, err := s.loadApp(ctx, ex, id)
		if err != nil {
			return err
		}
		if app.OwnerID != user.ID {
			return core.Forbidden("只能操作本人的申请")
		}
		/*
		 * 只允许改草稿。已驳回单据不能再原地改（以前允许：改完提交换个状态就成了「重提」，
		 * 等于把驳回留痕抹掉）。现在再申请走「一键新建」：以驳回单为模板 POST 创建新单，
		 * 新单号、新提交时间，原单状态与审批意见完整保留。
		 */
		if app.Status != core.StatusDraft {
			if app.Status == core.StatusRejected {
				return core.State("已驳回的申请不能直接修改，请用「一键新建」生成新单据")
			}
			return core.State("只有草稿可以修改")
		}
		if err := s.validate(ctx, req, user); err != nil {
			return err
		}
		now := time.Now()
		changes, err := s.diff(ctx, app, req)
		if err != nil {
			return err
		}
		if err := s.applyFields(ctx, app, req, now); err != nil {
			return err
		}
		if req.Submit {
			app.Status = core.StatusPending
			app.SubmittedAt = core.Stamp(now)
			clearApproval(app)
			app.History = append(app.History, historyEntry("提交申请", user, changes, now))
		} else {
			app.Status = core.StatusDraft
			app.History = append(app.History, historyEntry("保存草稿", user, nil, now))
		}
		if err := s.saveApp(ctx, ex, app, historyBase, true); err != nil {
			return err
		}
		// 保存草稿 / 提交修改成功后刷新当前用户的申请原因历史
		rememberReason(ctx, ex, user.ID, app.Reason, now)

		complaints, err := s.loadComplaints(ctx, ex, app.ID)
		if err != nil {
			return err
		}
		hits, err := s.hitsIfOpen(ctx, ex, app)
		if err != nil {
			return err
		}
		vo, err = s.mapper.ToDetail(ctx, app, complaints, hits, user)
		return err
	})
	return vo, err
}

// Submit 提交草稿。
//
// 已驳回单据不再支持「原地重提」（同 Update 的口径）：再申请走「一键新建」生成新单，
// 驳回单作为留痕保留。这里显式拒绝 REJECTED，避免绕过前端把旧单状态改回待审批。
func (s *ApplicationService) Submit(ctx context.Context, id int64, user *core.Principal) (core.ApplicationDetailVO, error) {
	vo, err := s.simpleTransition(ctx, id, user, func(app *core.Application, now time.Time) error {
		if app.OwnerID != user.ID {
			return core.Forbidden("只能操作本人的申请")
		}
		if app.Status == core.StatusRejected {
			return core.State("已驳回的申请不能重提，请用「一键新建」生成新单据")
		}
		if app.Status != core.StatusDraft {
			return core.State("当前状态不能提交")
		}
		if err := s.validateEntityForSubmit(ctx, app); err != nil {
			return err
		}
		app.Status = core.StatusPending
		app.SubmittedAt = core.Stamp(now)
		app.UpdatedAt = core.Timestamp{Time: now}
		clearApproval(app)
		app.History = append(app.History, historyEntry("提交申请", user, nil, now))
		return nil
	}, true, conflictsAlways)
	if err != nil {
		return vo, err
	}
	// 直接调用提交接口时同样记入申请原因历史
	if err := s.store.Write(ctx, func(ex data.Ex) error {
		return data.RecordReasonHistory(ctx, ex, user.ID, vo.Reason, time.Now())
	}); err != nil {
		log.Printf("记录申请原因历史失败 userId=%d：%v", user.ID, err)
	}
	return vo, nil
}

// rememberReason 在业务事务内记录申请原因历史；历史写入失败只记日志，不影响申请保存 / 提交。
func rememberReason(ctx context.Context, ex data.Ex, userID int64, reason string, now time.Time) {
	if err := data.RecordReasonHistory(ctx, ex, userID, reason, now); err != nil {
		log.Printf("记录申请原因历史失败 userId=%d：%v", userID, err)
	}
}

// Withdraw 撤回申请（待审批 -> 草稿）。
func (s *ApplicationService) Withdraw(ctx context.Context, id int64, user *core.Principal) (core.ApplicationDetailVO, error) {
	return s.simpleTransition(ctx, id, user, func(app *core.Application, now time.Time) error {
		if app.OwnerID != user.ID {
			return core.Forbidden("只能操作本人的申请")
		}
		if app.Status != core.StatusPending {
			return core.State("只有待审批的申请可以撤回")
		}
		app.Status = core.StatusDraft
		app.UpdatedAt = core.Timestamp{Time: now}
		clearApproval(app)
		app.History = append(app.History, historyEntry("撤回申请", user, nil, now))
		return nil
	}, false, conflictsNone)
}

/* ---------------------------------- 审批 ---------------------------------- */

// Approve 审批通过：片区经理通过后转场保部，场保部通过后单据生效。
func (s *ApplicationService) Approve(ctx context.Context, id int64, opinion string,
	user *core.Principal) (core.ApplicationDetailVO, error) {
	return s.simpleTransition(ctx, id, user, func(app *core.Application, now time.Time) error {
		target, err := approveStage(app, user)
		if err != nil {
			return err
		}
		app.Status = target
		app.UpdatedAt = core.Timestamp{Time: now}
		text := "同意"
		if isBlank(opinion) == false {
			text = strings.TrimSpace(opinion)
		}
		if user.IsAreaManager() {
			fillAreaApproval(app, user, now, core.ActionApprove, text)
			app.History = append(app.History, historyEntry("片区经理通过", user, nil, now))
			return nil
		}
		fillApproval(app, user, now, core.ActionApprove, text, nil)
		app.History = append(app.History, historyEntry("场保部通过", user, nil, now))
		return nil
	}, false, conflictsNone)
}

// Reject 驳回（必须填写意见）：哪一级驳回就记在哪一级，流程直接结束。
func (s *ApplicationService) Reject(ctx context.Context, id int64, opinion string,
	user *core.Principal) (core.ApplicationDetailVO, error) {
	return s.simpleTransition(ctx, id, user, func(app *core.Application, now time.Time) error {
		if _, err := approveStage(app, user); err != nil {
			return err
		}
		if isBlank(opinion) {
			return core.Invalid("驳回必须填写意见")
		}
		text := strings.TrimSpace(opinion)
		app.Status = core.StatusRejected
		app.UpdatedAt = core.Timestamp{Time: now}
		if user.IsAreaManager() {
			fillAreaApproval(app, user, now, core.ActionReject, text)
			app.History = append(app.History, historyEntry("片区经理驳回", user, nil, now))
			return nil
		}
		fillApproval(app, user, now, core.ActionReject, text, nil)
		app.History = append(app.History, historyEntry("场保部驳回", user, nil, now))
		return nil
	}, false, conflictsNone)
}

// ApproveBatch 一键审批：把某个日期 + 时段内的「预审批」单据一次终审（仅场保部）。
//
// 只处理 SITE_PENDING（预审批 = 片区经理已通过、待场保部终审）：确认弹层里的
// 待终审张数就是这一档的数量，点确认后也只对这一档写场保部终审。
// 还在片区经理环节（PENDING）的单**不参与**——状态、审批字段与处理记录都保持原样，
// 仍由片区经理逐张处理，避免一次点击越过前一级审批。任一张失败不影响其它，
// 结果里逐张回报，前端按成功张数给提示。
func (s *ApplicationService) ApproveBatch(ctx context.Context, date core.Date, startTime, endTime, opinion string,
	user *core.Principal) (core.ApproveBatchVO, error) {
	if !user.IsManager() {
		return core.ApproveBatchVO{}, core.Forbidden("只有场保部可以一键审批")
	}
	start, end := "00:00", "24:00"
	if !isBlank(startTime) {
		start = strings.TrimSpace(startTime)
	}
	if !isBlank(endTime) {
		end = strings.TrimSpace(endTime)
	}
	if !core.IsValidTime(start) || !core.IsValidEndTime(end) || core.ToMinutes(end) < core.ToMinutes(start) {
		return core.ApproveBatchVO{}, core.Invalid("时段格式应为 HH:mm（起止相同表示跨日周期）")
	}
	effective := date
	if effective.IsZero() {
		effective = core.DateOf(time.Now())
	}
	// 跨日周期（18:00 → 次日 18:00）的结束日也留在候选池里
	period, _ := core.PeriodWindow(effective, start, end)
	endDate := core.DateOf(period.End)

	var pending []*core.Application
	if err := s.store.Read(ctx, func(ex data.Ex) error {
		// 只取预审批：一键审批跳过片区经理环节，待审批（PENDING）不得被顺手批掉
		loaded, err := data.FindApplicationsByDateSpanAndStatuses(ctx, ex, effective, endDate,
			[]core.AppStatus{core.StatusSitePending})
		if err != nil {
			return err
		}
		for _, app := range loaded {
			// 与总图同口径：按占道时间与本时段是否重叠取单，避免把当天别的时段也批掉
			if app.OccupiesPeriod(effective, start, end) {
				pending = append(pending, app)
			}
		}
		return nil
	}); err != nil {
		return core.ApproveBatchVO{}, err
	}

	text := "同意"
	if !isBlank(opinion) {
		text = strings.TrimSpace(opinion)
	}
	result := core.ApproveBatchVO{Failed: make([]core.ApproveBatchFailureVO, 0)}
	for _, item := range pending {
		_, err := s.simpleTransition(ctx, item.ID, user, func(app *core.Application, now time.Time) error {
			// 读取到写入之间状态可能被别人改掉：只认预审批，其余一律不动
			if app.Status != core.StatusSitePending {
				return core.State("只有预审批的申请可以一键终审")
			}
			app.Status = core.StatusApproved
			app.UpdatedAt = core.Timestamp{Time: now}
			fillApproval(app, user, now, core.ActionApprove, text, nil)
			app.History = append(app.History, historyEntry("场保部通过（一键审批）", user, nil, now))
			return nil
		}, false, conflictsNone)
		if err != nil {
			failure := core.ApproveBatchFailureVO{ID: item.ID, Code: "INTERNAL_ERROR", Message: "审批失败"}
			if apiErr, ok := err.(*core.ApiError); ok {
				failure.Code = apiErr.Code.Code
				failure.Message = apiErr.Message
			}
			result.Failed = append(result.Failed, failure)
			continue
		}
		result.Approved++
	}
	return result, nil
}

// ManagerEdit 编辑本单（保存修改，不改变审批状态）。
//
// scope=MAP（从占道总图气泡进来）时只有路段位置、申请原因、安全措施生效：
// 单位、联系人、电话、用途、日期时段、占道类型、车辆、备注一律按库中原值回填，
// 客户端即使传了别的值也会被忽略——这条入口不能改审批依据，更不能改状态。
func (s *ApplicationService) ManagerEdit(ctx context.Context, id int64, req *ManagerEditRequest,
	user *core.Principal) (core.ApplicationDetailVO, error) {
	restricted := strings.EqualFold(strings.TrimSpace(req.Scope), EditScopeMap)
	return s.simpleTransition(ctx, id, user, func(app *core.Application, now time.Time) error {
		if app.Status != core.StatusPending && app.Status != core.StatusSitePending &&
			app.Status != core.StatusApproved {
			return core.State("只有待审批或已审批的申请可以编辑")
		}
		if restricted {
			lockMapScopedFields(app, &req.ApplicationSaveRequest)
		}
		// 改单不改日期：跳过「申请时段是否还开放」这条只对新建/重提有意义的校验
		dateChanged := strings.TrimSpace(req.ApplyDate) != app.ApplyDate.String()
		// 总图改单的车辆由 lockMapScopedFields 回填，绑不绑路段不是客户端能决定的，不强制
		if err := s.validateBody(ctx, &req.ApplicationSaveRequest, user, dateChanged, !restricted); err != nil {
			return err
		}
		changes, err := s.diff(ctx, app, &req.ApplicationSaveRequest)
		if err != nil {
			return err
		}
		if err := s.applyFields(ctx, app, &req.ApplicationSaveRequest, now); err != nil {
			return err
		}
		action := "修改单据"
		if restricted {
			action = "总图修改占道位置"
		}
		app.History = append(app.History, historyEntry(action, user, changes, now))
		return nil
	}, true, conflictsIfOpen)
}

// Cancel 取消占道（待审批或已审批 -> 已驳回，动作记 CANCEL）。
func (s *ApplicationService) Cancel(ctx context.Context, id int64, user *core.Principal) (core.ApplicationDetailVO, error) {
	return s.simpleTransition(ctx, id, user, func(app *core.Application, now time.Time) error {
		if !app.Status.IsOpen() {
			return core.State("只有待审批或已审批的占道可以取消")
		}
		app.Status = core.StatusRejected
		app.UpdatedAt = core.Timestamp{Time: now}
		fillApproval(app, user, now, core.ActionCancel, "管理员取消占道", nil)
		app.History = append(app.History, historyEntry("取消占道", user, nil, now))
		return nil
	}, false, conflictsNone)
}

// CreateByManager 管理员在地图上现场补录：直接生成已审批单据。
func (s *ApplicationService) CreateByManager(ctx context.Context, req *ApplicationSaveRequest,
	user *core.Principal) (core.ApplicationDetailVO, error) {
	if err := s.validate(ctx, req, user); err != nil {
		return core.ApplicationDetailVO{}, err
	}
	var vo core.ApplicationDetailVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		now := time.Now()
		applyDate, err := core.ParseDate(req.ApplyDate)
		if err != nil {
			return core.Invalid("申请日期格式不正确，应为 yyyy-MM-dd")
		}
		code, err := s.sequence.NextCode(ctx, ex, applyDate)
		if err != nil {
			return err
		}
		app := &core.Application{
			Code:     code,
			OwnerID:  user.ID,
			Source:   core.SourceManager,
			Status:   core.StatusApproved,
			Segments: make([]core.ApplicationSegment, 0),
			Vehicles: make([]core.ApplicationVehicle, 0),
			Safety:   make([]core.ApplicationSafety, 0),
			History:  make([]core.ApplicationHistory, 0),
		}
		app.SubmittedAt = core.Stamp(now)
		app.CreatedAt = core.Timestamp{Time: now}
		app.UpdatedAt = core.Timestamp{Time: now}
		if err := s.applyFields(ctx, app, req, now); err != nil {
			return err
		}
		fillApproval(app, user, now, core.ActionApprove, "管理员现场补录", nil)
		app.History = append(app.History, historyEntry("管理员补录", user, nil, now))
		id, err := data.InsertApplication(ctx, ex, app)
		if err != nil {
			return err
		}
		app.ID = id
		if err := s.saveChildren(ctx, ex, app, 0, true); err != nil {
			return err
		}
		hits, err := s.hitsOf(ctx, ex, app)
		if err != nil {
			return err
		}
		vo, err = s.mapper.ToDetail(ctx, app, nil, hits, user)
		return err
	})
	return vo, err
}

/* --------------------------------- 协调会 --------------------------------- */

// ResolveKeepFirst 通过原单并驳回其余冲突单（按提交时间保留最早一张）。
func (s *ApplicationService) ResolveKeepFirst(ctx context.Context, req *ResolveConflictRequest,
	user *core.Principal) (int, error) {
	ids := make([]int64, 0, len(req.ApplicationIDs))
	for _, id := range req.ApplicationIDs {
		ids = append(ids, int64(id))
	}
	resolved := 0
	err := s.store.Write(ctx, func(ex data.Ex) error {
		loaded, err := data.FindApplicationsByIDs(ctx, ex, ids)
		if err != nil {
			return err
		}
		apps := make([]*core.Application, 0, len(loaded))
		for _, app := range loaded {
			if app.Status.IsOpen() {
				apps = append(apps, app)
			}
		}
		if len(apps) == 0 {
			return core.NotFound("没有可处理的申请")
		}
		sortBySubmitted(apps)
		now := time.Now()
		for index, app := range apps {
			base := len(app.History)
			if index == 0 {
				if app.Status == core.StatusPending || app.Status == core.StatusSitePending {
					app.Status = core.StatusApproved
					fillApproval(app, user, now, core.ActionApprove, "协调会保留原单", nil)
					app.History = append(app.History, historyEntry("协调会通过原单", user, nil, now))
				}
			} else if app.Status.IsOpen() {
				app.Status = core.StatusRejected
				fillApproval(app, user, now, core.ActionReject, "协调会决定：路段已被占用", nil)
				app.History = append(app.History, historyEntry("协调会驳回", user, nil, now))
			}
			app.UpdatedAt = core.Timestamp{Time: now}
			if err := s.saveApp(ctx, ex, app, base, false); err != nil {
				return err
			}
		}
		resolved = len(apps)
		return nil
	})
	return resolved, err
}

/* -------------------------------- 查询辅助 -------------------------------- */

// RoadTextOf 供投诉服务复用的路段文本（含占道类型）。
func (s *ApplicationService) RoadTextOf(ctx context.Context, app *core.Application) (string, error) {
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

// RequireByID 取申请，不存在时抛「申请单不存在」。
func (s *ApplicationService) RequireByID(ctx context.Context, id int64) (*core.Application, error) {
	var app *core.Application
	err := s.store.Read(ctx, func(ex data.Ex) error {
		loaded, _, err := s.loadApp(ctx, ex, id)
		if err != nil {
			return err
		}
		app = loaded
		return nil
	})
	return app, err
}

/* -------------------------------- 内部方法 -------------------------------- */

// conflictMode 决定变更后的响应里是否带冲突命中（与 Java 各方法传入的列表保持一致）。
type conflictMode int

const (
	// conflictsNone 不返回冲突（撤回 / 审批 / 驳回 / 修改后通过 / 取消）。
	conflictsNone conflictMode = iota
	// conflictsIfOpen 仅在单据仍处于待审批 / 已审批时返回冲突。
	conflictsIfOpen
	// conflictsAlways 无条件返回冲突（提交后必然处于待审批）。
	conflictsAlways
)

// simpleTransition 统一的「加载 → 校验 → 改状态 → 落库 → 拼装详情」流程。
func (s *ApplicationService) simpleTransition(ctx context.Context, id int64, user *core.Principal,
	mutate func(app *core.Application, now time.Time) error, rebuild bool,
	mode conflictMode) (core.ApplicationDetailVO, error) {
	var vo core.ApplicationDetailVO
	err := s.store.Write(ctx, func(ex data.Ex) error {
		app, historyBase, err := s.loadApp(ctx, ex, id)
		if err != nil {
			return err
		}
		if err := mutate(app, time.Now()); err != nil {
			return err
		}
		if err := s.saveApp(ctx, ex, app, historyBase, rebuild); err != nil {
			return err
		}
		complaints, err := s.loadComplaints(ctx, ex, app.ID)
		if err != nil {
			return err
		}
		hits := make([]core.ConflictHitVO, 0)
		switch mode {
		case conflictsAlways:
			hits, err = s.hitsOf(ctx, ex, app)
		case conflictsIfOpen:
			hits, err = s.hitsIfOpen(ctx, ex, app)
		}
		if err != nil {
			return err
		}
		vo, err = s.mapper.ToDetail(ctx, app, complaints, hits, user)
		return err
	})
	return vo, err
}

// hitsIfOpen 复刻 Java `app.getStatus().isOpen() ? conflictService.hits(app) : emptyList()`。
func (s *ApplicationService) hitsIfOpen(ctx context.Context, ex data.Ex,
	app *core.Application) ([]core.ConflictHitVO, error) {
	if !app.Status.IsOpen() {
		return make([]core.ConflictHitVO, 0), nil
	}
	return s.hitsOf(ctx, ex, app)
}

// loadApp 读申请并返回「已持久化的历史条数」，便于只追加新记录。
func (s *ApplicationService) loadApp(ctx context.Context, ex data.Ex, id int64) (*core.Application, int, error) {
	app, err := data.FindApplicationByID(ctx, ex, id)
	if err != nil {
		return nil, 0, err
	}
	if app == nil {
		return nil, 0, core.NotFound("申请单不存在")
	}
	return app, len(app.History), nil
}

// saveApp 落库申请本体；rebuild=true 时重建路段/车辆/安全措施明细。
func (s *ApplicationService) saveApp(ctx context.Context, ex data.Ex, app *core.Application,
	historyBase int, rebuild bool) error {
	if err := data.UpdateApplication(ctx, ex, app); err != nil {
		return err
	}
	if rebuild {
		if err := s.replaceChildren(ctx, ex, app); err != nil {
			return err
		}
	}
	return s.appendHistory(ctx, ex, app, historyBase)
}

func (s *ApplicationService) saveChildren(ctx context.Context, ex data.Ex, app *core.Application,
	historyBase int, rebuild bool) error {
	if rebuild {
		if err := s.replaceChildren(ctx, ex, app); err != nil {
			return err
		}
	}
	return s.appendHistory(ctx, ex, app, historyBase)
}

func (s *ApplicationService) replaceChildren(ctx context.Context, ex data.Ex, app *core.Application) error {
	if err := data.ReplaceSegments(ctx, ex, app.ID, app.Segments); err != nil {
		return err
	}
	// ReplaceSegments 会把自增 id 回填到 app.Segments，这里按 featureId 把车辆挂到对应路段上。
	segmentIDs := make(map[string]int64, len(app.Segments))
	for _, segment := range app.Segments {
		if segment.ID != 0 {
			segmentIDs[segment.FeatureID] = segment.ID
		}
	}
	for index := range app.Vehicles {
		vehicle := &app.Vehicles[index]
		if vehicle.SegmentID != nil || vehicle.FeatureID == "" {
			continue
		}
		if id, ok := segmentIDs[vehicle.FeatureID]; ok {
			value := id
			vehicle.SegmentID = &value
		}
	}
	/*
	 * 单路段单据直接把没绑路段的车挂到这条路上：featureId 为空的老数据（改单前就空着、
	 * 或总图改单从库里回填的）在保存时顺手补上 segment_id，库里的数据就自愈了，
	 * 不用等下一次重新录单。多条路段无法推断归属，保持原样（由 validateBody 拦截新写入）。
	 */
	if len(app.Segments) == 1 {
		only := app.Segments[0].ID
		for index := range app.Vehicles {
			vehicle := &app.Vehicles[index]
			if vehicle.SegmentID == nil && only != 0 {
				value := only
				vehicle.SegmentID = &value
			}
		}
	}
	if err := data.ReplaceVehicles(ctx, ex, app.ID, app.Vehicles); err != nil {
		return err
	}
	return data.ReplaceSafety(ctx, ex, app.ID, app.Safety)
}

func (s *ApplicationService) appendHistory(ctx context.Context, ex data.Ex, app *core.Application,
	historyBase int) error {
	if historyBase < 0 {
		historyBase = 0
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

func (s *ApplicationService) hitsOf(ctx context.Context, ex data.Ex, app *core.Application) ([]core.ConflictHitVO, error) {
	if !app.Status.IsOpen() {
		return []core.ConflictHitVO{}, nil
	}
	pool, err := s.poolForApp(ctx, ex, app)
	if err != nil {
		return nil, err
	}
	return s.conflict.HitsIn(ctx, app, pool)
}

// poolForApp 单张单据的冲突候选池：跨日单据把覆盖到的每一天的池子合并起来。
func (s *ApplicationService) poolForApp(ctx context.Context, ex data.Ex, app *core.Application) ([]*core.Application, error) {
	dates := slotDates(app)
	groups := make([][]*core.Application, 0, len(dates))
	for _, date := range dates {
		pool, err := data.FindApplicationsByDateAndStatuses(ctx, ex, date, OpenStatuses())
		if err != nil {
			return nil, err
		}
		groups = append(groups, pool)
	}
	return mergePools(groups...), nil
}

func (s *ApplicationService) loadComplaints(ctx context.Context, ex data.Ex, appID int64) ([]core.ComplaintVO, error) {
	complaints, err := data.FindComplaintsByApplicationID(ctx, ex, appID)
	if err != nil {
		return nil, err
	}
	list := make([]core.ComplaintVO, 0, len(complaints))
	for _, complaint := range complaints {
		list = append(list, ToComplaintVO(complaint))
	}
	return list, nil
}

func (s *ApplicationService) loadPools(ctx context.Context, ex data.Ex, apps []*core.Application) (map[core.Date][]*core.Application, error) {
	pools := make(map[core.Date][]*core.Application)
	for _, app := range apps {
		// 跨日单据会用到次日池子，这里把覆盖到的每一天都预先装载好
		for _, date := range slotDates(app) {
			if date.IsZero() {
				continue
			}
			if _, ok := pools[date]; ok {
				continue
			}
			pool, err := data.FindApplicationsByDateAndStatuses(ctx, ex, date, OpenStatuses())
			if err != nil {
				return nil, err
			}
			pools[date] = pool
		}
	}
	return pools, nil
}

func (s *ApplicationService) toSummaries(ctx context.Context, user *core.Principal, apps []*core.Application) ([]core.ApplicationSummaryVO, error) {
	items := make([]core.ApplicationSummaryVO, 0, len(apps))
	if len(apps) == 0 {
		return items, nil
	}
	var pools map[core.Date][]*core.Application
	if user.IsApprover() {
		err := s.store.Read(ctx, func(ex data.Ex) error {
			loaded, err := s.loadPools(ctx, ex, apps)
			pools = loaded
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	for _, app := range apps {
		conflict := false
		var severity *string
		if user.IsApprover() && app.Status.IsOpen() && pools != nil {
			groups := make([][]*core.Application, 0, 2)
			for _, date := range slotDates(app) {
				if pool, ok := pools[date]; ok {
					groups = append(groups, pool)
				}
			}
			hits, err := s.conflict.HitsIn(ctx, app, mergePools(groups...))
			if err != nil {
				return nil, err
			}
			if len(hits) > 0 {
				conflict = true
				value := hits[0].Severity
				severity = &value
			}
		}
		vo, err := s.mapper.ToSummary(ctx, app, conflict, severity)
		if err != nil {
			return nil, err
		}
		items = append(items, vo)
	}
	return items, nil
}

/* -------------------------------- 校验与写入 -------------------------------- */

func (s *ApplicationService) validate(ctx context.Context, req *ApplicationSaveRequest, user *core.Principal) error {
	return s.validateBody(ctx, req, user, true, true)
}

// validateBody checkDateWindow 为 false 时不校验「申请时段是否还开放」：
// 改单（尤其是已审批的历史单据）本来就不改日期，那条窗口规则只对新建/重提有意义，
// 否则总图上一点「修改占道」就会被「申请时段已关闭」挡住。
//
// enforceVehicleBinding 为 false 时不要求「车辆必须绑到占道路段」：
// 总图改单（scope=MAP）的车辆由服务端按库中原值回填，客户端没有选择权，
// 老单据可能本来就是空的 segment_id，硬拦会让这类单据彻底改不动。
func (s *ApplicationService) validateBody(ctx context.Context, req *ApplicationSaveRequest, user *core.Principal,
	checkDateWindow bool, enforceVehicleBinding bool) error {
	if !core.IsValidPurpose(req.Purpose) {
		return core.Invalid("用途不在可选范围内")
	}
	if _, err := parseOccupyType(req.DefaultOccupy); err != nil {
		return err
	}
	applyDate, err := core.ParseDate(req.ApplyDate)
	if err != nil {
		return core.Invalid("申请日期格式不正确，应为 yyyy-MM-dd")
	}
	// 申请周期校验与前端 shiftDateIssue 同口径：18:00 前「昨天的周期」仍在可申请范围内，
	// 18:00 之后只能从今天起选；未来日期不做上限，沿用既有宽松策略。
	if checkDateWindow {
		if issue := shiftDateIssue(applyDate, time.Now()); issue != "" {
			return core.Invalid(issue)
		}
	}
	// 时段校验：跨日单据（applyEndDate 非空）必须是次日结束；
	// 同日单据沿用原来的「结束时间必须晚于开始时间」。
	endDate := strings.TrimSpace(req.ApplyEndDate)
	if endDate != "" {
		parsedEnd, err := core.ParseDate(endDate)
		if err != nil {
			return core.Invalid("结束日期格式不正确，应为 yyyy-MM-dd")
		}
		if parsedEnd != nextDate(applyDate) {
			return core.Invalid("跨日占道的结束日期只能是申请日期的次日")
		}
		if core.ToMinutes(req.EndTime) <= 0 {
			return core.Invalid("请填写结束时间")
		}
	} else if core.ToMinutes(req.EndTime) <= core.ToMinutes(req.StartTime) {
		return core.Invalid("结束时间必须晚于开始时间")
	}
	slotStart := core.SlotInstant(string(applyDate), req.StartTime)
	slotEnd := core.SlotInstant(string(applyDate), req.EndTime)
	if endDate != "" {
		slotEnd = core.SlotInstant(endDate, req.EndTime)
	}
	if !slotEnd.After(slotStart) {
		return core.Invalid("结束时间必须晚于开始时间")
	}
	for index := range req.Segments {
		if err := s.validateSegment(ctx, &req.Segments[index]); err != nil {
			return err
		}
	}
	// 路段索引：车辆要校验所属路段、里程与半占限制。
	segmentRoads := make(map[string]*core.Road, len(req.Segments))
	for index := range req.Segments {
		road, err := s.roads.Get(ctx, req.Segments[index].FeatureID)
		if err != nil {
			return err
		}
		segmentRoads[req.Segments[index].FeatureID] = road
	}
	for index := range req.Vehicles {
		vehicle := &req.Vehicles[index]
		if isBlank(vehicle.Type) {
			continue
		}
		if !core.IsValidVehicleType(strings.TrimSpace(vehicle.Type)) {
			return core.Invalid("车辆类型不在可选范围内：" + vehicle.Type)
		}
		featureID := strings.TrimSpace(vehicle.FeatureID)
		var road *core.Road
		if featureID != "" {
			found, ok := segmentRoads[featureID]
			if !ok {
				return core.Invalid("车辆所属路段不在本单的占道路段内")
			}
			road = found
		}
		/*
		 * 选了路段就必须把车绑到其中一条：
		 * occupy_vehicle.segment_id 空着落库，详情/总图只能退化成灰色「路段占道」，
		 * 车辆信息在审批时等于丢了。只有一条路段时归属唯一，直接补上；
		 * 多条路段又没说明是哪条，只能拒绝，让客户端把话说清楚。
		 */
		if featureID == "" && len(req.Segments) == 1 {
			featureID = req.Segments[0].FeatureID
			vehicle.FeatureID = featureID
			road = segmentRoads[featureID]
		}
		if featureID == "" && enforceVehicleBinding {
			return core.Invalid("请把车辆绑定到占道道路")
		}
		occupyText := strings.TrimSpace(vehicle.OccupyType)
		if occupyText != "" {
			occupyType, err := parseOccupyType(occupyText)
			if err != nil {
				return err
			}
			if occupyType == core.OccupyHalf && road != nil && !road.AllowHalf {
				return core.Invalid(road.Name + " 不允许半占，只能全占")
			}
		}
		if atM := vehicle.AtValue(); atM != nil && road != nil {
			if *atM < 0 || *atM > int(road.LengthM) {
				return core.Invalid("车辆点位超出 " + road.Name + " 的里程范围")
			}
		}
		startTime := strings.TrimSpace(vehicle.StartTime)
		endTime := strings.TrimSpace(vehicle.EndTime)
		if startTime != "" || endTime != "" {
			if startTime == "" || endTime == "" {
				return core.Invalid("车辆占道时段需要同时填写开始与结束时间")
			}
			startInstant := core.VehicleInstant(string(applyDate), endDate, req.StartTime, startTime, false)
			endInstant := core.VehicleInstant(string(applyDate), endDate, req.StartTime, endTime, true)
			if !endInstant.After(startInstant) {
				return core.Invalid("车辆占道结束时间要晚于开始时间")
			}
			if startInstant.Before(slotStart) || endInstant.After(slotEnd) {
				return core.Invalid("车辆占道时段超出申请时段")
			}
		}
	}
	for _, measure := range req.Safety {
		if !isBlank(measure) && !core.IsValidMeasure(strings.TrimSpace(measure)) {
			return core.Invalid("安全措施不在可选范围内：" + measure)
		}
	}
	hasSafety := false
	for _, measure := range req.Safety {
		if !isBlank(measure) {
			hasSafety = true
			break
		}
	}
	if req.Submit && !hasSafety {
		return core.Invalid("请选择安全措施")
	}
	if user.IsApprover() {
		return nil
	}
	// 劳务端规则：申请周期按 shiftDateIssue 放行（含 18:00 前的昨日周期），
	// 未来日期不限；申请的道路段数不做上限限制。
	return nil
}

func (s *ApplicationService) validateSegment(ctx context.Context, req *SegmentRequest) error {
	road, err := s.roads.Get(ctx, req.FeatureID)
	if err != nil {
		return err
	}
	occupyType, err := parseOccupyType(req.OccupyType)
	if err != nil {
		return err
	}
	start, end := req.StartValue(), req.EndValue()
	if end <= start {
		return core.Invalid("占道结束里程必须大于起始里程")
	}
	minMeters := s.properties.Occupy.MinSegmentMeters
	if end-start < minMeters {
		return core.Invalid("占道范围至少 " + itoa(minMeters) + " 米")
	}
	length := int(road.LengthM)
	if start < 0 || end > length {
		return core.Invalid("占道范围超出 " + road.Name + " 的里程（0–" + itoa(length) + "m）")
	}
	if !road.AllowHalf && occupyType == core.OccupyHalf {
		return core.Invalid(road.Name + " 不允许半占，只能全占")
	}
	return nil
}

func (s *ApplicationService) validateEntityForSubmit(ctx context.Context, app *core.Application) error {
	if len(app.Segments) == 0 {
		return core.Invalid("请至少选择一段道路")
	}
	if len(app.Safety) == 0 {
		return core.Invalid("请选择安全措施")
	}
	if app.ApplyEndDate == nil || app.ApplyEndDate.IsZero() {
		if core.ToMinutes(app.EndTime) <= core.ToMinutes(app.StartTime) {
			return core.Invalid("结束时间必须晚于开始时间")
		}
	}
	minMeters := s.properties.Occupy.MinSegmentMeters
	for _, segment := range app.Segments {
		road, err := s.roads.Get(ctx, segment.FeatureID)
		if err != nil {
			return err
		}
		if segment.EndM-segment.StartM < minMeters {
			return core.Invalid("占道范围至少 " + itoa(minMeters) + " 米")
		}
		if !road.AllowHalf && segment.OccupyType == core.OccupyHalf {
			return core.Invalid(road.Name + " 不允许半占，只能全占")
		}
	}
	return nil
}

// resolveUnitAlias 计算申请单要落库的四字单位别名：以 sys_user.unit_short 为准，
// 优先取申报账号本人在 sys_user 中维护的别名（单位一致时），其次按单位全称查同单位账号，
// 都没有时才按规则生成（同时避开两处已占用的别名）。完整名称始终保留在 applicant_unit。
func (s *ApplicationService) resolveUnitAlias(ctx context.Context, app *core.Application, unit string) (string, error) {
	unit = strings.TrimSpace(unit)
	db := s.store.DB()
	var excludeID int64
	if app != nil {
		excludeID = app.ID
	}
	if app != nil && app.OwnerID > 0 {
		owner, err := data.FindUserByID(ctx, db, app.OwnerID)
		if err != nil {
			return "", err
		}
		if owner != nil && owner.UnitShort != "" && strings.TrimSpace(owner.Unit) == unit {
			return owner.UnitShort, nil
		}
	}
	if alias, err := data.UserUnitShort(ctx, db, unit); err != nil {
		return "", err
	} else if alias != "" {
		return alias, nil
	}
	aliases, err := data.UnitAliasMap(ctx, db, excludeID)
	if err != nil {
		return "", err
	}
	if userAliases, err := data.UserUnitAliasMap(ctx, db, 0); err != nil {
		return "", err
	} else {
		for name, alias := range userAliases {
			if _, exists := aliases[name]; !exists {
				aliases[name] = alias
			}
		}
	}
	return core.UnitAliasResolve(unit, aliases), nil
}

// applyFields 校验并写入表单字段（同时重建路段、车辆、安全措施明细）。
func (s *ApplicationService) applyFields(ctx context.Context, app *core.Application, req *ApplicationSaveRequest,
	now time.Time) error {
	defaultOccupy, err := parseOccupyType(req.DefaultOccupy)
	if err != nil {
		return err
	}
	applyDate, err := core.ParseDate(req.ApplyDate)
	if err != nil {
		return core.Invalid("申请日期格式不正确，应为 yyyy-MM-dd")
	}
	unit := strings.TrimSpace(req.ApplicantUnit)
	unitShort, err := s.resolveUnitAlias(ctx, app, unit)
	if err != nil {
		return err
	}
	app.ApplicantUnit = unit
	// unit_short 单独存四字别名，不覆盖 applicant_unit 全称
	app.UnitShort = unitShort
	app.Contact = strings.TrimSpace(req.Contact)
	app.Phone = strings.TrimSpace(req.Phone)
	app.Reason = strings.TrimSpace(req.Reason)
	app.Purpose = req.Purpose
	app.ApplyDate = applyDate
	app.ApplyEndDate = nil
	if endDate := strings.TrimSpace(req.ApplyEndDate); endDate != "" {
		parsed, err := core.ParseDate(endDate)
		if err != nil {
			return core.Invalid("结束日期格式不正确，应为 yyyy-MM-dd")
		}
		app.ApplyEndDate = &parsed
	}
	app.StartTime = req.StartTime
	app.EndTime = req.EndTime
	app.DefaultOccupy = defaultOccupy
	remark := ""
	if req.Remark != nil {
		remark = strings.TrimSpace(*req.Remark)
	}
	app.Remark = &remark
	app.UpdatedAt = core.Timestamp{Time: now}

	app.Segments = make([]core.ApplicationSegment, 0, len(req.Segments))
	for index, segmentRequest := range req.Segments {
		road, err := s.roads.Get(ctx, segmentRequest.FeatureID)
		if err != nil {
			return err
		}
		rangeMode := parseRangeMode(segmentRequest.RangeMode)
		start, end := segmentRequest.StartValue(), segmentRequest.EndValue()
		if rangeMode == core.RangeAll {
			start = 0
			end = int(road.LengthM)
		}
		occupyType, err := parseOccupyType(segmentRequest.OccupyType)
		if err != nil {
			return err
		}
		app.Segments = append(app.Segments, core.ApplicationSegment{
			ApplicationID: app.ID,
			FeatureID:     road.FeatureID,
			RangeMode:     rangeMode,
			StartM:        start,
			EndM:          end,
			OccupyType:    occupyType,
			SortNo:        index,
		})
	}

	app.Vehicles = make([]core.ApplicationVehicle, 0, len(req.Vehicles))
	vehicleIndex := 0
	for _, vehicleRequest := range req.Vehicles {
		if isBlank(vehicleRequest.Type) {
			continue
		}
		note := ""
		var notePtr *string
		if vehicleRequest.Note != nil {
			note = strings.TrimSpace(*vehicleRequest.Note)
			notePtr = &note
		}
		// 车辆按路段录入时带上所属路段、自己的时段、占道方式与地图点位；
		// 这些字段全空就是旧的申请级车辆，行为与以前一致。
		var startTime, endTime *string
		if value := strings.TrimSpace(vehicleRequest.StartTime); value != "" {
			startTime = &value
		}
		if value := strings.TrimSpace(vehicleRequest.EndTime); value != "" {
			endTime = &value
		}
		var occupyTypePtr *core.OccupyType
		if value := strings.TrimSpace(vehicleRequest.OccupyType); value != "" {
			parsed, err := parseOccupyType(value)
			if err != nil {
				return err
			}
			occupyTypePtr = &parsed
		}
		app.Vehicles = append(app.Vehicles, core.ApplicationVehicle{
			ApplicationID: app.ID,
			FeatureID:     strings.TrimSpace(vehicleRequest.FeatureID),
			VehicleType:   strings.TrimSpace(vehicleRequest.Type),
			Quantity:      vehicleRequest.CountValue(),
			StartTime:     startTime,
			EndTime:       endTime,
			OccupyType:    occupyTypePtr,
			AtM:           vehicleRequest.AtValue(),
			Note:          notePtr,
			SortNo:        vehicleIndex,
		})
		vehicleIndex++
	}

	app.Safety = make([]core.ApplicationSafety, 0, len(req.Safety))
	safetyIndex := 0
	seen := make(map[string]bool, len(req.Safety))
	for _, measure := range req.Safety {
		if isBlank(measure) {
			continue
		}
		trimmed := strings.TrimSpace(measure)
		if seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		app.Safety = append(app.Safety, core.ApplicationSafety{
			ApplicationID: app.ID,
			Measure:       trimmed,
			SortNo:        safetyIndex,
		})
		safetyIndex++
	}
	return nil
}

func (s *ApplicationService) diff(ctx context.Context, app *core.Application,
	req *ApplicationSaveRequest) ([]core.HistoryChangeVO, error) {
	changes := make([]core.HistoryChangeVO, 0, 8)
	add := func(field, before, after string) {
		if before != after {
			changes = append(changes, core.HistoryChangeVO{Field: field, From: before, To: after})
		}
	}
	requestOccupy, err := parseOccupyType(req.DefaultOccupy)
	if err != nil {
		return nil, err
	}
	add("申请单位", app.ApplicantUnit, strings.TrimSpace(req.ApplicantUnit))
	add("占道类型", core.OccupyText(app.DefaultOccupy), core.OccupyText(requestOccupy))
	add("联系人", app.Contact, strings.TrimSpace(req.Contact))
	add("联系电话", app.Phone, strings.TrimSpace(req.Phone))
	add("作业内容", app.Reason, strings.TrimSpace(req.Reason))
	add("用途", app.Purpose, req.Purpose)
	add("时段", slotTextOf(app), requestSlotText(req))

	storedSegments, err := s.storedSegmentText(ctx, app.Segments)
	if err != nil {
		return nil, err
	}
	requestSegments, err := s.requestSegmentText(ctx, req.Segments)
	if err != nil {
		return nil, err
	}
	add("占道位置", storedSegments, requestSegments)
	add("车辆设备", storedVehicleText(app.Vehicles), requestVehicleText(req.Vehicles))
	add("安全措施", storedSafetyText(app.Safety), safetyTextOf(req.Safety))
	add("备注", emptyAsNone(app.Remark), emptyAsNone(req.Remark))
	return changes, nil
}

// storedSegmentText 处理记录里的「占道位置」文案：只写路段名。
//
// 不带桩号与里程 —— 一张单动辄两三条路段，一串 K0+000～K0+151 约 151m 在
// 审批记录里会换行糊成一片；读者关心的是「改了哪条路」，具体里程在详情与
// PDF 里都有。相应地，只改里程不改路段时不算「占道位置」变更。
func (s *ApplicationService) storedSegmentText(ctx context.Context,
	segments []core.ApplicationSegment) (string, error) {
	if len(segments) == 0 {
		return "未选路段", nil
	}
	names := make([]string, 0, len(segments))
	for _, segment := range segments {
		road, err := s.roads.Find(ctx, segment.FeatureID)
		if err != nil {
			return "", err
		}
		names = append(names, roadNameText(road))
	}
	return join(names, "；"), nil
}

func (s *ApplicationService) requestSegmentText(ctx context.Context,
	segments []SegmentRequest) (string, error) {
	if len(segments) == 0 {
		return "未选路段", nil
	}
	names := make([]string, 0, len(segments))
	for _, segment := range segments {
		road, err := s.roads.Get(ctx, segment.FeatureID)
		if err != nil {
			return "", err
		}
		names = append(names, roadNameText(road))
	}
	return join(names, "；"), nil
}

// roadNameText 路段名；查不到路网时退回「未知道路」，与 core.SegmentText 同口径。
func roadNameText(road *core.Road) string {
	if road == nil {
		return "未知道路"
	}
	return road.Name
}

func storedVehicleText(vehicles []core.ApplicationVehicle) string {
	if len(vehicles) == 0 {
		return "未填"
	}
	parts := make([]string, 0, len(vehicles))
	for _, vehicle := range vehicles {
		name := vehicle.VehicleType
		if vehicle.VehicleType == "其他" && vehicle.Note != nil && !isBlank(*vehicle.Note) {
			name = *vehicle.Note
		}
		parts = append(parts, name+"×"+itoa(vehicle.Quantity))
	}
	return join(parts, "、")
}

func requestVehicleText(vehicles []VehicleRequest) string {
	if len(vehicles) == 0 {
		return "未填"
	}
	parts := make([]string, 0, len(vehicles))
	for _, vehicle := range vehicles {
		if isBlank(vehicle.Type) {
			continue
		}
		name := vehicle.Type
		if vehicle.Type == "其他" && vehicle.Note != nil && !isBlank(*vehicle.Note) {
			name = *vehicle.Note
		}
		parts = append(parts, name+"×"+itoa(vehicle.CountValue()))
	}
	if len(parts) == 0 {
		return "未填"
	}
	return join(parts, "、")
}

func storedSafetyText(safety []core.ApplicationSafety) string {
	if len(safety) == 0 {
		return "无"
	}
	parts := make([]string, 0, len(safety))
	for _, measure := range safety {
		parts = append(parts, measure.Measure)
	}
	return join(parts, "、")
}

func safetyTextOf(measures []string) string {
	if len(measures) == 0 {
		return "无"
	}
	return join(measures, "、")
}

func emptyAsNone(value *string) string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return "无"
	}
	return *value
}

/* -------------------------------- 状态与辅助 -------------------------------- */

func (s *ApplicationService) resolveDate(date *core.Date, dateScope string) (*core.Date, error) {
	if date != nil && !date.IsZero() {
		return date, nil
	}
	scope := strings.ToUpper(strings.TrimSpace(dateScope))
	switch scope {
	case "", "ALL":
		return nil, nil
	case "TODAY":
		value := core.DateOf(time.Now())
		return &value, nil
	case "TOMORROW":
		value := core.DateOf(time.Now().AddDate(0, 0, 1))
		return &value, nil
	case "YESTERDAY":
		value := core.DateOf(time.Now().AddDate(0, 0, -1))
		return &value, nil
	}
	return nil, core.Invalid("dateScope 只能是 TODAY / TOMORROW / YESTERDAY / ALL")
}

// approveStage 校验当前账号能否在这一级审批，并返回审批后的目标状态。
// 片区经理：PENDING -> SITE_PENDING；场保部：SITE_PENDING -> APPROVED。
// 场保部不得越过片区经理直接通过（存量 PENDING 单据同样先等片区经理）。
func approveStage(app *core.Application, user *core.Principal) (core.AppStatus, error) {
	if user.IsAreaManager() {
		if app.Status != core.StatusPending {
			return "", core.State("当前不是片区经理审批环节")
		}
		return core.StatusSitePending, nil
	}
	if user.IsManager() {
		if app.Status == core.StatusPending {
			return "", core.Forbidden("需先由片区经理审批")
		}
		if app.Status != core.StatusSitePending {
			return "", core.State("只有待审批的申请可以审批")
		}
		return core.StatusApproved, nil
	}
	return "", core.Forbidden("无权审批")
}

// lockMapScopedFields 把「总图改单」不允许改的字段回填成库里的原值。
//
// 允许改的只有三样：Segments（占道位置与幅度）、Reason（申请原因）、Safety（安全措施）。
// 单位、联系人、电话、用途、申请日期与时段、占道类型、车辆、备注一律锁定，
// 这样这条入口既改不动审批依据，也改不动单据状态。
func lockMapScopedFields(app *core.Application, req *ApplicationSaveRequest) {
	req.ApplicantUnit = app.ApplicantUnit
	req.Contact = app.Contact
	req.Phone = app.Phone
	req.Purpose = app.Purpose
	req.ApplyDate = app.ApplyDate.String()
	req.ApplyEndDate = ""
	if app.ApplyEndDate != nil && !app.ApplyEndDate.IsZero() {
		req.ApplyEndDate = app.ApplyEndDate.String()
	}
	req.StartTime = app.StartTime
	req.EndTime = app.EndTime
	req.DefaultOccupy = string(app.DefaultOccupy)
	if app.Remark == nil {
		req.Remark = nil
	} else {
		remark := *app.Remark
		req.Remark = &remark
	}
	vehicles := make([]VehicleRequest, 0, len(app.Vehicles))
	for _, vehicle := range app.Vehicles {
		count := FlexInt(vehicle.Quantity)
		item := VehicleRequest{Type: vehicle.VehicleType, Count: &count, FeatureID: vehicle.FeatureID}
		if vehicle.Note != nil {
			note := *vehicle.Note
			item.Note = &note
		}
		if vehicle.StartTime != nil {
			item.StartTime = *vehicle.StartTime
		}
		if vehicle.EndTime != nil {
			item.EndTime = *vehicle.EndTime
		}
		if vehicle.OccupyType != nil {
			item.OccupyType = string(*vehicle.OccupyType)
		}
		if vehicle.AtM != nil {
			at := FlexInt(*vehicle.AtM)
			item.AtM = &at
		}
		vehicles = append(vehicles, item)
	}
	req.Vehicles = vehicles
}

func clearApproval(app *core.Application) {
	app.AreaApproverID = nil
	app.AreaApproverName = nil
	app.AreaApproverDept = nil
	app.AreaApprovedAt = nil
	app.AreaOpinion = nil
	app.AreaAction = nil
	app.ApproverID = nil
	app.ApproverName = nil
	app.ApproverDept = nil
	app.ApprovedAt = nil
	app.ApprovalOpinion = nil
	app.ApprovalAction = nil
	app.AdjustNote = nil
}

// fillAreaApproval 记录片区经理这一级的审批结果。
func fillAreaApproval(app *core.Application, user *core.Principal, now time.Time, action core.ApprovalAction,
	opinion string) {
	approverID := user.ID
	approverName := user.Name
	approverDept := user.Unit
	app.AreaApproverID = &approverID
	app.AreaApproverName = &approverName
	app.AreaApproverDept = &approverDept
	app.AreaApprovedAt = core.Stamp(now)
	app.AreaAction = &action
	app.AreaOpinion = &opinion
}

func fillApproval(app *core.Application, user *core.Principal, now time.Time, action core.ApprovalAction,
	opinion string, adjustNote *string) {
	approverID := user.ID
	approverName := user.Name
	approverDept := user.Unit
	app.ApproverID = &approverID
	app.ApproverName = &approverName
	app.ApproverDept = &approverDept
	app.ApprovedAt = core.Stamp(now)
	app.ApprovalAction = &action
	app.ApprovalOpinion = &opinion
	app.AdjustNote = adjustNote
}

func historyEntry(action string, user *core.Principal, changes []core.HistoryChangeVO,
	now time.Time) core.ApplicationHistory {
	entry := core.ApplicationHistory{
		Action:       action,
		OperatorName: user.Name,
		OccurredAt:   now,
	}
	operatorID := user.ID
	entry.OperatorID = &operatorID
	if len(changes) > 0 {
		if raw, err := json.Marshal(changes); err == nil {
			text := string(raw)
			entry.ChangesJSON = &text
		}
	}
	return entry
}

func parseOccupyType(value string) (core.OccupyType, error) {
	trimmed := strings.ToUpper(strings.TrimSpace(value))
	if trimmed == "" {
		return "", core.Invalid("占道类型只能是 FULL 或 HALF")
	}
	switch core.OccupyType(trimmed) {
	case core.OccupyFull, core.OccupyHalf:
		return core.OccupyType(trimmed), nil
	}
	return "", core.Invalid("占道类型只能是 FULL 或 HALF")
}

func parseRangeMode(value string) core.RangeMode {
	trimmed := strings.ToUpper(strings.TrimSpace(value))
	if trimmed == string(core.RangeAll) {
		return core.RangeAll
	}
	return core.RangeCustom
}
