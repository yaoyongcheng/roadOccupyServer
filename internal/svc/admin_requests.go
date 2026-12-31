package svc

import (
	"math"
	"regexp"
	"strings"

	"roadoccupy.local/server/internal/core"
)

/* --------------------------- 管理台请求体 --------------------------- */

type AccountCreateRequest struct {
	Account  string `json:"account"`
	Password string `json:"password"`
	Name     string `json:"name"`
	Unit     string `json:"unit"`
	Phone    string `json:"phone"`
	Title    string `json:"title"`
	Role     string `json:"role"`
	Enabled  *bool  `json:"enabled"`
}

type AccountUpdateRequest struct {
	Account     string `json:"account"`
	Name        string `json:"name"`
	Unit        string `json:"unit"`
	Phone       string `json:"phone"`
	Title       string `json:"title"`
	Role        string `json:"role"`
	NewPassword string `json:"newPassword"`
}

type AccountStatusRequest struct {
	Enabled *bool `json:"enabled"`
}

type RolePermissionUpdateRequest struct {
	PermissionCodes []string `json:"permissionCodes"`
}

type RoleCreateRequest struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// BaseRole 基础角色：LABOR / AREA_MANAGER / MANAGER，决定登录入口与审批口径。
	BaseRole string `json:"baseRole"`
	// CopyFrom 可选：复制该角色的权限作为初始权限配置（空表示从空白开始）。
	CopyFrom string `json:"copyFrom"`
}

type AccountPermissionUpdateRequest struct {
	PermissionCodes []string `json:"permissionCodes"`
}

type ProcessNodeSaveRequest struct {
	Name        string `json:"name"`
	NodeType    string `json:"nodeType"`
	RoleCode    string `json:"roleCode"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled"`
	// 单据状态配置：nil 表示不修改（新增时按节点类型取默认值），传空串按非法值校验。
	BeforeStatus  *string `json:"beforeStatus"`
	ApproveStatus *string `json:"approveStatus"`
	RejectStatus  *string `json:"rejectStatus"`
}

type ProcessNodeStatusRequest struct {
	Enabled *bool `json:"enabled"`
}

type ProcessNodeReorderRequest struct {
	IDs []FlexInt64 `json:"ids"`
}

/* --------------------------- 地图道路划片区管理 --------------------------- */

type RoadDistrictSaveRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	// RoadIDs / AccountIDs 传 null 或不传表示「不修改既有绑定」（新增时为空）；
	// 传 [] 表示显式清空。
	RoadIDs    *[]string `json:"roadIds"`
	AccountIDs *[]int64  `json:"accountIds"`
}

type DistrictRoadsUpdateRequest struct {
	RoadIDs []string `json:"roadIds"`
}

// DistrictRoadSplitRequest 手动分段：在地图上点击路段的位置（地图坐标）把路段打断为两段。
type DistrictRoadSplitRequest struct {
	FeatureID string  `json:"featureId"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	// Take 选择划入当前片区的半段：before=道路起点到点击处，after=点击处到道路终点（默认 after）
	Take string `json:"take"`
}

type DistrictAccountsUpdateRequest struct {
	AccountIDs []int64 `json:"accountIds"`
}

type DistrictAccountAddRequest struct {
	AccountID int64 `json:"accountId"`
}

/* ------------------------------- 图例管理 ------------------------------- */

type MapLegendSaveRequest struct {
	LegendType  string `json:"legendType"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Shape       string `json:"shape"`
	VehicleType string `json:"vehicleType"`
	RoadTone    string `json:"roadTone"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled"`
}

type MapLegendStatusRequest struct {
	Enabled *bool `json:"enabled"`
}

const (
	maxLegendName = 20
	maxLegendDesc = 120
)

const (
	maxDistrictRoads    = 200
	maxDistrictAccounts = 50
)

var districtColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

/* --------------------------- 管理台校验 --------------------------- */

var accountPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{2,32}$`)
var roleCodePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,15}$`)

