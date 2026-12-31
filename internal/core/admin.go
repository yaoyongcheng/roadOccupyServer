package core

import (
	"strconv"
	"strings"
)

// 管理员桌面管理台相关的出参与枚举，与 web/admin.go 的接口一一对应。

// AdminRoleLabel 管理台里区分角色的展示名。
// 移动端的 Role.Label() 把片区经理与场保部都显示为「项目管理人员」，
// 管理台需要按职责区分，因此单独给出。
func AdminRoleLabel(role Role) string {
	switch role {
	case RoleLabor:
		return "劳务分包"
	case RoleAreaManager:
		return "片区经理"
	case RoleManager:
		return "场保部管理员"
	case RoleSuperAdmin:
		return "超级管理员"
	}
	return string(role)
}

// AdminRoles 管理台可配置 / 可筛选的业务内置角色（不含管理台专属的超级管理员）。
func AdminRoles() []Role {
	return []Role{RoleLabor, RoleAreaManager, RoleManager}
}

// 流程节点类型：提交节点、审批节点。
// NOTIFY 为历史知会类型，仅为兼容既有数据保留，展示口径与提交节点一致。
const (
	NodeTypeSubmit   = "SUBMIT"
	NodeTypeApproval = "APPROVAL"
	NodeTypeNotify   = "NOTIFY"
)

func ProcessNodeTypeLabel(nodeType string) string {
	switch nodeType {
	case NodeTypeSubmit, NodeTypeNotify:
		return "提交节点"
	case NodeTypeApproval:
		return "审批节点"
	}
	return nodeType
}

// 三个系统内置节点的 node_key：审批流转时按 key 读取节点配置的单据状态。
const (
	NodeKeySubmit       = "SUBMIT"
	NodeKeyAreaApproval = "AREA_APPROVAL"
	NodeKeySiteApproval = "SITE_APPROVAL"
)

// DefaultProcessNodeStatuses 按节点类型返回默认单据状态配置。
//
// 提交节点：草稿 → 待审批（驳回 已驳回）；审批节点：待审批 → 预审批（驳回 已驳回）。
// 与 V14 内置节点描述及 V17 迁移回填口径一致。
func DefaultProcessNodeStatuses(nodeType string) (before, approve, reject string) {
	if nodeType == NodeTypeSubmit || nodeType == NodeTypeNotify {
		return string(StatusDraft), string(StatusPending), string(StatusRejected)
	}
	return string(StatusPending), string(StatusSitePending), string(StatusRejected)
}

// IsValidAppStatus 判断单据状态枚举是否合法（五个状态之一）。
func IsValidAppStatus(code string) bool {
	switch AppStatus(strings.ToUpper(strings.TrimSpace(code))) {
	case StatusDraft, StatusPending, StatusSitePending, StatusApproved, StatusRejected:
		return true
	}
	return false
}

// ProcessNodeStatusLabel 节点状态配置的中文展示名；空值返回空串，脏值兜底原样返回。
func ProcessNodeStatusLabel(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return ""
	}
	if IsValidAppStatus(code) {
		return AppStatus(code).Label()
	}
	return code
}

// 地图同步记录状态。
const (
	MapSyncSuccess = "SUCCESS"
	MapSyncFailed  = "FAILED"
)

func MapSyncStatusLabel(status string) string {
	switch status {
	case MapSyncSuccess:
		return "更新成功"
	case MapSyncFailed:
		return "更新失败"
	}
	return status
}

/* -------------------------------- 账号管理 -------------------------------- */

type AdminAccountVO struct {
	ID        int64  `json:"id"`
	Account   string `json:"account"`
	Name      string `json:"name"`
	Unit      string `json:"unit"`
	UnitShort string `json:"unitShort"`
	Phone     string `json:"phone"`
	Title     string `json:"title"`
	Role      string `json:"role"`
	RoleLabel string `json:"roleLabel"`
	// BaseRole 实际生效的基础角色（自定义角色映射到内置基础角色，决定登录与审批口径）
	BaseRole string `json:"baseRole"`
	Enabled  bool   `json:"enabled"`
	// EnabledAt 等展示字段沿用既有时间格式
	CreatedAt *Timestamp `json:"createdAt,omitempty"`
	UpdatedAt *Timestamp `json:"updatedAt,omitempty"`
}

