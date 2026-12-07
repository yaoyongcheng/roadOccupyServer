package core

import "time"

/* --------------------------------- 枚举 --------------------------------- */

type Role string

const (
	RoleLabor   Role = "LABOR"
	RoleManager Role = "MANAGER"
)

func (r Role) Label() string {
	switch r {
	case RoleLabor:
		return "劳务分包"
	case RoleManager:
		return "项目管理人员"
	}
	return string(r)
}

// AppStatus 申请单状态机：
// DRAFT -> PENDING -> APPROVED -> EXPIRED；PENDING -> DRAFT（撤回）、PENDING -> REJECTED（驳回）；
// REJECTED -> PENDING（修改后重提）；APPROVED -> REJECTED（管理员取消占道）。
type AppStatus string

const (
	StatusDraft    AppStatus = "DRAFT"
	StatusPending  AppStatus = "PENDING"
	StatusApproved AppStatus = "APPROVED"
	StatusRejected AppStatus = "REJECTED"
	StatusExpired  AppStatus = "EXPIRED"
)

func (s AppStatus) Label() string {
	switch s {
	case StatusDraft:
		return "草稿"
	case StatusPending:
		return "待审批"
	case StatusApproved:
		return "已通过"
	case StatusRejected:
		return "已驳回"
	case StatusExpired:
		return "已完成"
	}
	return string(s)
}

func (s AppStatus) IsOpen() bool { return s == StatusPending || s == StatusApproved }

func AppStatuses() []AppStatus {
	return []AppStatus{StatusDraft, StatusPending, StatusApproved, StatusRejected, StatusExpired}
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
	ActionApprove         ApprovalAction = "APPROVE"
	ActionReject          ApprovalAction = "REJECT"
	ActionApproveAfterEdit ApprovalAction = "APPROVE_AFTER_EDIT"
	ActionCancel          ApprovalAction = "CANCEL"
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
	ID           int64
	Account      string
	PasswordHash string
	Name         string
	Unit         string
	Phone        string
	Title        string
	Role         Role
	Enabled      bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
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
	ApplyDate     Date
	StartTime     string
	EndTime       string
	DefaultOccupy OccupyType
	Status        AppStatus
	Source        OccupySource

	Remark          *string
	SubmittedAt     *Timestamp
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
	VehicleType   string
	Quantity      int
	Note          *string
	SortNo        int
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
	ID             int64
	ApplicationID  int64
	AppCode        string
	OwnerID        int64
	ApplicantUnit  string
	Contact        string
	Phone          string
	RoadText       string
	OccupyDate     Date
	StartTime      string
	EndTime        string
	Reason         string
	Status         ComplaintStatus
	CreatedAt      time.Time
	ReplyOperatorID *int64
	ReplyOperator  *string
	ReplyDept      *string
	ReplyAt        *Timestamp
	ReplyOpinion   *string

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
	ID      int64
	Account string
	Name    string
	Unit    string
	Phone   string
	Title   string
	Role    Role
}

func (p *Principal) IsManager() bool { return p != nil && p.Role == RoleManager }