// IsAdminRole 判断是否为管理台三个内置业务角色（不含超级管理员与自定义角色）。
func IsAdminRole(value string) bool {
	switch value {
	case "LABOR", "AREA_MANAGER", "MANAGER":
		return true
	}
	return false
}

// validateAccountRole 校验账号角色编码：允许内置角色与已创建的自定义角色编码，
// 具体是否存在/停用由服务层查 sys_role 校验。allowSuper 仅用于编辑账号（允许提交原值 SUPER_ADMIN，
// 能否变更由服务层按目标账号的角色判定），新增账号始终不允许创建超级管理员。
func validateAccountRole(errors *[]FieldError, role string, allowSuper bool) {
	role = strings.ToUpper(strings.TrimSpace(role))
	if role == "" {
		*errors = append(*errors, FieldError{Field: "role", Message: "请选择账号角色"})
		return
	}
	if role == string(core.RoleSuperAdmin) {
		if !allowSuper {
			*errors = append(*errors, FieldError{Field: "role", Message: "不能将账号设置为超级管理员"})
		}
		return
	}
	if !roleCodePattern.MatchString(role) {
		*errors = append(*errors, FieldError{Field: "role", Message: "账号角色不合法"})
	}
}

func validateAccountBase(errors *[]FieldError, account, name, unit, phone, title, role string, allowSuper bool) {
	addNotBlank(errors, "account", account, "请填写登录账号")
	if !isBlank(account) {
		if charLen(account) > 32 {
			*errors = append(*errors, FieldError{Field: "account", Message: "登录账号不能超过 32 字"})
		} else if !accountPattern.MatchString(strings.TrimSpace(account)) {
			*errors = append(*errors, FieldError{Field: "account", Message: "登录账号只能包含字母、数字、下划线、点和短横线"})
		}
	}
	addNotBlank(errors, "name", name, "请填写姓名")
	addMax(errors, "name", name, 64, "姓名不能超过 64 字")
	addNotBlank(errors, "unit", unit, "请填写所属单位")
	addMax(errors, "unit", unit, 128, "所属单位不能超过 128 字")
	addNotBlank(errors, "phone", phone, "请填写联系电话")
	if !isBlank(phone) && !phonePattern.MatchString(phone) {
		*errors = append(*errors, FieldError{Field: "phone", Message: "联系电话格式不正确"})
	}
	addNotBlank(errors, "title", title, "请填写职务")
	addMax(errors, "title", title, 64, "职务不能超过 64 字")
	validateAccountRole(errors, role, allowSuper)
}

func ValidateAccountCreate(req *AccountCreateRequest) []FieldError {
	errors := make([]FieldError, 0, 8)
	validateAccountBase(&errors, req.Account, req.Name, req.Unit, req.Phone, req.Title,
		strings.ToUpper(strings.TrimSpace(req.Role)), false)
	addNotBlank(&errors, "password", req.Password, "请填写登录密码")
	if !isBlank(req.Password) && (charLen(req.Password) < 6 || charLen(req.Password) > 64) {
		errors = append(errors, FieldError{Field: "password", Message: "登录密码长度需为 6~64 位"})
	}
	return errors
}

func ValidateAccountUpdate(req *AccountUpdateRequest) []FieldError {
	errors := make([]FieldError, 0, 8)
	validateAccountBase(&errors, req.Account, req.Name, req.Unit, req.Phone, req.Title,
		strings.ToUpper(strings.TrimSpace(req.Role)), true)
	if req.NewPassword != "" && (charLen(req.NewPassword) < 6 || charLen(req.NewPassword) > 64) {
		errors = append(errors, FieldError{Field: "newPassword", Message: "新密码长度需为 6~64 位"})
	}
	return errors
}

func ValidateAccountStatus(req *AccountStatusRequest) []FieldError {
	errors := make([]FieldError, 0, 1)
	if req.Enabled == nil {
		errors = append(errors, FieldError{Field: "enabled", Message: "请指定启用或停用"})
	}
	return errors
}

