package core

import (
	"strings"
	"time"
)

/* --------------------------------- 枚举 --------------------------------- */

type Role string

const (
	RoleLabor Role = "LABOR"
	// RoleAreaManager 片区经理：只负责第一级审批，通过后转场保部
	RoleAreaManager Role = "AREA_MANAGER"
	RoleManager     Role = "MANAGER"
	// RoleSuperAdmin 管理台专属超级管理员：只能从管理台登录页登录，
	// 仅可访问 /api/admin/* 管理台接口，不参与任何占道申请 / 审批业务。
	RoleSuperAdmin Role = "SUPER_ADMIN"
)

func (r Role) Label() string {
	switch r {
	case RoleLabor:
		return "劳务分包"
	case RoleAreaManager:
		// 片区经理在业务上归属项目管理人员，界面上不单列一个角色；
		// 系统内部仍用 AREA_MANAGER 区分「先批哪一级」。
		return "项目管理人员"
	case RoleManager:
		return "项目管理人员"
	case RoleSuperAdmin:
		return "超级管理员"
	}
	return string(r)
}

// AppStatus 申请单状态机（只有五种状态，不再有「已完成」之类的派生状态）：
// DRAFT -> PENDING（待片区经理）-> SITE_PENDING（待场保部）-> APPROVED（终态）；
// PENDING -> DRAFT（撤回）；PENDING / SITE_PENDING / APPROVED -> REJECTED（驳回 / 取消占道）。
// REJECTED 是终态：再申请走「一键新建」生成一张新单，驳回单本身不再变状态（也保留了驳回留痕）。
// 占道时段结束后单据**仍停在 APPROVED**，是否过时看时段，不看状态。
type AppStatus string

const (
	StatusDraft       AppStatus = "DRAFT"
	StatusPending     AppStatus = "PENDING"
	StatusSitePending AppStatus = "SITE_PENDING"
	StatusApproved    AppStatus = "APPROVED"
	StatusRejected    AppStatus = "REJECTED"
)

func (s AppStatus) Label() string {
	switch s {
	case StatusDraft:
		return "草稿"
	case StatusPending:
		// 已提交，等片区经理审批
		return "待审批"
	case StatusSitePending:
		// 片区经理已通过，等场保部终审
		return "预审批"
	case StatusApproved:
		// 场保部已通过，最终结论
		return "已审批"
	case StatusRejected:
		return "已驳回"
	}
	return string(s)
}

func (s AppStatus) IsOpen() bool {
	return s == StatusPending || s == StatusSitePending || s == StatusApproved
}

// AppStatuses 全部合法状态，也是列表「全部」Tab 的默认白名单：
// 保证「全部」= 五个状态之和，库中即便混入历史脏值也不会被统计进来。
func AppStatuses() []AppStatus {
	return []AppStatus{StatusDraft, StatusPending, StatusSitePending, StatusApproved, StatusRejected}
}

type OccupyType string

const (
	OccupyFull OccupyType = "FULL"
	OccupyHalf OccupyType = "HALF"
)

func (o OccupyType) Label() string {
	switch o {
	case OccupyFull:
		return "全占"
	case OccupyHalf:
		return "半占"
	}
	return string(o)
}

func OccupyTypes() []OccupyType { return []OccupyType{OccupyFull, OccupyHalf} }

type RangeMode string

const (
	RangeAll    RangeMode = "ALL"
	RangeCustom RangeMode = "CUSTOM"
)

type OccupySource string

const (
	SourceLabor   OccupySource = "LABOR"
	SourceManager OccupySource = "MANAGER"
)

func (s OccupySource) Label() string {
	switch s {
	case SourceLabor:
		return "劳务提交"
	case SourceManager:
		return "管理员录入"
	}
	return string(s)
}

type ComplaintStatus string

const (
	ComplaintSubmitted ComplaintStatus = "SUBMITTED"
	ComplaintReplied   ComplaintStatus = "REPLIED"
)

