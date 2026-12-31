package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
	"roadoccupy.local/server/internal/project"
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
	Groups      *svc.ConflictGroupService
	Maps        *svc.MapService
	Snapshots   *svc.MapSnapshotService
	Credentials *svc.CredentialService
	Reasons     *svc.ReasonHistoryService
	Admin       *svc.AdminService
	MapEditor   *svc.MapEditorService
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

	/* ------------------------------- 项目配置 ------------------------------- */
	mux.HandleFunc("GET /api/projects", a.projects)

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

	/* --------------------------- 申请原因历史（按用户） --------------------------- */
	mux.HandleFunc("GET /api/reason-history", a.reasonHistory)
	mux.HandleFunc("POST /api/reason-history/sync", a.syncReasonHistory)

	/* ------------------------------- 占道申请 ------------------------------- */
	mux.HandleFunc("GET /api/applications", a.listApplications)
	mux.HandleFunc("POST /api/applications", requireRole(core.RoleLabor, a.createApplication))
	mux.HandleFunc("POST /api/applications/manager-create", requireRole(core.RoleManager, a.createByManager))
	// 批量查询接口（新增，不改变下方单查 / 列表接口的能力与语义）
	mux.HandleFunc("GET /api/applications/batch", a.batchApplications)
	mux.HandleFunc("GET /api/applications/day-details", a.applicationDayDetails)
	// 当前用户申请表单历史填写记录（申请单位 / 联系人 / 联系电话模糊匹配候选项）
	mux.HandleFunc("GET /api/applications/field-history", a.applicationFieldHistory)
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
	mux.HandleFunc("PUT /api/applications/{id}/manager-edit", requireRole(core.RoleManager, a.managerEdit))
	// 总图「一键审批」：场保部专属（片区经理页面上没有这个入口）
	mux.HandleFunc("POST /api/applications/approve-batch", requireRole(core.RoleManager, a.approveBatch))
	mux.HandleFunc("POST /api/applications/{id}/cancel", requireRole(core.RoleManager, a.cancelApplication))

	/* ------------------------------- 现场投诉 ------------------------------- */
	mux.HandleFunc("GET /api/complaints", a.listComplaints)
	mux.HandleFunc("GET /api/complaints/{id}", a.complaintDetail)
	mux.HandleFunc("POST /api/complaints/{id}/reply", requireRole(core.RoleManager, a.replyComplaint))

	/* ------------------------------- 工作台 / 冲突 ------------------------------- */
	mux.HandleFunc("GET /api/workbench/summary",
		requireAnyRole(core.RoleAreaManager, core.RoleManager)(a.workbenchSummary))
	mux.HandleFunc("GET /api/conflicts", requireRole(core.RoleManager, a.conflictGroups))
	mux.HandleFunc("GET /api/conflicts/{featureId}", requireRole(core.RoleManager, a.conflictGroup))
	mux.HandleFunc("POST /api/conflicts/resolve", requireRole(core.RoleManager, a.resolveConflicts))

	/* ------------------------------- 地图 ------------------------------- */
	mux.HandleFunc("GET /api/map/site", a.mapSite)
	// 移动端新建申请「占道区域」选项（片区 + 道路范围，交界道路可归属多个片区）
	mux.HandleFunc("GET /api/map/districts", a.mapDistricts)
	mux.HandleFunc("GET /api/map/overview", a.mapOverview)
	// 占道总图首屏批量接口：一次返回 overview + site + meta（原三个单接口保持不变）
	mux.HandleFunc("GET /api/map/overview-bundle", a.mapOverviewBundle)
	mux.HandleFunc("GET /api/map/live", a.mapLive)
	mux.HandleFunc("GET /api/map/snapshot", a.mapSnapshot)
	mux.HandleFunc("GET /api/map/version", a.mapVersion)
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

	/* -------------------- 管理员桌面管理台（仅超级管理员） -------------------- */
	// 账号管理
	mux.HandleFunc("GET /api/admin/accounts", requireRole(core.RoleSuperAdmin, a.adminListAccounts))
	mux.HandleFunc("POST /api/admin/accounts", requireRole(core.RoleSuperAdmin, a.adminCreateAccount))
	mux.HandleFunc("PUT /api/admin/accounts/{id}", requireRole(core.RoleSuperAdmin, a.adminUpdateAccount))
	mux.HandleFunc("POST /api/admin/accounts/{id}/status",
		requireRole(core.RoleSuperAdmin, a.adminSetAccountStatus))
	mux.HandleFunc("DELETE /api/admin/accounts/{id}", requireRole(core.RoleSuperAdmin, a.adminDeleteAccount))
	mux.HandleFunc("GET /api/admin/authorizations", requireRole(core.RoleSuperAdmin, a.adminAuthorizations))
	mux.HandleFunc("PUT /api/admin/accounts/{id}/permissions",
		requireRole(core.RoleSuperAdmin, a.adminUpdateAccountPermissions))
	// 权限管理
	mux.HandleFunc("GET /api/admin/permissions", requireRole(core.RoleSuperAdmin, a.adminPermissionConfig))
	mux.HandleFunc("GET /api/admin/roles", requireRole(core.RoleSuperAdmin, a.adminRoles))
	mux.HandleFunc("POST /api/admin/roles", requireRole(core.RoleSuperAdmin, a.adminCreateRole))
	mux.HandleFunc("DELETE /api/admin/roles/{code}", requireRole(core.RoleSuperAdmin, a.adminDeleteRole))
	mux.HandleFunc("PUT /api/admin/roles/{code}/permissions",
		requireRole(core.RoleSuperAdmin, a.adminUpdateRolePermissions))
	// 申请流程节点管理
	mux.HandleFunc("GET /api/admin/flow/nodes", requireRole(core.RoleSuperAdmin, a.adminProcessNodes))
	mux.HandleFunc("POST /api/admin/flow/nodes", requireRole(core.RoleSuperAdmin, a.adminCreateProcessNode))
	mux.HandleFunc("POST /api/admin/flow/nodes/reorder",
		requireRole(core.RoleSuperAdmin, a.adminReorderProcessNodes))
	mux.HandleFunc("PUT /api/admin/flow/nodes/{id}", requireRole(core.RoleSuperAdmin, a.adminUpdateProcessNode))
	mux.HandleFunc("POST /api/admin/flow/nodes/{id}/status",
		requireRole(core.RoleSuperAdmin, a.adminSetProcessNodeStatus))
	mux.HandleFunc("DELETE /api/admin/flow/nodes/{id}", requireRole(core.RoleSuperAdmin, a.adminDeleteProcessNode))
	// 地图管理
	mux.HandleFunc("GET /api/admin/maps", requireRole(core.RoleSuperAdmin, a.adminMapConfig))
	mux.HandleFunc("GET /api/admin/maps/versions", requireRole(core.RoleSuperAdmin, a.adminMapVersions))
	mux.HandleFunc("GET /api/admin/maps/versions/{id}/picture",
		requireRole(core.RoleSuperAdmin, a.adminMapVersionPicture))
	mux.HandleFunc("GET /api/admin/maps/updates", requireRole(core.RoleSuperAdmin, a.adminMapUpdates))
	mux.HandleFunc("POST /api/admin/maps/sync", requireRole(core.RoleSuperAdmin, a.adminSyncMap))
	// 地图编辑器（工地数字地图管理云平台）：免登录会话 + 同源静态资源代理
	mux.HandleFunc("GET /api/admin/map-editor/launch", requireRole(core.RoleSuperAdmin, a.adminMapEditorLaunch))
	mux.HandleFunc("/map-editor/", a.mapEditorProxy)
	// 地图道路划片区管理（道路片区、道路范围与账号绑定）
	mux.HandleFunc("GET /api/admin/districts", requireRole(core.RoleSuperAdmin, a.adminListDistricts))
	mux.HandleFunc("POST /api/admin/districts", requireRole(core.RoleSuperAdmin, a.adminCreateDistrict))
	mux.HandleFunc("GET /api/admin/districts/{id}", requireRole(core.RoleSuperAdmin, a.adminDistrictDetail))
	mux.HandleFunc("PUT /api/admin/districts/{id}", requireRole(core.RoleSuperAdmin, a.adminUpdateDistrict))
	mux.HandleFunc("DELETE /api/admin/districts/{id}", requireRole(core.RoleSuperAdmin, a.adminDeleteDistrict))
	mux.HandleFunc("PUT /api/admin/districts/{id}/roads",
		requireRole(core.RoleSuperAdmin, a.adminUpdateDistrictRoads))
	mux.HandleFunc("POST /api/admin/districts/{id}/roads/split",
		requireRole(core.RoleSuperAdmin, a.adminSplitDistrictRoad))
	mux.HandleFunc("PUT /api/admin/districts/{id}/accounts",
		requireRole(core.RoleSuperAdmin, a.adminUpdateDistrictAccounts))
	mux.HandleFunc("POST /api/admin/districts/{id}/accounts",
		requireRole(core.RoleSuperAdmin, a.adminAddDistrictAccount))
	mux.HandleFunc("DELETE /api/admin/districts/{id}/accounts/{accountId}",
		requireRole(core.RoleSuperAdmin, a.adminRemoveDistrictAccount))

	// 地图图例管理
	mux.HandleFunc("GET /api/admin/legends", requireRole(core.RoleSuperAdmin, a.adminListLegends))
	mux.HandleFunc("GET /api/admin/legends/options",
		requireRole(core.RoleSuperAdmin, a.adminLegendOptions))
	mux.HandleFunc("POST /api/admin/legends", requireRole(core.RoleSuperAdmin, a.adminCreateLegend))
	mux.HandleFunc("PUT /api/admin/legends/{id}", requireRole(core.RoleSuperAdmin, a.adminUpdateLegend))
	mux.HandleFunc("POST /api/admin/legends/{id}/status",
		requireRole(core.RoleSuperAdmin, a.adminSetLegendStatus))
	mux.HandleFunc("DELETE /api/admin/legends/{id}", requireRole(core.RoleSuperAdmin, a.adminDeleteLegend))

	// 未匹配到的路径统一 404，避免暴露内部结构
	mux.HandleFunc("/", notFound)

	handler := withProject(withAuth(a.Store, a.Tokens, mux))
	handler = withCORS(a.Cfg, handler)
	handler = withTrace(handler)
	return withRecover(handler)
}