func validatePermissionCodesField(errors *[]FieldError, codes []string) {
	if len(codes) > 100 {
		*errors = append(*errors, FieldError{Field: "permissionCodes", Message: "权限数量超出上限"})
	}
	for _, code := range codes {
		if isBlank(code) {
			*errors = append(*errors, FieldError{Field: "permissionCodes", Message: "权限标识不能为空"})
			return
		}
	}
}

func ValidateRolePermissionUpdate(req *RolePermissionUpdateRequest) []FieldError {
	errors := make([]FieldError, 0, 2)
	validatePermissionCodesField(&errors, req.PermissionCodes)
	return errors
}

func ValidateRoleCreate(req *RoleCreateRequest) []FieldError {
	errors := make([]FieldError, 0, 6)
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if code == "" {
		errors = append(errors, FieldError{Field: "code", Message: "请填写角色编码"})
	} else if !roleCodePattern.MatchString(code) {
		errors = append(errors, FieldError{Field: "code",
			Message: "角色编码需以大写字母开头，仅包含大写字母、数字、下划线（2~16 位）"})
	} else if code == string(core.RoleSuperAdmin) {
		errors = append(errors, FieldError{Field: "code", Message: "角色编码 SUPER_ADMIN 为系统保留"})
	}
	addNotBlank(&errors, "name", req.Name, "请填写角色名称")
	addMax(&errors, "name", req.Name, 64, "角色名称不能超过 64 字")
	addMax(&errors, "description", req.Description, 255, "角色说明不能超过 255 字")
	baseRole := strings.ToUpper(strings.TrimSpace(req.BaseRole))
	if baseRole == "" {
		errors = append(errors, FieldError{Field: "baseRole", Message: "请选择基础角色"})
	} else if !IsAdminRole(baseRole) {
		errors = append(errors, FieldError{Field: "baseRole", Message: "基础角色只能是劳务分包、片区经理或场保部管理员"})
	}
	copyFrom := strings.ToUpper(strings.TrimSpace(req.CopyFrom))
	if copyFrom != "" && !roleCodePattern.MatchString(copyFrom) {
		errors = append(errors, FieldError{Field: "copyFrom", Message: "复制权限的来源角色不合法"})
	}
	return errors
}

func ValidateAccountPermissionUpdate(req *AccountPermissionUpdateRequest) []FieldError {
	errors := make([]FieldError, 0, 2)
	validatePermissionCodesField(&errors, req.PermissionCodes)
	return errors
}

func ValidateProcessNodeSave(req *ProcessNodeSaveRequest) []FieldError {
	errors := make([]FieldError, 0, 9)
	addNotBlank(&errors, "name", req.Name, "请填写节点名称")
	addMax(&errors, "name", req.Name, 64, "节点名称不能超过 64 字")
	addNotBlank(&errors, "roleCode", req.RoleCode, "请选择处理角色")
	if !isBlank(req.RoleCode) && !roleCodePattern.MatchString(strings.ToUpper(strings.TrimSpace(req.RoleCode))) {
		errors = append(errors, FieldError{Field: "roleCode", Message: "处理角色不合法"})
	}
	addMax(&errors, "description", req.Description, 255, "节点说明不能超过 255 字")
	nodeType := strings.ToUpper(strings.TrimSpace(req.NodeType))
	// 扩展节点支持提交节点与审批节点；NOTIFY 作为历史知会类型继续兼容。
	if nodeType != "" && nodeType != "APPROVAL" && nodeType != "SUBMIT" && nodeType != "NOTIFY" {
		errors = append(errors, FieldError{Field: "nodeType", Message: "扩展节点类型只能是审批节点或提交节点"})
	}
	errors = append(errors, validateProcessNodeStatusFields(nodeType, req)...)
	return errors
}

/* --------------------------- 流程节点状态配置校验 --------------------------- */

// 节点状态配置（审批前 / 审批通过后 / 驳回后）沿用单据的五个状态枚举：
//   - 提交节点（含历史 NOTIFY）：审批前固定草稿，提交后可转到更靠后的待审批 / 预审批 / 已审批；
//   - 审批节点：审批前只能是待审批或预审批，审批通过后必须更靠后，驳回后可回到草稿或已驳回。