func (c ComplaintStatus) Label() string {
	switch c {
	case ComplaintSubmitted:
		return "待回复"
	case ComplaintReplied:
		return "已回复"
	}
	return string(c)
}

func ComplaintStatuses() []ComplaintStatus {
	return []ComplaintStatus{ComplaintSubmitted, ComplaintReplied}
}

type ApprovalAction string

const (
	ActionApprove          ApprovalAction = "APPROVE"
	ActionReject           ApprovalAction = "REJECT"
	ActionApproveAfterEdit ApprovalAction = "APPROVE_AFTER_EDIT"
	ActionCancel           ApprovalAction = "CANCEL"
)

func (a ApprovalAction) Label() string {
	switch a {
	case ActionApprove:
		return "通过"
	case ActionReject:
		return "驳回"
	case ActionApproveAfterEdit:
		return "修改后通过"
	case ActionCancel:
		return "取消占道"
	}
	return string(a)
}

/* --------------------------------- 实体 --------------------------------- */

type User struct {
	ID int64
	// ProjectCode 账号归属项目（默认项目为 chuneng2）；账号只能在归属项目内使用。
	ProjectCode  string
	Account      string
	PasswordHash string
	Name         string
	Unit         string
	// UnitShort 单位四字别名（sys_user 维护，作为单位别名的权威来源，不覆盖 Unit 全称）
	UnitShort string
	Phone     string
	Title     string
	Role      Role
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Road struct {
	FeatureID      string
	Name           string
	Area           string
	RoadType       string
	PointsJSON     string
	LengthM        float64
	WidthM         float64
	AllowHalf      bool
	SortNo         int
	SourceGeometry string
	// BuildingName 兜底路名（原「场内道路 N」）绑定的建筑，未绑定为空
	BuildingName string
	// NameSource 路名来源：source=源系统注记 / building=按最近建筑生成 / fallback=未绑定，保留兜底名
	NameSource string
	// ParentFeatureID 分段道路所属原始道路的 feature_id；空表示原始道路（非分段）。
	ParentFeatureID string
	// SegmentNo 分段序号（从 1 开始，按原道路走向）；0 表示原始道路。
	SegmentNo int
}

type Application struct {
	ID            int64
	Code          string
	OwnerID       int64
	ApplicantUnit string
	UnitShort     string
	Contact       string
	Phone         string
	Reason        string
	Purpose       string
	// DistrictID 占道区域（road_district.id）；nil 表示历史单据或未选择区域。
	DistrictID *int64
	ApplyDate  Date
	// ApplyEndDate 为跨日时段的结束日期；为空表示当日单据，按 ApplyDate + EndTime 计算。
	ApplyEndDate  *Date
	StartTime     string
	EndTime       string
	DefaultOccupy OccupyType
	Status        AppStatus
	Source        OccupySource

	Remark      *string
	SubmittedAt *Timestamp
	// 片区经理审批（第一级）
	AreaApproverID   *int64
	AreaApproverName *string
	AreaApproverDept *string
	AreaApprovedAt   *Timestamp
	AreaOpinion      *string
	AreaAction       *ApprovalAction
	// 场保部审批（第二级）
	ApproverID      *int64
	ApproverName    *string
	ApproverDept    *string
	ApprovedAt      *Timestamp
	ApprovalOpinion *string
	ApprovalAction  *ApprovalAction
	AdjustNote      *string
	CreatedAt       Timestamp
	UpdatedAt       Timestamp

	Segments []ApplicationSegment
	Vehicles []ApplicationVehicle
	Safety   []ApplicationSafety
	History  []ApplicationHistory
}

type ApplicationSegment struct {
	ID            int64
	ApplicationID int64
	FeatureID     string
	RangeMode     RangeMode
	StartM        int
	EndM          int
	OccupyType    OccupyType
	SortNo        int
}

type ApplicationVehicle struct {
	ID            int64
	ApplicationID int64
	// SegmentID 指向本单的路段；为空表示旧的申请级车辆（不分路段、无独立时段）。
	SegmentID   *int64
	VehicleType string
	Quantity    int
	// StartTime/EndTime 为这辆车自己的占道时段，为空时沿用申请级时段。
	StartTime  *string
	EndTime    *string
	OccupyType *OccupyType
	// AtM 是车辆在地图上的点位（沿路段里程，米）。
	AtM  *int
	Note *string
	// FeatureID 只在写入前用来解析 segment_id，不落库。
	FeatureID string
	SortNo    int
}

type ApplicationSafety struct {
	ID            int64
	ApplicationID int64
	Measure       string
	SortNo        int
}

type ApplicationHistory struct {
	ID            int64
	ApplicationID int64
	Action        string
	OperatorID    *int64
	OperatorName  string
	OccurredAt    time.Time
	ChangesJSON   *string
}

type Complaint struct {
	ID              int64
	ApplicationID   int64
	AppCode         string
	OwnerID         int64
	ApplicantUnit   string
	Contact         string
	Phone           string
	RoadText        string
	OccupyDate      Date
	StartTime       string
	EndTime         string
	Reason          string
	Status          ComplaintStatus
	CreatedAt       time.Time
	ReplyOperatorID *int64
	ReplyOperator   *string
	ReplyDept       *string
	ReplyAt         *Timestamp
	ReplyOpinion    *string

	Photos []ComplaintPhoto
}

type ComplaintPhoto struct {
	ID          int64
	ComplaintID int64
	PhotoURL    string
	SortNo      int
}

/* --------------------------------- 辅助 --------------------------------- */

func (a *Application) ClearSegments() { a.Segments = make([]ApplicationSegment, 0) }
func (a *Application) ClearVehicles() { a.Vehicles = make([]ApplicationVehicle, 0) }
func (a *Application) ClearSafety()   { a.Safety = make([]ApplicationSafety, 0) }

func (a *Application) AddHistory(entry ApplicationHistory) {
	a.History = append(a.History, entry)
}

// TypeOn 返回该单据在指定道路上的占道类型，未占用返回 false。
func (a *Application) TypeOn(featureID string) (OccupyType, bool) {
	for _, seg := range a.Segments {
		if seg.FeatureID == featureID {
			return seg.OccupyType, true
		}
	}
	return "", false
}

// Principal 登录用户上下文。
type Principal struct {
	ID          int64
	ProjectCode string
	Account     string
	Name        string
	Unit        string
	UnitShort   string
	Phone       string
	Title       string
	Role        Role
}

func (p *Principal) IsManager() bool { return p != nil && p.Role == RoleManager }

// IsSuperAdmin 管理台专属超级管理员（仅管理台登录页可登录，仅可访问管理台接口）
func (p *Principal) IsSuperAdmin() bool { return p != nil && p.Role == RoleSuperAdmin }

// IsAreaManager 片区经理：负责第一级审批（PENDING -> SITE_PENDING）
func (p *Principal) IsAreaManager() bool { return p != nil && p.Role == RoleAreaManager }

// IsApprover 可以参与审批的角色（片区经理 / 场保部管理员），
// 与「劳务分包」相对；数据可见范围、详情访问都按它放行。
func (p *Principal) IsApprover() bool { return p.IsManager() || p.IsAreaManager() }

// GeneralSubcontractorUnit 「通用分包」账号的单位标识：这类劳务账号只可查看，
// 不允许撤回申请（与普通劳务分包区分）。
const GeneralSubcontractorUnit = "通用分包"

// IsGeneralSubcontractor 是否为「通用分包」劳务人员：按单位全称 / 四字别名 / 姓名任一命中判断，
// 角色必须是劳务分包（LABOR），审批角色即使单位同名也不受此限制。
func (p *Principal) IsGeneralSubcontractor() bool {
	if p == nil || p.Role != RoleLabor {
		return false
	}
	for _, value := range []string{p.Unit, p.UnitShort, p.Name} {
		if strings.Contains(strings.TrimSpace(value), GeneralSubcontractorUnit) {
			return true
		}
	}
	return false
}