/* -------------------------------- 权限管理 -------------------------------- */

// 权限目录树的端划分：移动端（业务审批 App）与管理端（管理员桌面管理台）。
const (
	PermissionScopeMobile = "mobile"
	PermissionScopeAdmin  = "admin"
)

// 权限目录树节点类型：端 → 模块（一级页面）→ 页面 / 功能分区 → 权限项。
const (
	PermissionNodeScope      = "scope"
	PermissionNodeModule     = "module"
	PermissionNodePage       = "page"
	PermissionNodePermission = "permission"
)

// PermissionVO 权限项（扁平目录，保持既有角色授权、保存与校验按权限码工作的兼容性）。
type PermissionVO struct {
	Code        string `json:"code"`
	Module      string `json:"module"`
	ModuleName  string `json:"moduleName"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SortNo      int    `json:"sortNo"`
}

// PermissionNodeVO 权限目录树节点。
// 只有叶子节点（nodeType=permission）绑定 permissionCode；上层节点为端 / 页面层级分组，
// 其勾选状态由后代权限码聚合而来（全选 / 半选 / 未选）。
type PermissionNodeVO struct {
	Key            string             `json:"key"`
	Label          string             `json:"label"`
	NodeType       string             `json:"nodeType"`
	Scope          string             `json:"scope"`
	Path           string             `json:"path,omitempty"`
	Description    string             `json:"description,omitempty"`
	PermissionCode string             `json:"permissionCode,omitempty"`
	Children       []PermissionNodeVO `json:"children,omitempty"`
}

type RoleVO struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// BaseRole 基础角色：内置角色为自身；自定义角色选择 LABOR / AREA_MANAGER / MANAGER
	BaseRole      string   `json:"baseRole"`
	BaseRoleLabel string   `json:"baseRoleLabel"`
	Builtin       bool     `json:"builtin"`
	Enabled       bool     `json:"enabled"`
	SortNo        int      `json:"sortNo"`
	Permissions   []string `json:"permissions"`
}

// RoleBaseLabel 基础角色展示名（与 AdminRoleLabel 相同口径）。
func RoleBaseLabel(baseRole string) string {
	if baseRole == "" {
		return ""
	}
	return AdminRoleLabel(Role(baseRole))
}

type PermissionConfigVO struct {
	// Permissions 扁平权限项（兼容既有按权限码配置 / 校验的调用方）
	Permissions []PermissionVO `json:"permissions"`
	// Tree 权限目录树：按移动端 / 管理端划分，按页面层级逐级组织父子节点
	Tree  []PermissionNodeVO `json:"tree"`
	Roles []RoleVO           `json:"roles"`
}

// AccountAuthorizationVO 账号授权视图：角色自带权限 + 额外授权 = 生效权限。
type AccountAuthorizationVO struct {
	Account              AdminAccountVO `json:"account"`
	RolePermissions      []string       `json:"rolePermissions"`
	GrantedPermissions   []string       `json:"grantedPermissions"`
	EffectivePermissions []string       `json:"effectivePermissions"`
}

/* ------------------------------- 流程节点 -------------------------------- */

type ProcessNodeVO struct {
	ID                 int64      `json:"id"`
	NodeKey            string     `json:"nodeKey"`
	Name               string     `json:"name"`
	NodeType           string     `json:"nodeType"`
	NodeTypeLabel      string     `json:"nodeTypeLabel"`
	BeforeStatus       string     `json:"beforeStatus"`
	BeforeStatusLabel  string     `json:"beforeStatusLabel"`
	ApproveStatus      string     `json:"approveStatus"`
	ApproveStatusLabel string     `json:"approveStatusLabel"`
	RejectStatus       string     `json:"rejectStatus"`
	RejectStatusLabel  string     `json:"rejectStatusLabel"`
	RoleCode           string     `json:"roleCode"`
	RoleLabel          string     `json:"roleLabel"`
	Description        string     `json:"description"`
	Enabled            bool       `json:"enabled"`
	Builtin            bool       `json:"builtin"`
	SortNo             int        `json:"sortNo"`
	CreatedAt          *Timestamp `json:"createdAt,omitempty"`
	UpdatedAt          *Timestamp `json:"updatedAt,omitempty"`
}

/* -------------------------------- 地图管理 -------------------------------- */

type AdminMapConfigVO struct {
	SystemCode             string           `json:"systemCode"`
	ProjectID              string           `json:"projectId"`
	VersionID              int64            `json:"versionId"`
	APIBase                string           `json:"apiBase"`
	CacheSeconds           int64            `json:"cacheSeconds"`
	FailureCooldownSeconds int64            `json:"failureCooldownSeconds"`
	TotalVersions          int64            `json:"totalVersions"`
	Current                *MapSnapshotVO   `json:"current,omitempty"`
	LastSync               *MapSyncRecordVO `json:"lastSync,omitempty"`
}

type AdminMapVersionVO struct {
	ID              int64      `json:"id"`
	SystemCode      string     `json:"systemCode"`
	ProjectID       string     `json:"projectId"`
	VersionID       int64      `json:"versionId"`
	VersionName     *string    `json:"versionName,omitempty"`
	VersionDesc     *string    `json:"versionDesc,omitempty"`
	SourceUpdatedAt *Timestamp `json:"sourceUpdatedAt,omitempty"`
	FetchedAt       *Timestamp `json:"fetchedAt,omitempty"`
	ViewWidth       int        `json:"viewWidth"`
	ViewHeight      int        `json:"viewHeight"`
	PolygonCount    int        `json:"polygonCount"`
	LineCount       int        `json:"lineCount"`
	PointCount      int        `json:"pointCount"`
	RoadCount       int        `json:"roadCount"`
	Current         bool       `json:"current"`
	PictureName     *string    `json:"pictureName,omitempty"`
	PictureBytes    *int       `json:"pictureBytes,omitempty"`
}

type MapSyncRecordVO struct {
	ID           int64      `json:"id"`
	SystemCode   string     `json:"systemCode"`
	Status       string     `json:"status"`
	StatusLabel  string     `json:"statusLabel"`
	VersionID    *int64     `json:"versionId,omitempty"`
	VersionName  *string    `json:"versionName,omitempty"`
	SnapshotID   *int64     `json:"snapshotId,omitempty"`
	OperatorName string     `json:"operatorName"`
	Message      string     `json:"message"`
	DurationMs   int        `json:"durationMs"`
	StartedAt    Timestamp  `json:"startedAt"`
	FinishedAt   *Timestamp `json:"finishedAt,omitempty"`
}

type AdminMapSyncResultVO struct {
	Snapshot *MapSnapshotVO  `json:"snapshot,omitempty"`
	Record   MapSyncRecordVO `json:"record"`
}

/* --------------------------- 地图道路划片区管理 --------------------------- */

// DistrictRoadVO 片区内的一条道路（名称取 road 表当前名称，缺失时由前端回退 featureId）。
type DistrictRoadVO struct {
	FeatureID string `json:"featureId"`
	Name      string `json:"name"`
	Area      string `json:"area"`
}

// DistrictAccountVO 片区绑定的片区经理账号摘要。
type DistrictAccountVO struct {
	ID        int64  `json:"id"`
	Account   string `json:"account"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	RoleLabel string `json:"roleLabel"`
	BaseRole  string `json:"baseRole"`
	Enabled   bool   `json:"enabled"`
}

