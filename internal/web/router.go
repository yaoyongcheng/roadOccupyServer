package web

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
	"roadoccupy.local/server/internal/svc"
)

// App 聚合所有服务，供 Handler 组装路由。
type App struct {
	Cfg         *config.Config
	Tokens      *svc.JwtProvider
	Auth        *svc.AuthService
	Users       *svc.UserService
	Apps        *svc.ApplicationService
	Complaints  *svc.ComplaintService
	Meetings    *svc.MeetingService
	Maps        *svc.MapService
	Snapshots   *svc.MapSnapshotService
	Credentials *svc.CredentialService
	Store       *data.Store
}

// Handler 组装全部路由与中间件。
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()

	/* ------------------------------- 认证 ------------------------------- */
	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("POST /api/auth/refresh", a.refresh)
	mux.HandleFunc("POST /api/auth/logout", a.logout)
	mux.HandleFunc("GET /api/auth/me", a.me)

	/* ------------------------------- 健康检查 ------------------------------- */
	mux.HandleFunc("GET /api/health", a.health)
	mux.HandleFunc("GET /api/ready", a.ready)

	/* --------------------------- 运维 / 接口文档 --------------------------- */
	mux.HandleFunc("GET /actuator/health", a.actuatorHealth)
	mux.HandleFunc("GET /actuator/info", a.actuatorInfo)
	mux.HandleFunc("GET /v3/api-docs", a.apiDocs)
	mux.HandleFunc("GET /v3/api-docs/swagger-config", a.swaggerConfig)
	mux.HandleFunc("GET /swagger-ui.html", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/swagger-ui/index.html", http.StatusFound)
	})
	mux.HandleFunc("GET /swagger-ui/", a.swaggerUI)

	/* ------------------------------- 个人中心 ------------------------------- */
	mux.HandleFunc("GET /api/profile", a.profile)
	mux.HandleFunc("PUT /api/profile", a.updateProfile)

	/* ------------------------------- 字典 ------------------------------- */
	mux.HandleFunc("GET /api/meta", a.meta)

	/* ------------------------------- 占道申请 ------------------------------- */
	mux.HandleFunc("GET /api/applications", a.listApplications)
	mux.HandleFunc("POST /api/applications", requireRole(core.RoleLabor, a.createApplication))
	mux.HandleFunc("POST /api/applications/manager-create", requireRole(core.RoleManager, a.createByManager))
	mux.HandleFunc("GET /api/applications/{id}", a.applicationDetail)
	mux.HandleFunc("PUT /api/applications/{id}", requireRole(core.RoleLabor, a.updateApplication))
	mux.HandleFunc("POST /api/applications/{id}/submit", requireRole(core.RoleLabor, a.submitApplication))
	mux.HandleFunc("POST /api/applications/{id}/withdraw", requireRole(core.RoleLabor, a.withdrawApplication))
	mux.HandleFunc("GET /api/applications/{id}/conflicts", a.applicationConflicts)
	mux.HandleFunc("POST /api/applications/{id}/complaints", requireRole(core.RoleLabor, a.createComplaint))
	mux.HandleFunc("POST /api/applications/{id}/approve",
		requireAnyRole(core.RoleAreaManager, core.RoleManager)(a.approveApplication))
	mux.HandleFunc("POST /api/applications/{id}/reject",
		requireAnyRole(core.RoleAreaManager, core.RoleManager)(a.rejectApplication))
	mux.HandleFunc("POST /api/applications/{id}/approve-with-edit",
		requireRole(core.RoleManager, a.approveWithEdit))
	mux.HandleFunc("PUT /api/applications/{id}/manager-edit", requireRole(core.RoleManager, a.managerEdit))
	// 总图「一键审批」：场保部专属（片区经理页面上没有这个入口）
	mux.HandleFunc("POST /api/applications/approve-batch", requireRole(core.RoleManager, a.approveBatch))
	mux.HandleFunc("POST /api/applications/{id}/cancel", requireRole(core.RoleManager, a.cancelApplication))

	/* ------------------------------- 现场投诉 ------------------------------- */
	mux.HandleFunc("GET /api/complaints", a.listComplaints)
	mux.HandleFunc("GET /api/complaints/{id}", a.complaintDetail)
	mux.HandleFunc("POST /api/complaints/{id}/reply", requireRole(core.RoleManager, a.replyComplaint))

	/* ------------------------------- 工作台 / 冲突 / 协调会 ------------------------------- */
	mux.HandleFunc("GET /api/workbench/summary",
		requireAnyRole(core.RoleAreaManager, core.RoleManager)(a.workbenchSummary))
	mux.HandleFunc("GET /api/conflicts", requireRole(core.RoleManager, a.conflictGroups))
	mux.HandleFunc("GET /api/conflicts/{featureId}", requireRole(core.RoleManager, a.conflictGroup))
	mux.HandleFunc("POST /api/conflicts/resolve", requireRole(core.RoleManager, a.resolveConflicts))
	mux.HandleFunc("GET /api/meetings/{date}", requireRole(core.RoleManager, a.meeting))
	mux.HandleFunc("POST /api/meetings/{date}/confirm", requireRole(core.RoleManager, a.confirmMeeting))

	/* ------------------------------- 地图 ------------------------------- */
	mux.HandleFunc("GET /api/map/site", a.mapSite)
	mux.HandleFunc("GET /api/map/overview", a.mapOverview)
	mux.HandleFunc("GET /api/map/live", a.mapLive)
	mux.HandleFunc("GET /api/map/snapshot", a.mapSnapshot)
	mux.HandleFunc("GET /api/map/snapshot/history", requireRole(core.RoleManager, a.mapSnapshotHistory))
	mux.HandleFunc("GET /api/map/picture", a.mapPicture)
	mux.HandleFunc("POST /api/map/snapshot/sync", requireRole(core.RoleManager, a.mapSnapshotSync))

	/* ------------------------------- 外部系统集成 ------------------------------- */
	mux.HandleFunc("PUT /api/integrations/credentials/{systemCode}",
		requireRole(core.RoleManager, a.saveCredential))
	mux.HandleFunc("GET /api/integrations/credentials/{systemCode}",
		requireRole(core.RoleManager, a.credentialStatus))
	mux.HandleFunc("GET /api/integrations/credentials/{systemCode}/secret",
		requireRole(core.RoleManager, a.revealCredential))

	// 未匹配到的路径统一 404，避免暴露内部结构
	mux.HandleFunc("/", notFound)

	handler := withAuth(a.Store, a.Tokens, mux)
	handler = withCORS(a.Cfg, handler)
	handler = withTrace(handler)
	return withRecover(handler)
}

