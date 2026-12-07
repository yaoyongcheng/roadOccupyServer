package core

// 出参结构与 Java 侧 vo/*.java 一一对应，字段顺序、命名、可空性保持一致：
// Jackson 配置了 default-property-inclusion=non_null，因此指针字段用 omitempty 表达「为 null 时不输出」。

type UserVO struct {
	ID        int64  `json:"id"`
	Account   string `json:"account"`
	Name      string `json:"name"`
	Unit      string `json:"unit"`
	Phone     string `json:"phone"`
	Title     string `json:"title"`
	Role      string `json:"role"`
	RoleLabel string `json:"roleLabel"`
}

type LoginVO struct {
	TokenType    string `json:"tokenType"`
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresIn    int64  `json:"expiresIn"`
	User         UserVO `json:"user"`
}

type SegmentVO struct {
	FeatureID     string  `json:"featureId"`
	RoadName      string  `json:"roadName"`
	Area          string  `json:"area"`
	RoadLengthM   float64 `json:"roadLengthM"`
	RangeMode     string  `json:"rangeMode"`
	StartM        int     `json:"startM"`
	EndM          int     `json:"endM"`
	OccupyType    string  `json:"occupyType"`
	OccupyText    string  `json:"occupyText"`
	ChainageText  string  `json:"chainageText"`
}

type VehicleVO struct {
	Type        string `json:"type"`
	Count       int    `json:"count"`
	Note        *string `json:"note,omitempty"`
	DisplayText string `json:"displayText"`
}

type HistoryChangeVO struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

type HistoryVO struct {
	Time     *Timestamp        `json:"time"`
	Operator string            `json:"operator"`
	Action   string            `json:"action"`
	Changes  []HistoryChangeVO `json:"changes"`
}

type ApprovalVO struct {
	ApproverID *int64   `json:"approverId,omitempty"`
	Approver   string   `json:"approver"`
	Dept       string   `json:"dept"`
	Time       *Timestamp `json:"time,omitempty"`
	Opinion    *string  `json:"opinion,omitempty"`
	Action     *string  `json:"action,omitempty"`
	ActionText string   `json:"actionText"`
	AdjustNote *string  `json:"adjustNote,omitempty"`
}

type ComplaintReplyVO struct {
	Operator string     `json:"operator"`
	Dept     string     `json:"dept"`
	Time     *Timestamp `json:"time,omitempty"`
	Opinion  *string    `json:"opinion,omitempty"`
}

type ComplaintVO struct {
	ID            int64              `json:"id"`
	ApplicationID int64              `json:"applicationId"`
	AppCode       string             `json:"appCode"`
	ApplicantUnit string             `json:"applicantUnit"`
	Contact       string             `json:"contact"`
	Phone         string             `json:"phone"`
	RoadText      string             `json:"roadText"`
	Date          Date               `json:"date"`
	StartTime     string             `json:"startTime"`
	EndTime       string             `json:"endTime"`
	Reason        string             `json:"reason"`
	Photos        []string           `json:"photos"`
	Status        string             `json:"status"`
	StatusLabel   string             `json:"statusLabel"`
	CreatedAt     *Timestamp         `json:"createdAt,omitempty"`
	Reply         *ComplaintReplyVO  `json:"reply,omitempty"`
}

type ConflictHitVO struct {
	OtherID        int64  `json:"otherId"`
	OtherCode      string `json:"otherCode"`
	FeatureID      string `json:"featureId"`
	RoadName       string `json:"roadName"`
	Severity       string `json:"severity"`
	SeverityLabel  string `json:"severityLabel"`
	OverlapMinutes int    `json:"overlapMinutes"`
	OtherUnit      string `json:"otherUnit"`
	OtherPurpose   string `json:"otherPurpose"`
	OtherTime      string `json:"otherTime"`
	OtherType      string `json:"otherType"`
	SelfTime       string `json:"selfTime"`
}

type ActionFlagsVO struct {
	CanWithdraw bool `json:"canWithdraw"`
	CanResubmit bool `json:"canResubmit"`
	CanContinue bool `json:"canContinue"`
	CanComplain bool `json:"canComplain"`
	CanApprove  bool `json:"canApprove"`
	CanEdit     bool `json:"canEdit"`
}

type ApplicationSummaryVO struct {
	ID               int64      `json:"id"`
	Code             string     `json:"code"`
	Status           string     `json:"status"`
	StatusLabel      string     `json:"statusLabel"`
	Source           string     `json:"source"`
	SourceLabel      string     `json:"sourceLabel"`
	OccupyType       string     `json:"occupyType"`
	OccupyText       string     `json:"occupyText"`
	RoadNames        string     `json:"roadNames"`
	ApplyDate        Date       `json:"applyDate"`
	StartTime        string     `json:"startTime"`
	EndTime          string     `json:"endTime"`
	SlotText         string     `json:"slotText"`
	ApplicantUnit    string     `json:"applicantUnit"`
	UnitShort        string     `json:"unitShort"`
	Contact          string     `json:"contact"`
	Phone            string     `json:"phone"`
	Purpose          string     `json:"purpose"`
	SubmittedAt      *Timestamp `json:"submittedAt,omitempty"`
	CreatedAt        *Timestamp `json:"createdAt,omitempty"`
	UpdatedAt        *Timestamp `json:"updatedAt,omitempty"`
	Conflict         bool       `json:"conflict"`
	ConflictSeverity *string    `json:"conflictSeverity,omitempty"`
}