func normalizeNodeStatus(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func nodeIsSubmitLike(nodeType string) bool {
	nodeType = strings.ToUpper(strings.TrimSpace(nodeType))
	return nodeType == core.NodeTypeSubmit || nodeType == core.NodeTypeNotify
}

// 状态推进次序：草稿 → 待审批 → 预审批 → 已审批；已驳回为终态不参与排序。
func nodeStatusRank(value string) int {
	switch core.AppStatus(value) {
	case core.StatusDraft:
		return 0
	case core.StatusPending:
		return 1
	case core.StatusSitePending:
		return 2
	case core.StatusApproved:
		return 3
	}
	return -1
}

func nodeBeforeStatusAllowed(nodeType, value string) bool {
	nodeType = strings.ToUpper(strings.TrimSpace(nodeType))
	switch core.AppStatus(value) {
	case core.StatusDraft:
		// 仅提交节点从草稿发起；nodeType 为空（更新请求未带类型）时放行，由服务层结合现有节点类型再校验。
		return nodeType == "" || nodeIsSubmitLike(nodeType)
	case core.StatusPending, core.StatusSitePending:
		return nodeType == "" || nodeType == core.NodeTypeApproval
	}
	return false
}

func nodeApproveStatusAllowed(value string) bool {
	switch core.AppStatus(value) {
	case core.StatusPending, core.StatusSitePending, core.StatusApproved:
		return true
	}
	return false
}

func nodeRejectStatusAllowed(value string) bool {
	return value == string(core.StatusRejected) || value == string(core.StatusDraft)
}

func nodeStatusLabelWord(nodeType string, submitWord, approvalWord string) string {
	if nodeIsSubmitLike(nodeType) {
		return submitWord
	}
	return approvalWord
}

func validateProcessNodeStatusFields(nodeType string, req *ProcessNodeSaveRequest) []FieldError {
	errors := make([]FieldError, 0, 3)
	var before, approve string
	beforeProvided := req.BeforeStatus != nil
	approveProvided := req.ApproveStatus != nil
	if beforeProvided {
		before = normalizeNodeStatus(*req.BeforeStatus)
		if before == "" {
			errors = append(errors, FieldError{Field: "beforeStatus",
				Message: "请选择" + nodeStatusLabelWord(nodeType, "提交前状态", "审批前状态")})
		} else if !nodeBeforeStatusAllowed(nodeType, before) {
			message := "审批前状态只能是待审批或预审批"
			if nodeIsSubmitLike(nodeType) {
				message = "提交节点的提交前状态必须为草稿"
			}
			errors = append(errors, FieldError{Field: "beforeStatus", Message: message})
		}
	}
	if approveProvided {
		approve = normalizeNodeStatus(*req.ApproveStatus)
		if approve == "" {
			errors = append(errors, FieldError{Field: "approveStatus",
				Message: "请选择" + nodeStatusLabelWord(nodeType, "提交后状态", "审批通过后状态")})
		} else if !nodeApproveStatusAllowed(approve) {
			errors = append(errors, FieldError{Field: "approveStatus",
				Message: nodeStatusLabelWord(nodeType, "提交后状态", "审批通过后状态") + "只能是待审批、预审批或已审批"})
		} else if beforeProvided && nodeBeforeStatusAllowed(nodeType, before) &&
			nodeStatusRank(approve) <= nodeStatusRank(before) {
			errors = append(errors, FieldError{Field: "approveStatus",
				Message: nodeStatusLabelWord(nodeType, "提交后状态", "审批通过后状态") + "应晚于" +
					nodeStatusLabelWord(nodeType, "提交前状态", "审批前状态")})
		}
	}
	if req.RejectStatus != nil {
		reject := normalizeNodeStatus(*req.RejectStatus)
		if reject == "" {
			errors = append(errors, FieldError{Field: "rejectStatus", Message: "请选择驳回后状态"})
		} else if !nodeRejectStatusAllowed(reject) {
			errors = append(errors, FieldError{Field: "rejectStatus", Message: "驳回后状态只能是已驳回或草稿"})
		}
	}
	return errors
}

// validateProcessNodeStatusConfig 校验补全默认值后的完整状态配置。
// 用于更新接口只传部分字段时，把库中原值与新值合并后再做一次整体校验。
func validateProcessNodeStatusConfig(nodeType, before, approve, reject string) error {
	before, approve, reject = normalizeNodeStatus(before), normalizeNodeStatus(approve), normalizeNodeStatus(reject)
	fieldErrors := validateProcessNodeStatusFields(nodeType, &ProcessNodeSaveRequest{
		BeforeStatus: &before, ApproveStatus: &approve, RejectStatus: &reject,
	})
	if len(fieldErrors) > 0 {
		return core.Invalid(fieldErrors[0].Message)
	}
	if nodeStatusRank(approve) <= nodeStatusRank(before) {
		return core.Invalid(nodeStatusLabelWord(nodeType, "提交后状态", "审批通过后状态") + "应晚于" +
			nodeStatusLabelWord(nodeType, "提交前状态", "审批前状态"))
	}
	return nil
}

func ValidateProcessNodeStatus(req *ProcessNodeStatusRequest) []FieldError {
	errors := make([]FieldError, 0, 1)
	if req.Enabled == nil {
		errors = append(errors, FieldError{Field: "enabled", Message: "请指定启用或停用"})
	}
	return errors
}

func ValidateProcessNodeReorder(req *ProcessNodeReorderRequest) []FieldError {
	errors := make([]FieldError, 0, 3)
	if len(req.IDs) == 0 {
		errors = append(errors, FieldError{Field: "ids", Message: "节点顺序不能为空"})
	}
	if len(req.IDs) > 200 {
		errors = append(errors, FieldError{Field: "ids", Message: "一次最多调整 200 个节点"})
	}
	for _, id := range req.IDs {
		if int64(id) <= 0 {
			errors = append(errors, FieldError{Field: "ids", Message: "节点 id 不合法"})
			break
		}
	}
	return errors
}

func validateDistrictRoadIDsField(errors *[]FieldError, roadIDs []string) {
	if len(roadIDs) > maxDistrictRoads {
		*errors = append(*errors, FieldError{Field: "roadIds", Message: "片区道路数量不能超过 200 条"})
	}
	for _, id := range roadIDs {
		if isBlank(id) {
			*errors = append(*errors, FieldError{Field: "roadIds", Message: "道路标识不能为空"})
			return
		}
	}
}

func validateDistrictAccountIDsField(errors *[]FieldError, accountIDs []int64) {
	if len(accountIDs) > maxDistrictAccounts {
		*errors = append(*errors, FieldError{Field: "accountIds", Message: "绑定账号数量不能超过 50 个"})
	}
	for _, id := range accountIDs {
		if id <= 0 {
			*errors = append(*errors, FieldError{Field: "accountIds", Message: "绑定账号不合法"})
			return
		}
	}
}

func ValidateRoadDistrictSave(req *RoadDistrictSaveRequest) []FieldError {
	errors := make([]FieldError, 0, 6)
	addNotBlank(&errors, "name", req.Name, "请填写片区名称")
	addMax(&errors, "name", req.Name, 64, "片区名称不能超过 64 字")
	addMax(&errors, "description", req.Description, 255, "片区说明不能超过 255 字")
	if color := strings.TrimSpace(req.Color); color != "" && !districtColorPattern.MatchString(color) {
		errors = append(errors, FieldError{Field: "color", Message: "片区颜色应为 #RRGGBB 格式"})
	}
	if req.RoadIDs != nil {
		validateDistrictRoadIDsField(&errors, *req.RoadIDs)
	}
	if req.AccountIDs != nil {
		validateDistrictAccountIDsField(&errors, *req.AccountIDs)
	}
	return errors
}

func ValidateDistrictRoadsUpdate(req *DistrictRoadsUpdateRequest) []FieldError {
	errors := make([]FieldError, 0, 2)
	validateDistrictRoadIDsField(&errors, req.RoadIDs)
	return errors
}

func ValidateDistrictRoadSplit(req *DistrictRoadSplitRequest) []FieldError {
	errors := make([]FieldError, 0, 3)
	addNotBlank(&errors, "featureId", req.FeatureID, "请选择要分段的路段")
	if math.IsNaN(req.X) || math.IsInf(req.X, 0) || math.IsNaN(req.Y) || math.IsInf(req.Y, 0) {
		errors = append(errors, FieldError{Field: "x", Message: "分段位置坐标不合法"})
	}
	switch strings.ToLower(strings.TrimSpace(req.Take)) {
	case "", "before", "after":
	default:
		errors = append(errors, FieldError{Field: "take", Message: "分段选择方式应为 before 或 after"})
	}
	return errors
}

func ValidateDistrictAccountsUpdate(req *DistrictAccountsUpdateRequest) []FieldError {
	errors := make([]FieldError, 0, 2)
	validateDistrictAccountIDsField(&errors, req.AccountIDs)
	return errors
}

func ValidateDistrictAccountAdd(req *DistrictAccountAddRequest) []FieldError {
	errors := make([]FieldError, 0, 1)
	if req.AccountID <= 0 {
		errors = append(errors, FieldError{Field: "accountId", Message: "请选择要绑定的账号"})
	}
	return errors
}

/* ------------------------------- 图例管理 ------------------------------- */

func normalizeLegendType(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func normalizeLegendShape(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func normalizeLegendColor(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func normalizeLegendRoadTone(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func ValidateMapLegendSave(req *MapLegendSaveRequest) []FieldError {
	errors := make([]FieldError, 0, 8)
	legendType := normalizeLegendType(req.LegendType)
	if legendType == "" {
		errors = append(errors, FieldError{Field: "legendType", Message: "请选择图例类型"})
	} else if !core.IsValidLegendType(legendType) {
		errors = append(errors, FieldError{Field: "legendType", Message: "图例类型只能是车辆图例或道路图例"})
	}

	addNotBlank(&errors, "name", req.Name, "请填写图例名称")
	addMax(&errors, "name", req.Name, maxLegendName, "图例名称不能超过 20 字")

	color := strings.TrimSpace(req.Color)
	if color == "" {
		errors = append(errors, FieldError{Field: "color", Message: "请填写图例颜色"})
	} else if !districtColorPattern.MatchString(color) {
		errors = append(errors, FieldError{Field: "color", Message: "图例颜色应为 #RRGGBB 格式"})
	}

	shape := normalizeLegendShape(req.Shape)
	if shape == "" {
		errors = append(errors, FieldError{Field: "shape", Message: "请选择图例形状"})
	} else if !core.IsValidLegendShape(shape) {
		errors = append(errors, FieldError{Field: "shape", Message: "图例形状不合法"})
	}

	switch legendType {
	case core.LegendTypeVehicle:
		vehicleType := strings.TrimSpace(req.VehicleType)
		if vehicleType == "" {
			errors = append(errors, FieldError{Field: "vehicleType", Message: "请选择或填写绑定的车辆类型"})
		} else if !core.IsValidLegendVehicleType(vehicleType) {
			errors = append(errors, FieldError{Field: "vehicleType", Message: "车辆类型名称不能超过 20 字"})
		}
	case core.LegendTypeRoad:
		roadTone := normalizeLegendRoadTone(req.RoadTone)
		if roadTone == "" {
			errors = append(errors, FieldError{Field: "roadTone", Message: "请选择绑定的道路状态"})
		} else if !core.IsValidRoadTone(roadTone) {
			errors = append(errors, FieldError{Field: "roadTone", Message: "绑定的道路状态不合法"})
		}
	}

	addMax(&errors, "description", req.Description, maxLegendDesc, "图例说明不能超过 120 字")
	return errors
}

func ValidateMapLegendStatus(req *MapLegendStatusRequest) []FieldError {
	errors := make([]FieldError, 0, 1)
	if req.Enabled == nil {
		errors = append(errors, FieldError{Field: "enabled", Message: "请指定启用或停用"})
	}
	return errors
}