/* --------------------------------- 认证 --------------------------------- */

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var req svc.LoginRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateLogin(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Auth.Login(r.Context(), &req)
	})
}

func (a *App) refresh(w http.ResponseWriter, r *http.Request) {
	var req svc.RefreshTokenRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateRefresh(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Auth.Refresh(r.Context(), req.RefreshToken)
	})
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		// 登出是幂等操作：令牌已过期或未携带时直接返回成功
		principal := principalFromHeader(r, a)
		if err := a.Auth.Logout(r.Context(), principal); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

// principalFromHeader 登出接口是公开路径，不经过鉴权中间件，这里按需解析令牌。
func principalFromHeader(r *http.Request, a *App) *core.Principal {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	token, ok := bearerToken(header)
	if !ok {
		return nil
	}
	userID, _, failure := a.Tokens.Parse(token)
	if failure != svc.TokenOK {
		return nil
	}
	var principal *core.Principal
	err := a.Store.Read(r.Context(), func(ex data.Ex) error {
		user, err := data.FindUserByID(r.Context(), ex, userID)
		if err != nil || user == nil || !user.Enabled {
			return err
		}
		principal = svc.PrincipalOf(user)
		return nil
	})
	if err != nil {
		return nil
	}
	return principal
}

func (a *App) me(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Auth.Me(r.Context(), principal)
	})
}

/* ------------------------------- 健康检查 ------------------------------- */

// healthVO 字段顺序对齐 Java LinkedHashMap，便于逐字节比对。
type healthVO struct {
	Status string `json:"status"`
	Time   string `json:"time"`
}

type readyVO struct {
	Status   string `json:"status"`
	Database string `json:"database"`
	Time     string `json:"time"`
}

func (a *App) health(w http.ResponseWriter, r *http.Request) {
	writeOK(w, r, healthVO{Status: "UP", Time: nowText()})
}