/* ------------------------------- 项目配置 ------------------------------- */

// projects 返回启用中的项目清单（管理台与移动端据此展示名称、默认归属与功能入口）。
func (a *App) projects(w http.ResponseWriter, r *http.Request) {
	writeOK(w, r, project.Current().PublicList())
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
		effectiveRole, err := data.ResolveBaseRole(r.Context(), ex, string(user.Role))
		if err != nil {
			return err
		}
		principal = svc.PrincipalOfWithRole(user, effectiveRole)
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

// metaVO 组装字典与启用中的图例配置：/api/meta 与总图批量接口共用同一份，避免两处漂移。
func (a *App) metaVO(ctx context.Context) (core.MetaVO, error) {
	legends, err := a.Admin.EnabledMapLegends(ctx)
	if err != nil {
		return core.MetaVO{}, err
	}
	vehicleTypes, err := a.Admin.VehicleTypes(ctx)
	if err != nil {
		return core.MetaVO{}, err
	}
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
	return core.MetaVO{
		Purposes:               core.Purposes,
		VehicleTypes:           vehicleTypes,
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
		Legends:                legends,
	}, nil
}

func (a *App) meta(w http.ResponseWriter, r *http.Request) {
	// 车辆类型等字典会随管理台图例配置实时变化，禁止浏览器/代理缓存旧字典
	w.Header().Set("Cache-Control", "no-store")
	handle(w, r, func() (any, error) {
		return a.metaVO(r.Context())
	})
}

/* --------------------------- 申请原因历史（按用户） --------------------------- */

// reasonHistory 当前登录用户最近使用的申请原因（最新在前，最多 5 条）。
func (a *App) reasonHistory(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Reasons.List(r.Context(), principal)
	})
}