// RoadDistrictVO 道路片区（道路范围 + 绑定账号）。
type RoadDistrictVO struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	// RegionPoints 片区边界多边形（项目地图坐标）；用于地图更新后按最新道路重算道路范围，
	// 为空表示普通手工片区（仅按勾选道路维护范围）。
	RegionPoints [][2]float64        `json:"regionPoints,omitempty"`
	RoadIDs      []string            `json:"roadIds"`
	Roads        []DistrictRoadVO    `json:"roads"`
	AccountIDs   []int64             `json:"accountIds"`
	Accounts     []DistrictAccountVO `json:"accounts"`
	RoadCount    int                 `json:"roadCount"`
	AccountCount int                 `json:"accountCount"`
	CreatedAt    *Timestamp          `json:"createdAt,omitempty"`
	UpdatedAt    *Timestamp          `json:"updatedAt,omitempty"`
}

// DistrictRoadSplitSegmentVO 手动分段后生成的其中一段道路（名称与原道路一致）。
type DistrictRoadSplitSegmentVO struct {
	FeatureID string  `json:"featureId"`
	Name      string  `json:"name"`
	LengthM   float64 `json:"lengthM"`
	SegmentNo int     `json:"segmentNo"`
}

// DistrictRoadSplitVO 手动分段结果：原路段在点击位置被打断为两段。
type DistrictRoadSplitVO struct {
	ParentFeatureID string                       `json:"parentFeatureId"`
	Name            string                       `json:"name"`
	Segments        []DistrictRoadSplitSegmentVO `json:"segments"`
	// TakenFeatureID 划入当前片区的分段 id；KeptFeatureID 留在原片区（原片区无归属时保持未归属）的分段 id
	TakenFeatureID string `json:"takenFeatureId"`
	KeptFeatureID  string `json:"keptFeatureId"`
}

