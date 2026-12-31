package web

import (
	"net/http"
	"strconv"
	"strings"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/svc"
)

/* ------------------------- 管理员桌面管理台（仅场保部） ------------------------- */

func adminPaging(r *http.Request) (int, int, bool) {
	query := r.URL.Query()
	page, err := queryInt(query.Get("page"), 0)
	if err != nil || page < 0 {
		return 0, 0, false
	}
	size, err := queryInt(query.Get("size"), 20)
	if err != nil || size <= 0 {
		return 0, 0, false
	}
	if size > 100 {
		size = 100
	}
	return page, size, true
}

/* -------------------------------- 账号管理 -------------------------------- */

func (a *App) adminListAccounts(w http.ResponseWriter, r *http.Request) {
	page, size, ok := adminPaging(r)
	if !ok {
		badRequest(w, r)
		return
	}
	query := r.URL.Query()
	var enabled *bool
	if raw := strings.TrimSpace(query.Get("enabled")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			badRequest(w, r)
			return
		}
		enabled = &parsed
	}
	handle(w, r, func() (any, error) {
		return a.Admin.ListAccounts(r.Context(), query.Get("keyword"), query.Get("role"),
			query.Get("baseRole"), enabled, page, size)
	})
}

func (a *App) adminCreateAccount(w http.ResponseWriter, r *http.Request) {
	var req svc.AccountCreateRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateAccountCreate(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.CreateAccount(r.Context(), &req)
	})
}

func (a *App) adminUpdateAccount(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.AccountUpdateRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateAccountUpdate(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.UpdateAccount(r.Context(), id, &req, principal)
	})
}

func (a *App) adminSetAccountStatus(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.AccountStatusRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateAccountStatus(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.SetAccountEnabled(r.Context(), id, *req.Enabled, principal)
	})
}

func (a *App) adminDeleteAccount(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return nil, a.Admin.DeleteAccount(r.Context(), id, principal)
	})
}

/* -------------------------------- 权限管理 -------------------------------- */

func (a *App) adminPermissionConfig(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Admin.PermissionConfig(r.Context())
	})
}

func (a *App) adminRoles(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Admin.Roles(r.Context())
	})
}

func (a *App) adminCreateRole(w http.ResponseWriter, r *http.Request) {
	var req svc.RoleCreateRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateRoleCreate(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.CreateRole(r.Context(), &req)
	})
}

func (a *App) adminDeleteRole(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	handle(w, r, func() (any, error) {
		return nil, a.Admin.DeleteRole(r.Context(), code)
	})
}

func (a *App) adminUpdateRolePermissions(w http.ResponseWriter, r *http.Request) {
	var req svc.RolePermissionUpdateRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateRolePermissionUpdate(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	roleCode := r.PathValue("code")
	handle(w, r, func() (any, error) {
		return a.Admin.UpdateRolePermissions(r.Context(), roleCode, &req)
	})
}

func (a *App) adminAuthorizations(w http.ResponseWriter, r *http.Request) {
	keyword := r.URL.Query().Get("keyword")
	handle(w, r, func() (any, error) {
		return a.Admin.Authorizations(r.Context(), keyword)
	})
}

func (a *App) adminUpdateAccountPermissions(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.AccountPermissionUpdateRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateAccountPermissionUpdate(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.UpdateAccountPermissions(r.Context(), id, &req, principal)
	})
}

/* ------------------------------- 申请流程节点 ------------------------------- */

func (a *App) adminProcessNodes(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Admin.ProcessNodes(r.Context())
	})
}

func (a *App) adminCreateProcessNode(w http.ResponseWriter, r *http.Request) {
	var req svc.ProcessNodeSaveRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateProcessNodeSave(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.CreateProcessNode(r.Context(), &req)
	})
}

func (a *App) adminUpdateProcessNode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.ProcessNodeSaveRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateProcessNodeSave(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.UpdateProcessNode(r.Context(), id, &req)
	})
}

func (a *App) adminSetProcessNodeStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.ProcessNodeStatusRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateProcessNodeStatus(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.SetProcessNodeEnabled(r.Context(), id, *req.Enabled)
	})
}

func (a *App) adminDeleteProcessNode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return nil, a.Admin.DeleteProcessNode(r.Context(), id)
	})
}