// syncReasonHistory 把浏览器本地已有的原因历史合并到服务端（首次升级迁移）。
func (a *App) syncReasonHistory(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	var req svc.ReasonHistorySyncRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Reasons.Sync(r.Context(), principal, &req)
	})
}

/* ------------------------------- 占道申请 ------------------------------- */

// applicationFieldHistory 当前登录用户历史填写的申请单位 / 联系人 / 联系电话（仅作输入提示）。
func (a *App) applicationFieldHistory(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.FieldHistory(r.Context(), principal)
	})
}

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
	excludeExpiredPending := false
	if raw := strings.TrimSpace(query.Get("excludeExpiredPending")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			badRequest(w, r)
			return
		}
		excludeExpiredPending = parsed
	}
	handle(w, r, func() (any, error) {
		return a.Apps.List(r.Context(), principal, statuses, query.Get("keyword"), query.Get("occupyType"),
			date, dateScope, page, size, sortName, query.Get("scope"), excludeExpiredPending)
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

// batchApplications 批量取单据详情：GET /api/applications/batch?ids=1,2,3
//
// 与单查 Detail 同一套归属校验与装配逻辑：单张不存在 / 无权限只进 failed（code / message
// 与单查接口一致），其它单据照常返回。ids 支持逗号分隔或重复参数，最大 100 个。
func (a *App) batchApplications(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	ids, err := parseIDList(r.URL.Query()["ids"], maxBatchApplicationIDs)
	if err != nil {
		writeError(w, r, err)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.BatchDetail(r.Context(), ids, principal)
	})
}

// applicationDayDetails 按申请日期批量取开放单据详情：GET /api/applications/day-details?dates=...
//
// 替代旧前端「按日查列表 → 逐单查详情」的 N+1 请求链，筛选口径与旧流程一致：
// 待审批 / 预审批 / 已审批，每天最多 50 条（UPDATED_DESC）。
func (a *App) applicationDayDetails(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	query := r.URL.Query()
	raw := append(append([]string{}, query["dates"]...), query["date"]...)
	dates, err := parseDateList(raw, maxDayDetailDates)
	if err != nil {
		writeError(w, r, err)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Apps.DayDetails(r.Context(), dates, principal)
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
		// from=map：从占道总图气泡进入详情，不按片区拦截（任何片区经理均可查看单据详情）
		fromMap := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("from")), "map")
		return a.Apps.Detail(r.Context(), id, principal, onlyMine, fromMap)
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

// approveBatch 一键审批（占道总图）：按日期 + 时段把「预审批」单据一次终审，仅场保部。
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
		return a.Groups.Groups(r.Context(), date)
	})
}