func (a *App) ready(w http.ResponseWriter, r *http.Request) {
	body := readyVO{Status: "UP", Database: "UP", Time: nowText()}
	if err := a.Store.DB().PingContext(r.Context()); err != nil {
		body.Status = "DOWN"
		body.Database = "DOWN"
	}
	writeOK(w, r, body)
}

/* ------------------------------- 个人中心 ------------------------------- */

func (a *App) profile(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Users.Profile(r.Context(), principal)
	})
}

func (a *App) updateProfile(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	var req svc.ProfileUpdateRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateProfile(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Users.UpdateProfile(r.Context(), principal, &req)
	})
}

/* --------------------------------- 字典 --------------------------------- */

func (a *App) meta(w http.ResponseWriter, r *http.Request) {
	occupyTypes := make([]core.EnumOptionVO, 0, 2)
	for _, item := range core.OccupyTypes() {
		occupyTypes = append(occupyTypes, core.EnumOptionVO{Value: string(item), Label: item.Label()})
	}
	statuses := make([]core.EnumOptionVO, 0, 5)
	for _, item := range core.AppStatuses() {
		statuses = append(statuses, core.EnumOptionVO{Value: string(item), Label: item.Label()})
	}
	complaintStatuses := make([]core.EnumOptionVO, 0, 2)
	for _, item := range core.ComplaintStatuses() {
		complaintStatuses = append(complaintStatuses,
			core.EnumOptionVO{Value: string(item), Label: item.Label()})
	}
	cfg := a.Cfg.Occupy
	writeOK(w, r, core.MetaVO{
		Purposes:               core.Purposes,
		VehicleTypes:           core.VehicleTypes,
		SafetyMeasures:         core.SafetyMeasures,
		RejectPresets:          core.RejectPresets,
		OccupyTypes:            occupyTypes,
		Statuses:               statuses,
		ComplaintStatuses:      complaintStatuses,
		MaxSegments:            cfg.MaxSegments,
		MaxSubmitSegments:      cfg.MaxSubmitSegments,
		MinSegmentMeters:       cfg.MinSegmentMeters,
		MaxPhotos:              cfg.MaxPhotos,
		ConflictOverlapMinutes: cfg.ConflictOverlapMinutes,
		Deadline:               cfg.Deadline,
	})
}

/* ------------------------------- 占道申请 ------------------------------- */

func (a *App) listApplications(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	query := r.URL.Query()
	statuses, err := parseStatuses(query["status"])
	if err != nil {
		badRequest(w, r)
		return
	}
	var date *core.Date
	if raw := strings.TrimSpace(query.Get("date")); raw != "" {
		parsed, err := core.ParseDate(raw)
		if err != nil {
			badRequest(w, r)
			return
		}
		date = &parsed
	}
	page, err := queryInt(query.Get("page"), 0)
	if err != nil {
		badRequest(w, r)
		return
	}
	size, err := queryInt(query.Get("size"), 20)
	if err != nil {
		badRequest(w, r)
		return
	}
	dateScope := query.Get("dateScope")
	if dateScope == "" {
		dateScope = "ALL"
	}
	sortName := query.Get("sort")
	if sortName == "" {
		sortName = "UPDATED_DESC"
	}
	handle(w, r, func() (any, error) {
		return a.Apps.List(r.Context(), principal, statuses, query.Get("keyword"), query.Get("occupyType"),
			date, dateScope, page, size, sortName, query.Get("scope"))
	})
}

func (a *App) createApplication(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	var req svc.ApplicationSaveRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateApplicationSave(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.Create(r.Context(), &req, principal)
	})
}

func (a *App) createByManager(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	var req svc.ApplicationSaveRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateApplicationSave(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.CreateByManager(r.Context(), &req, principal)
	})
}

func (a *App) applicationDetail(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		// scope=MINE：劳务端强制只看自己的单据，管理员同样受限
		onlyMine := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("scope")), "MINE")
		return a.Apps.Detail(r.Context(), id, principal, onlyMine)
	})
}

func (a *App) updateApplication(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.ApplicationSaveRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateApplicationSave(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.Update(r.Context(), id, &req, principal)
	})
}

func (a *App) submitApplication(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.Submit(r.Context(), id, principal)
	})
}

func (a *App) withdrawApplication(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.Withdraw(r.Context(), id, principal)
	})
}