type ApplicationDetailVO struct {
	ID                int64                `json:"id"`
	Code              string               `json:"code"`
	Status            string               `json:"status"`
	StatusLabel       string               `json:"statusLabel"`
	StatusSentence    string               `json:"statusSentence"`
	Source            string               `json:"source"`
	SourceLabel       string               `json:"sourceLabel"`
	OwnerID           int64                `json:"ownerId"`
	ApplicantUnit     string               `json:"applicantUnit"`
	UnitShort         string               `json:"unitShort"`
	Contact           string               `json:"contact"`
	Phone             string               `json:"phone"`
	Reason            string               `json:"reason"`
	Purpose           string               `json:"purpose"`
	ApplyDate         Date                 `json:"applyDate"`
	StartTime         string               `json:"startTime"`
	EndTime           string               `json:"endTime"`
	SlotText          string               `json:"slotText"`
	DefaultOccupy     string               `json:"defaultOccupy"`
	DefaultOccupyText string               `json:"defaultOccupyText"`
	Remark            *string              `json:"remark,omitempty"`
	SubmittedAt       *Timestamp           `json:"submittedAt,omitempty"`
	CreatedAt         *Timestamp           `json:"createdAt,omitempty"`
	UpdatedAt         *Timestamp           `json:"updatedAt,omitempty"`
	Segments          []SegmentVO          `json:"segments"`
	Vehicles          []VehicleVO          `json:"vehicles"`
	Safety            []string             `json:"safety"`
	History           []HistoryVO          `json:"history"`
	Complaints        []ComplaintVO        `json:"complaints"`
	Conflicts         []ConflictHitVO      `json:"conflicts"`
	Approval          *ApprovalVO          `json:"approval,omitempty"`
	Actions           ActionFlagsVO        `json:"actions"`
	Conflict          bool                 `json:"conflict"`
}

type WorkbenchSummaryVO struct {
	PendingCount     int64 `json:"pendingCount"`
	ConflictCount    int64 `json:"conflictCount"`
	ApprovedToday    int64 `json:"approvedToday"`
	ApprovedTomorrow int64 `json:"approvedTomorrow"`
}

type ConflictGroupVO struct {
	Key             string                `json:"key"`
	Date            Date                  `json:"date"`
	FeatureID       string                `json:"featureId"`
	RoadName        string                `json:"roadName"`
	Severity        string                `json:"severity"`
	SeverityLabel   string                `json:"severityLabel"`
	OverlapText     string                `json:"overlapText"`
	Applications    []ApplicationSummaryVO `json:"applications"`
}

type MeetingVO struct {
	Date          Date               `json:"date"`
	MeetingWindow string             `json:"meetingWindow"`
	PendingCount  int64              `json:"pendingCount"`
	ConflictCount int                `json:"conflictCount"`
	Groups        []ConflictGroupVO `json:"groups"`
}

type MeetingResultVO struct {
	Date          Date   `json:"date"`
	ApprovedCount int    `json:"approvedCount"`
	ConflictCount int    `json:"conflictCount"`
	Message       string `json:"message"`
}

type EnumOptionVO struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type MetaVO struct {
	Purposes               []string       `json:"purposes"`
	VehicleTypes           []string       `json:"vehicleTypes"`
	SafetyMeasures         []string       `json:"safetyMeasures"`
	RejectPresets          []string       `json:"rejectPresets"`
	OccupyTypes            []EnumOptionVO `json:"occupyTypes"`
	Statuses               []EnumOptionVO `json:"statuses"`
	ComplaintStatuses      []EnumOptionVO `json:"complaintStatuses"`
	MaxSegments            int            `json:"maxSegments"`
	MaxSubmitSegments      int            `json:"maxSubmitSegments"`
	MinSegmentMeters       int            `json:"minSegmentMeters"`
	MaxPhotos              int            `json:"maxPhotos"`
	ConflictOverlapMinutes int            `json:"conflictOverlapMinutes"`
	Deadline               string         `json:"deadline"`
}

/* -------------------------------- 地图 -------------------------------- */

type MapBaseVO struct {
	Kind    string `json:"kind"`
	ViewBox string `json:"viewBox"`
	Content string `json:"content"`
}

type MapGeometryVO struct {
	Kind    string  `json:"kind"`
	Points  any     `json:"points"`
	LengthM float64 `json:"lengthM"`
}