func (a *App) conflictGroup(w http.ResponseWriter, r *http.Request) {
	date, ok := queryDate(w, r)
	if !ok {
		return
	}
	featureID := r.PathValue("featureId")
	handle(w, r, func() (any, error) {
		return a.Groups.Group(r.Context(), date, featureID)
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

/* --------------------------------- 地图 --------------------------------- */

func (a *App) mapSite(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Maps.Site(r.Context())
	})
}

func (a *App) mapDistricts(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Maps.Districts(r.Context())
	})
}

type overviewQuery struct {
	date         *core.Date
	startTime    string
	endTime      string
	showConflict bool
}

// parseOverviewQuery 解析 /map/overview 与 /map/overview-bundle 共用的查询参数，
// 保持两者对 date / startTime / endTime / showConflict 的默认值与校验完全一致。
func (a *App) parseOverviewQuery(w http.ResponseWriter, r *http.Request) (overviewQuery, bool) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return overviewQuery{}, false
	}
	date, ok := queryDate(w, r)
	if !ok {
		return overviewQuery{}, false
	}
	// 总图冲突着色对所有已登录角色默认开启（含劳务分包查看只读总图）；显式传 param 时以 param 为准
	showConflict := true
	if raw := strings.TrimSpace(r.URL.Query().Get("showConflict")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			badRequest(w, r)
			return overviewQuery{}, false
		}
		showConflict = parsed
	}
	return overviewQuery{
		date:         date,
		startTime:    r.URL.Query().Get("startTime"),
		endTime:      r.URL.Query().Get("endTime"),
		showConflict: showConflict,
	}, true
}