func (a *App) applicationConflicts(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.Conflicts(r.Context(), id, principal)
	})
}

func (a *App) approveApplication(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.ApprovalRequest
	if err := decodeBody(r, &req, true); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateApproval(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.Approve(r.Context(), id, req.Opinion, principal)
	})
}

func (a *App) rejectApplication(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.RejectRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateReject(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.Reject(r.Context(), id, req.Opinion, principal)
	})
}

func (a *App) approveWithEdit(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.ManagerEditApproveRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateManagerEditApprove(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.ApproveWithEdit(r.Context(), id, &req, principal)
	})
}

func (a *App) managerEdit(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.ManagerEditRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateApplicationSave(&req.ApplicationSaveRequest); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.ManagerEdit(r.Context(), id, &req, principal)
	})
}

// approveBatch 一键审批（占道总图）：按日期 + 时段把待审批单据一次批完，仅场保部。
func (a *App) approveBatch(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	var req svc.ApproveBatchRequest
	if err := decodeBody(r, &req, true); err != nil {
		badRequest(w, r)
		return
	}
	date, err := core.ParseDate(req.Date)
	if err != nil {
		badRequest(w, r)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.ApproveBatch(r.Context(), date, req.StartTime, req.EndTime, req.Opinion, principal)
	})
}

func (a *App) cancelApplication(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.Cancel(r.Context(), id, principal)
	})
}

/* ------------------------------- 现场投诉 ------------------------------- */

func (a *App) createComplaint(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.ComplaintCreateRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateComplaintCreate(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Complaints.Create(r.Context(), id, &req, principal)
	})
}

func (a *App) listComplaints(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	query := r.URL.Query()
	var status *core.ComplaintStatus
	if raw := strings.TrimSpace(query.Get("status")); raw != "" {
		value := core.ComplaintStatus(strings.ToUpper(raw))
		if value != core.ComplaintSubmitted && value != core.ComplaintReplied {
			badRequest(w, r)
			return
		}
		status = &value
	}
	page, err := queryInt(query.Get("page"), 0)
	if err != nil {
		badRequest(w, r)
		return
	}
	size, err := queryInt(query.Get("size"), 20)
	if err != nil {
		badRequest(w, r)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Complaints.List(r.Context(), principal, status, page, size)
	})
}

func (a *App) complaintDetail(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Complaints.Detail(r.Context(), id, principal)
	})
}

func (a *App) replyComplaint(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.ComplaintReplyRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateComplaintReply(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Complaints.Reply(r.Context(), id, req.Opinion, principal)
	})
}

/* ------------------------- 工作台 / 冲突 / 协调会 ------------------------- */

func (a *App) workbenchSummary(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.WorkbenchSummary(r.Context(), principal)
	})
}

func (a *App) conflictGroups(w http.ResponseWriter, r *http.Request) {
	date, ok := queryDate(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Meetings.Groups(r.Context(), date)
	})
}

func (a *App) conflictGroup(w http.ResponseWriter, r *http.Request) {
	date, ok := queryDate(w, r)
	if !ok {
		return
	}
	featureID := r.PathValue("featureId")
	handle(w, r, func() (any, error) {
		return a.Meetings.Group(r.Context(), date, featureID)
	})
}

func (a *App) resolveConflicts(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	var req svc.ResolveConflictRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateResolveConflict(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.ResolveKeepFirst(r.Context(), &req, principal)
	})
}

func (a *App) meeting(w http.ResponseWriter, r *http.Request) {
	date, ok := pathDate(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Meetings.Meeting(r.Context(), date)
	})
}

func (a *App) confirmMeeting(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	date, ok := pathDate(w, r)
	if !ok {
		return
	}
	var req svc.MeetingConfirmRequest
	if err := decodeBody(r, &req, true); err != nil {
		badRequest(w, r)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Meetings.Confirm(r.Context(), date, req.Force, principal)
	})
}

/* --------------------------------- 地图 --------------------------------- */

func (a *App) mapSite(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Maps.Site(r.Context())
	})
}