// DistrictRoadSplitResultVO 手动分段接口返回：分段结果 + 当前片区最新道路范围。
type DistrictRoadSplitResultVO struct {
	District *RoadDistrictVO      `json:"district"`
	Split    *DistrictRoadSplitVO `json:"split"`
}

/* ------------------------------- 图例管理 ------------------------------- */

// 图例类型：车辆图例（绑定车辆类型）/ 道路图例（绑定道路状态）。
const (
	LegendTypeVehicle = "VEHICLE"
	LegendTypeRoad    = "ROAD"
)

// 图例形状：与移动端 DeviceShapeGlyph / PDF 符号一致。
const (
	LegendShapeSquare   = "square"
	LegendShapeCircle   = "circle"
	LegendShapeDiamond  = "diamond"
	LegendShapeTriangle = "triangle"
	LegendShapeStar     = "star"
	LegendShapeTarget   = "target"
)

// 道路状态：与地图 RoadTone 一一对应。
const (
	RoadToneFull     = "FULL"
	RoadToneHalf     = "HALF"
	RoadToneFree     = "FREE"
	RoadToneConflict = "CONFLICT"
)

// 自定义形状编码：poly:<边数> 正多边形 / star:<角数> 星形，数量范围 3~12。
const (
	legendShapeCustomPolyPrefix = "poly:"
	legendShapeCustomStarPrefix = "star:"
	legendShapeMinCustomCount   = 3
	legendShapeMaxCustomCount   = 12
)

// LegendShapeOption 图例形状下拉项。
type LegendShapeOption struct {
	Value  string `json:"value"`
	Label  string `json:"label"`
	Custom bool   `json:"custom,omitempty"`
}

// LegendShapes 全部内置可选图例形状（顺序固定，前端下拉与 PDF 预览共用口径）。
func LegendShapes() []LegendShapeOption {
	return []LegendShapeOption{
		{Value: LegendShapeSquare, Label: "方形"},
		{Value: LegendShapeCircle, Label: "圆形"},
		{Value: LegendShapeDiamond, Label: "菱形"},
		{Value: LegendShapeTriangle, Label: "三角形"},
		{Value: LegendShapeStar, Label: "五角星"},
		{Value: LegendShapeTarget, Label: "圆环"},
	}
}

// ParseCustomLegendShape 解析自定义形状编码（poly:N / star:N），非法或超出 3~12 范围返回 false。
func ParseCustomLegendShape(value string) (kind string, count int, ok bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	var raw string
	switch {
	case strings.HasPrefix(value, legendShapeCustomPolyPrefix):
		kind = "poly"
		raw = strings.TrimPrefix(value, legendShapeCustomPolyPrefix)
	case strings.HasPrefix(value, legendShapeCustomStarPrefix):
		kind = "star"
		raw = strings.TrimPrefix(value, legendShapeCustomStarPrefix)
	default:
		return "", 0, false
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < legendShapeMinCustomCount || n > legendShapeMaxCustomCount || strconv.Itoa(n) != raw {
		return "", 0, false
	}
	return kind, n, true
}

var legendShapeCNCounts = [...]string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九", "十", "十一", "十二"}

// IsValidLegendType 判断图例类型是否合法。
func IsValidLegendType(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case LegendTypeVehicle, LegendTypeRoad:
		return true
	}
	return false
}