func (a *App) mapOverview(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	q, ok := a.parseOverviewQuery(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Maps.Overview(r.Context(), principal, q.date, q.startTime, q.endTime, q.showConflict)
	})
}

// mapOverviewBundle 占道总图首屏批量接口：
// 一次请求返回 { overview, site, meta }，分别与 /api/map/overview、/api/map/site、/api/meta
// 的 data 完全同构。overview 与 site 并发查询；参数 / 业务错误优先返回总图的错误，
// 与旧流程里总图请求失败时的提示一致。
func (a *App) mapOverviewBundle(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	q, ok := a.parseOverviewQuery(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		var (
			overview    *core.OverviewVO
			site        *core.MapSiteVO
			overviewErr error
			siteErr     error
			wg          sync.WaitGroup
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			overview, overviewErr = a.Maps.Overview(r.Context(), principal, q.date, q.startTime, q.endTime, q.showConflict)
		}()
		go func() {
			defer wg.Done()
			site, siteErr = a.Maps.Site(r.Context())
		}()
		wg.Wait()
		if overviewErr != nil {
			return nil, overviewErr
		}
		if siteErr != nil {
			return nil, siteErr
		}
		meta, err := a.metaVO(r.Context())
		if err != nil {
			return nil, err
		}
		return &core.OverviewBundleVO{Overview: overview, Site: site, Meta: meta}, nil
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

// mapVersion 当前地图快照版本（移动端每几秒探测一次，后台同步后自动刷新地图展示）。
func (a *App) mapVersion(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Snapshots.Version(r.Context())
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

const (
	maxBatchApplicationIDs = 100
	maxDayDetailDates      = 14
)

// parseIDList 解析逗号分隔 / 重复参数的正整数 id 列表，去重且保持原顺序。
func parseIDList(values []string, limit int) ([]int64, error) {
	ids := make([]int64, 0, len(values))
	seen := make(map[int64]bool, len(values))
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			raw := strings.TrimSpace(part)
			if raw == "" {
				continue
			}
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || id <= 0 {
				return nil, core.Invalid("ids 参数格式不正确")
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, core.Invalid("ids 不能为空")
	}
	if len(ids) > limit {
		return nil, core.Invalid("一次最多查询 100 张单据")
	}
	return ids, nil
}

// parseDateList 解析逗号分隔 / 重复参数的日期列表，去重且保持原顺序。
func parseDateList(values []string, limit int) ([]core.Date, error) {
	dates := make([]core.Date, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			raw := strings.TrimSpace(part)
			if raw == "" {
				continue
			}
			parsed, err := core.ParseDate(raw)
			if err != nil {
				return nil, core.Invalid("dates 参数格式不正确")
			}
			key := parsed.String()
			if seen[key] {
				continue
			}
			seen[key] = true
			dates = append(dates, parsed)
		}
	}
	if len(dates) == 0 {
		return nil, core.Invalid("dates 不能为空")
	}
	if len(dates) > limit {
		return nil, core.Invalid("一次最多查询 14 个日期")
	}
	return dates, nil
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