func (a *App) mapOverview(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	date, ok := queryDate(w, r)
	if !ok {
		return
	}
	showConflict := principal.IsManager()
	if raw := strings.TrimSpace(r.URL.Query().Get("showConflict")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			badRequest(w, r)
			return
		}
		showConflict = parsed
	}
	startTime := r.URL.Query().Get("startTime")
	endTime := r.URL.Query().Get("endTime")
	handle(w, r, func() (any, error) {
		return a.Maps.Overview(r.Context(), date, startTime, endTime, showConflict)
	})
}

// mapLive 实时地图：此刻正在占道的点位与路段着色。
// 只要登录即可查看（不做 owner 收口）：现场任何账号都要能看到别人正在占的路。
func (a *App) mapLive(w http.ResponseWriter, r *http.Request) {
	if requirePrincipal(w, r) == nil {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Maps.Live(r.Context(), time.Now())
	})
}

func (a *App) mapSnapshot(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Snapshots.Status(r.Context())
	})
}

func (a *App) mapSnapshotHistory(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Snapshots.History(r.Context())
	})
}

func (a *App) mapPicture(w http.ResponseWriter, r *http.Request) {
	picture, err := a.Snapshots.Picture(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	if picture == nil || len(picture.Content) == 0 {
		writeError(w, r, core.NotFound("还没有同步过地图预览图"))
		return
	}
	contentType := picture.ContentType
	if contentType == "" {
		contentType = "image/png"
	}
	w.Header().Set("Content-Type", contentType)
	// 一张截图对应一个快照，浏览器可以放心缓存
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(picture.Content); err != nil {
		return
	}
}

func (a *App) mapSnapshotSync(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Snapshots.Sync(r.Context(), principal.Account)
	})
}

/* ------------------------------- 外部系统集成 ------------------------------- */

func (a *App) saveCredential(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	systemCode := r.PathValue("systemCode")
	var req svc.CredentialSaveRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateCredentialSave(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Credentials.Save(r.Context(), systemCode, req, principal.Account)
	})
}

func (a *App) credentialStatus(w http.ResponseWriter, r *http.Request) {
	systemCode := r.PathValue("systemCode")
	handle(w, r, func() (any, error) {
		return a.Credentials.Status(r.Context(), systemCode)
	})
}

func (a *App) revealCredential(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	systemCode := r.PathValue("systemCode")
	reveal, _ := strconv.ParseBool(r.URL.Query().Get("reveal"))
	if !reveal {
		// 默认不返回明文：避免误打开页面或随手请求就把账号密码带走
		writeError(w, r, core.Invalid("读取明文凭据必须显式传入 reveal=true"))
		return
	}
	handle(w, r, func() (any, error) {
		return a.Credentials.Resolve(r.Context(), systemCode, principal.Account, "api-reveal")
	})
}

/* --------------------------------- 辅助 --------------------------------- */

func requirePrincipal(w http.ResponseWriter, r *http.Request) *core.Principal {
	principal := principalOf(r.Context())
	if principal == nil {
		unauthorized(w, r, core.CodeUnauthorized)
		return nil
	}
	return principal
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := r.PathValue("id")
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		badRequest(w, r)
		return 0, false
	}
	return value, true
}

func pathDate(w http.ResponseWriter, r *http.Request) (*core.Date, bool) {
	raw := r.PathValue("date")
	parsed, err := core.ParseDate(raw)
	if err != nil {
		badRequest(w, r)
		return nil, false
	}
	return &parsed, true
}

func queryDate(w http.ResponseWriter, r *http.Request) (*core.Date, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("date"))
	if raw == "" {
		return nil, true
	}
	parsed, err := core.ParseDate(raw)
	if err != nil {
		badRequest(w, r)
		return nil, false
	}
	return &parsed, true
}

func queryInt(raw string, fallback int) (int, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return fallback, nil
	}
	return strconv.Atoi(value)
}

func parseStatuses(values []string) ([]core.AppStatus, error) {
	statuses := make([]core.AppStatus, 0, len(values))
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			trimmed := strings.ToUpper(strings.TrimSpace(part))
			if trimmed == "" {
				continue
			}
			status := core.AppStatus(trimmed)
			switch status {
			case core.StatusDraft, core.StatusPending, core.StatusSitePending, core.StatusApproved,
				core.StatusRejected:
				statuses = append(statuses, status)
			default:
				return nil, core.Invalid("请求参数格式不正确")
			}
		}
	}
	return statuses, nil
}

func nowText() string {
	return core.FormatDateTime(time.Now())
}