// IsValidLegendShape 判断图例形状是否合法（内置形状或 poly:N / star:N 自定义形状）。
func IsValidLegendShape(value string) bool {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case LegendShapeSquare, LegendShapeCircle, LegendShapeDiamond,
		LegendShapeTriangle, LegendShapeStar, LegendShapeTarget:
		return true
	}
	_, _, ok := ParseCustomLegendShape(normalized)
	return ok
}

// IsValidRoadTone 判断道路状态是否合法。
func IsValidRoadTone(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case RoadToneFull, RoadToneHalf, RoadToneFree, RoadToneConflict:
		return true
	}
	return false
}

// IsLegendVehicleType 判断车辆类型是否属于内置可绑定图例的车辆类型（不含历史遗留类型与自定义类型）。
func IsLegendVehicleType(value string) bool {
	value = strings.TrimSpace(value)
	for _, item := range VehicleTypes {
		if item == value {
			return true
		}
	}
	return false
}

// IsValidLegendVehicleType 判断图例可绑定的车辆类型名称是否合法：
// 内置类型或自定义名称均可，要求 1~20 字且不含控制字符。
func IsValidLegendVehicleType(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	count := 0
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
		count++
	}
	return count <= 20
}

func LegendTypeLabel(value string) string {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case LegendTypeVehicle:
		return "车辆图例"
	case LegendTypeRoad:
		return "道路图例"
	}
	return value
}

func LegendShapeLabel(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	if kind, count, ok := ParseCustomLegendShape(normalized); ok {
		label := legendShapeCNCounts[count]
		if kind == "poly" {
			if count == 3 {
				return "三角形"
			}
			return label + "边形"
		}
		return label + "角星"
	}
	switch normalized {
	case LegendShapeSquare:
		return "方形"
	case LegendShapeCircle:
		return "圆形"
	case LegendShapeDiamond:
		return "菱形"
	case LegendShapeTriangle:
		return "三角形"
	case LegendShapeStar:
		return "五角星"
	case LegendShapeTarget:
		return "圆环"
	}
	return value
}

func RoadToneLabel(value string) string {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case RoadToneFull:
		return "全幅"
	case RoadToneHalf:
		return "半幅"
	case RoadToneFree:
		return "不占道"
	case RoadToneConflict:
		return "占道冲突"
	}
	return value
}

// MapLegendVO 图例配置（管理台列表与移动端字典共用）。
type MapLegendVO struct {
	ID              int64  `json:"id"`
	LegendType      string `json:"legendType"`
	LegendTypeLabel string `json:"legendTypeLabel"`
	Name            string `json:"name"`
	Color           string `json:"color"`
	Shape           string `json:"shape"`
	ShapeLabel      string `json:"shapeLabel"`
	// VehicleType 车辆图例绑定的车辆类型（道路图例为空串）。
	VehicleType string `json:"vehicleType"`
	// RoadTone 道路图例绑定的道路状态（车辆图例为空串）。
	RoadTone      string     `json:"roadTone"`
	RoadToneLabel string     `json:"roadToneLabel"`
	Description   string     `json:"description"`
	SortNo        int        `json:"sortNo"`
	Enabled       bool       `json:"enabled"`
	CreatedAt     *Timestamp `json:"createdAt,omitempty"`
	UpdatedAt     *Timestamp `json:"updatedAt,omitempty"`
}

// MapLegendOptionsVO 图例管理可选项目录：内置项 + 现有图例中已配置过的自定义项。
type MapLegendOptionsVO struct {
	VehicleTypes []string            `json:"vehicleTypes"`
	Shapes       []LegendShapeOption `json:"shapes"`
	Colors       []string            `json:"colors"`
}