func (a *App) adminReorderProcessNodes(w http.ResponseWriter, r *http.Request) {
	var req svc.ProcessNodeReorderRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateProcessNodeReorder(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.ReorderProcessNodes(r.Context(), &req)
	})
}

/* -------------------------------- 地图管理 -------------------------------- */

func (a *App) adminMapConfig(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Admin.MapConfig(r.Context())
	})
}

func (a *App) adminMapVersions(w http.ResponseWriter, r *http.Request) {
	handle(w, r, func() (any, error) {
		return a.Admin.MapVersions(r.Context())
	})
}

func (a *App) adminMapUpdates(w http.ResponseWriter, r *http.Request) {
	page, size, ok := adminPaging(r)
	if !ok {
		badRequest(w, r)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.MapUpdates(r.Context(), page, size)
	})
}

// adminMapVersionPicture 指定地图版本快照的预览截图（历史版本也可查看，仅超管可访问）。
func (a *App) adminMapVersionPicture(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		badRequest(w, r)
		return
	}
	picture, err := a.Snapshots.PictureFor(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if picture == nil || len(picture.Content) == 0 {
		writeError(w, r, core.NotFound("该版本没有预览图"))
		return
	}
	contentType := picture.ContentType
	if contentType == "" {
		contentType = "image/png"
	}
	w.Header().Set("Content-Type", contentType)
	// 历史快照不可变，但属于管理台私有资源：只允许浏览器私有缓存
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(picture.Content); err != nil {
		return
	}
}

func (a *App) adminSyncMap(w http.ResponseWriter, r *http.Request) {
	principal := requirePrincipal(w, r)
	if principal == nil {
		return
	}
	// 同步为耗时操作（源系统登录 → 版本 → 预览图 → 矢量），请求体可省略
	handle(w, r, func() (any, error) {
		return a.Admin.SyncMap(r.Context(), principal)
	})
}

/* --------------------------- 地图道路划片区管理 --------------------------- */

func (a *App) adminListDistricts(w http.ResponseWriter, r *http.Request) {
	page, size, ok := adminPaging(r)
	if !ok {
		badRequest(w, r)
		return
	}
	query := r.URL.Query()
	var accountID *int64
	if raw := strings.TrimSpace(query.Get("accountId")); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			badRequest(w, r)
			return
		}
		accountID = &parsed
	}
	handle(w, r, func() (any, error) {
		return a.Admin.ListDistricts(r.Context(), query.Get("keyword"), accountID, page, size)
	})
}

func (a *App) adminDistrictDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.District(r.Context(), id)
	})
}

func (a *App) adminCreateDistrict(w http.ResponseWriter, r *http.Request) {
	var req svc.RoadDistrictSaveRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateRoadDistrictSave(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.CreateDistrict(r.Context(), &req)
	})
}

func (a *App) adminUpdateDistrict(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.RoadDistrictSaveRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateRoadDistrictSave(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.UpdateDistrict(r.Context(), id, &req)
	})
}

func (a *App) adminDeleteDistrict(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	handle(w, r, func() (any, error) {
		return nil, a.Admin.DeleteDistrict(r.Context(), id)
	})
}

func (a *App) adminUpdateDistrictRoads(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.DistrictRoadsUpdateRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateDistrictRoadsUpdate(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.UpdateDistrictRoads(r.Context(), id, &req)
	})
}

func (a *App) adminSplitDistrictRoad(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.DistrictRoadSplitRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateDistrictRoadSplit(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.SplitDistrictRoad(r.Context(), id, &req)
	})
}

func (a *App) adminUpdateDistrictAccounts(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.DistrictAccountsUpdateRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateDistrictAccountsUpdate(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.UpdateDistrictAccounts(r.Context(), id, &req)
	})
}

func (a *App) adminAddDistrictAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req svc.DistrictAccountAddRequest
	if err := decodeBody(r, &req, false); err != nil {
		badRequest(w, r)
		return
	}
	if fieldErrors := svc.ValidateDistrictAccountAdd(&req); len(fieldErrors) > 0 {
		validationFailed(w, r, fieldErrors)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.AddDistrictAccount(r.Context(), id, &req)
	})
}

func (a *App) adminRemoveDistrictAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	accountID, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("accountId")), 10, 64)
	if err != nil || accountID <= 0 {
		badRequest(w, r)
		return
	}
	handle(w, r, func() (any, error) {
		return a.Admin.RemoveDistrictAccount(r.Context(), id, accountID)
	})
}