type MapPropsVO struct {
	Width     float64 `json:"width"`
	AllowHalf bool    `json:"allowHalf"`
}

type MapFeatureVO struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Name     string         `json:"name"`
	Area     string         `json:"area"`
	Geometry *MapGeometryVO `json:"geometry"`
	Props    *MapPropsVO    `json:"props"`
}

type MapLabelVO struct {
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

type MapSiteVO struct {
	Version     string         `json:"version"`
	Generator   string         `json:"generator"`
	ProjectName string         `json:"projectName"`
	UpdatedAt   *Timestamp     `json:"updatedAt,omitempty"`
	Base        *MapBaseVO     `json:"base"`
	Features    []MapFeatureVO `json:"features"`
	Labels      []MapLabelVO   `json:"labels"`
}

type MapSnapshotVO struct {
	ID              int64      `json:"id"`
	SystemCode      string     `json:"systemCode"`
	ProjectID       string     `json:"projectId"`
	VersionID       int64      `json:"versionId"`
	VersionName     *string    `json:"versionName,omitempty"`
	VersionDesc     *string    `json:"versionDesc,omitempty"`
	SourceUpdatedAt *Timestamp `json:"sourceUpdatedAt,omitempty"`
	FetchedAt       *Timestamp `json:"fetchedAt,omitempty"`
	ViewWidth       *int       `json:"viewWidth,omitempty"`
	ViewHeight      *int       `json:"viewHeight,omitempty"`
	PolygonCount    *int       `json:"polygonCount,omitempty"`
	LineCount       *int       `json:"lineCount,omitempty"`
	PointCount      *int       `json:"pointCount,omitempty"`
	RoadCount       *int       `json:"roadCount,omitempty"`
	PictureName     *string    `json:"pictureName,omitempty"`
	PictureBytes    *int       `json:"pictureBytes,omitempty"`
}

type RoadApplicationVO struct {
	ID            int64    `json:"id"`
	Code          string   `json:"code"`
	ApplicantUnit string   `json:"applicantUnit"`
	Contact       string   `json:"contact"`
	Phone         string   `json:"phone"`
	Purpose       string   `json:"purpose"`
	OccupyType    string   `json:"occupyType"`
	OccupyText    string   `json:"occupyText"`
	Time          string   `json:"time"`
	Vehicles      []string `json:"vehicles"`
	Status        string   `json:"status"`
	StatusLabel   string   `json:"statusLabel"`
	Conflict      bool     `json:"conflict"`
}

type RoadStateVO struct {
	FeatureID   string               `json:"featureId"`
	Name        string               `json:"name"`
	Area        string               `json:"area"`
	Tone        string               `json:"tone"`
	ToneLabel   string               `json:"toneLabel"`
	RoadLengthM float64              `json:"roadLengthM"`
	Applications []RoadApplicationVO `json:"applications"`
}

type OverviewSummaryVO struct {
	Total    int `json:"total"`
	Full     int `json:"full"`
	Half     int `json:"half"`
	Conflict int `json:"conflict"`
}

type OverviewVO struct {
	Date        Date              `json:"date"`
	StartTime   string            `json:"startTime"`
	EndTime     string            `json:"endTime"`
	PeriodLabel string            `json:"periodLabel"`
	PeriodText  string            `json:"periodText"`
	Summary     OverviewSummaryVO `json:"summary"`
	Roads       []RoadStateVO     `json:"roads"`
}

type CredentialVO struct {
	SystemCode    string     `json:"systemCode"`
	SystemName    string     `json:"systemName"`
	BaseURL       string     `json:"baseUrl"`
	AccountMasked string     `json:"accountMasked"`
	Configured    bool       `json:"configured"`
	Enabled       bool       `json:"enabled"`
	KeyVersion    int        `json:"keyVersion"`
	UpdatedAt     *Timestamp `json:"updatedAt,omitempty"`
	UpdatedBy     *string    `json:"updatedBy,omitempty"`
}

type CredentialSecretVO struct {
	SystemCode string     `json:"systemCode"`
	SystemName string     `json:"systemName"`
	BaseURL    string     `json:"baseUrl"`
	Account    string     `json:"account"`
	Password   string     `json:"password"`
	UpdatedAt  *Timestamp `json:"updatedAt,omitempty"`
}

/* -------------------------------- 分页 -------------------------------- */

type PageResult[T any] struct {
	Items      []T   `json:"items"`
	Page       int   `json:"page"`
	Size       int   `json:"size"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"totalPages"`
	HasNext    bool  `json:"hasNext"`
}

func NewPage[T any](items []T, page, size int, total int64) PageResult[T] {
	if items == nil {
		items = make([]T, 0)
	}
	totalPages := 0
	if size > 0 {
		totalPages = int((total + int64(size) - 1) / int64(size))
	}
	return PageResult[T]{
		Items:      items,
		Page:       page,
		Size:       size,
		Total:      total,
		TotalPages: totalPages,
		HasNext:    page+1 < totalPages,
	}
}
