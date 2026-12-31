package core

// 出参结构与 Java 侧 vo/*.java 一一对应，字段顺序、命名、可空性保持一致：
// Jackson 配置了 default-property-inclusion=non_null，因此指针字段用 omitempty 表达「为 null 时不输出」。

type UserVO struct {
	ID          int64  `json:"id"`
	ProjectCode string `json:"projectCode"`
	Account     string `json:"account"`
	Name        string `json:"name"`
	Unit        string `json:"unit"`
	UnitShort   string `json:"unitShort"`
	Phone       string `json:"phone"`
	Title       string `json:"title"`
	Role        string `json:"role"`
	RoleLabel   string `json:"roleLabel"`
}

type LoginVO struct {
	TokenType    string `json:"tokenType"`
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresIn    int64  `json:"expiresIn"`
	User         UserVO `json:"user"`
}

type SegmentVO struct {
	FeatureID    string  `json:"featureId"`
	RoadName     string  `json:"roadName"`
	Area         string  `json:"area"`
	RoadLengthM  float64 `json:"roadLengthM"`
	RangeMode    string  `json:"rangeMode"`
	StartM       int     `json:"startM"`
	EndM         int     `json:"endM"`
	OccupyType   string  `json:"occupyType"`
	OccupyText   string  `json:"occupyText"`
	ChainageText string  `json:"chainageText"`
}

type VehicleVO struct {
	Type string `json:"type"`
	// FeatureID 车辆所属路段；旧数据为空表示申请级车辆。
	FeatureID   string  `json:"featureId,omitempty"`
	Count       int     `json:"count"`
	Note        *string `json:"note,omitempty"`
	StartTime   string  `json:"startTime,omitempty"`
	EndTime     string  `json:"endTime,omitempty"`
	OccupyType  string  `json:"occupyType,omitempty"`
	OccupyText  string  `json:"occupyText,omitempty"`
	AtM         *int    `json:"atM,omitempty"`
	DisplayText string  `json:"displayText"`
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
	ApproverID *int64     `json:"approverId,omitempty"`
	Approver   string     `json:"approver"`
	Dept       string     `json:"dept"`
	Time       *Timestamp `json:"time,omitempty"`
	Opinion    *string    `json:"opinion,omitempty"`
	Action     *string    `json:"action,omitempty"`
	ActionText string     `json:"actionText"`
	AdjustNote *string    `json:"adjustNote,omitempty"`
}

type ComplaintReplyVO struct {
	Operator string     `json:"operator"`
	Dept     string     `json:"dept"`
	Time     *Timestamp `json:"time,omitempty"`
	Opinion  *string    `json:"opinion,omitempty"`
}

type ComplaintVO struct {
	ID            int64             `json:"id"`
	ApplicationID int64             `json:"applicationId"`
	AppCode       string            `json:"appCode"`
	ApplicantUnit string            `json:"applicantUnit"`
	Contact       string            `json:"contact"`
	Phone         string            `json:"phone"`
	RoadText      string            `json:"roadText"`
	Date          Date              `json:"date"`
	StartTime     string            `json:"startTime"`
	EndTime       string            `json:"endTime"`
	Reason        string            `json:"reason"`
	Photos        []string          `json:"photos"`
	Status        string            `json:"status"`
	StatusLabel   string            `json:"statusLabel"`
	CreatedAt     *Timestamp        `json:"createdAt,omitempty"`
	Reply         *ComplaintReplyVO `json:"reply,omitempty"`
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
	ID   int64  `json:"id"`
	Code string `json:"code"`
	// 归属账号：前端据此做二次归属校验（scope=MINE 时只展示与登录账号一致的单据）
	OwnerID       int64  `json:"ownerId"`
	Status        string `json:"status"`
	StatusLabel   string `json:"statusLabel"`
	Source        string `json:"source"`
	SourceLabel   string `json:"sourceLabel"`
	OccupyType    string `json:"occupyType"`
	OccupyText    string `json:"occupyText"`
	RoadNames     string `json:"roadNames"`
	ApplyDate     Date   `json:"applyDate"`
	ApplyEndDate  *Date  `json:"applyEndDate,omitempty"`
	StartTime     string `json:"startTime"`
	EndTime       string `json:"endTime"`
	SlotText      string `json:"slotText"`
	ApplicantUnit string `json:"applicantUnit"`
	UnitShort     string `json:"unitShort"`
	Contact       string `json:"contact"`
	Phone         string `json:"phone"`
	Purpose       string `json:"purpose"`
	// 列表卡片要按设计稿展示「申请原因 + 路段分组车辆行」，摘要一并带回这三项。
	// 明细字段与详情接口同构，避免列表为了这些内容再逐单请求详情（N+1）。
	Reason           string      `json:"reason"`
	Segments         []SegmentVO `json:"segments"`
	Vehicles         []VehicleVO `json:"vehicles"`
	SubmittedAt      *Timestamp  `json:"submittedAt,omitempty"`
	CreatedAt        *Timestamp  `json:"createdAt,omitempty"`
	UpdatedAt        *Timestamp  `json:"updatedAt,omitempty"`
	Conflict         bool        `json:"conflict"`
	ConflictSeverity *string     `json:"conflictSeverity,omitempty"`
}

type ApplicationDetailVO struct {
	ID             int64  `json:"id"`
	Code           string `json:"code"`
	Status         string `json:"status"`
	StatusLabel    string `json:"statusLabel"`
	StatusSentence string `json:"statusSentence"`
	Source         string `json:"source"`
	SourceLabel    string `json:"sourceLabel"`
	OwnerID        int64  `json:"ownerId"`
	ApplicantUnit  string `json:"applicantUnit"`
	UnitShort      string `json:"unitShort"`
	Contact        string `json:"contact"`
	Phone          string `json:"phone"`
	Reason         string `json:"reason"`
	// DistrictID 占道区域（road_district.id）：详情 / 审批详情在「申请原因」下方展示。
	DistrictID        *int64          `json:"districtId,omitempty"`
	Purpose           string          `json:"purpose"`
	ApplyDate         Date            `json:"applyDate"`
	ApplyEndDate      *Date           `json:"applyEndDate,omitempty"`
	StartTime         string          `json:"startTime"`
	EndTime           string          `json:"endTime"`
	SlotText          string          `json:"slotText"`
	DefaultOccupy     string          `json:"defaultOccupy"`
	DefaultOccupyText string          `json:"defaultOccupyText"`
	Remark            *string         `json:"remark,omitempty"`
	SubmittedAt       *Timestamp      `json:"submittedAt,omitempty"`
	CreatedAt         *Timestamp      `json:"createdAt,omitempty"`
	UpdatedAt         *Timestamp      `json:"updatedAt,omitempty"`
	Segments          []SegmentVO     `json:"segments"`
	Vehicles          []VehicleVO     `json:"vehicles"`
	Safety            []string        `json:"safety"`
	History           []HistoryVO     `json:"history"`
	Complaints        []ComplaintVO   `json:"complaints"`
	Conflicts         []ConflictHitVO `json:"conflicts"`
	AreaApproval      *ApprovalVO     `json:"areaApproval,omitempty"`
	Approval          *ApprovalVO     `json:"approval,omitempty"`
	Actions           ActionFlagsVO   `json:"actions"`
	Conflict          bool            `json:"conflict"`
}

type WorkbenchSummaryVO struct {
	PendingCount     int64 `json:"pendingCount"`
	ConflictCount    int64 `json:"conflictCount"`
	ApprovedToday    int64 `json:"approvedToday"`
	ApprovedTomorrow int64 `json:"approvedTomorrow"`
}

// ApplicationBatchVO 批量详情查询结果：成功项按请求顺序返回，逐项失败原因与单查接口一致。
// 与 ApproveBatchVO 同一套部分成功约定：某张单不存在 / 无权限只进 failed，不影响其它单据。
type ApplicationBatchVO struct {
	Items  []ApplicationDetailVO       `json:"items"`
	Failed []ApplicationBatchFailureVO `json:"failed"`
}

type ApplicationBatchFailureVO struct {
	ID      int64  `json:"id"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ConflictGroupVO struct {
	Key           string                 `json:"key"`
	Date          Date                   `json:"date"`
	FeatureID     string                 `json:"featureId"`
	RoadName      string                 `json:"roadName"`
	Severity      string                 `json:"severity"`
	SeverityLabel string                 `json:"severityLabel"`
	OverlapText   string                 `json:"overlapText"`
	Applications  []ApplicationSummaryVO `json:"applications"`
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
	// Legends 启用中的地图图例配置（车辆图例 + 道路图例，移动端读取后渲染图例与点位样式）。
	Legends []MapLegendVO `json:"legends"`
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
	// BuildingName 该路段绑定的建筑名（源系统自带路名的路段为空）
	BuildingName string `json:"buildingName,omitempty"`
	// NameSource 路名来源：source / building / fallback
	NameSource string `json:"nameSource,omitempty"`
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

// MapVersionVO 当前地图快照的轻量版本标识：移动端定时探测地图是否已更新。
type MapVersionVO struct {
	SnapshotID int64      `json:"snapshotId"`
	UpdatedAt  *Timestamp `json:"updatedAt,omitempty"`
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

// RoadStopVO 该单在这条路段上的一台车（型号 / 数量 / 里程 / 自己的时段 / 幅度）。
// 总图抽屉的卡片按「路段 + 车辆行」渲染，与申请列表、详情页同一套版式。
type RoadStopVO struct {
	Type       string `json:"type"`
	Count      int    `json:"count"`
	AtM        *int   `json:"atM,omitempty"`
	StartTime  string `json:"startTime"`
	EndTime    string `json:"endTime"`
	OccupyType string `json:"occupyType"`
}

type RoadApplicationVO struct {
	ID            int64  `json:"id"`
	Code          string `json:"code"`
	ApplicantUnit string `json:"applicantUnit"`
	// 单位四字别名（独立字段，展示与导出使用；applicantUnit 保留完整全称）
	UnitShort  string   `json:"unitShort"`
	Contact    string   `json:"contact"`
	Phone      string   `json:"phone"`
	Purpose    string   `json:"purpose"`
	Reason     string   `json:"reason"`
	OccupyType string   `json:"occupyType"`
	OccupyText string   `json:"occupyText"`
	Time       string   `json:"time"`
	Vehicles   []string `json:"vehicles"`
	// 单据自己的申请时段（周期起点 → 结束日）：前端不能再按钟点反推，
	// 老单据 ApplyDate 存的是占道当天、09:00 这类钟点会把日期算错一天。
	ApplyDate    Date  `json:"applyDate"`
	ApplyEndDate *Date `json:"applyEndDate,omitempty"`
	// 路段在这条路上的里程段与该路段上的车辆点位
	RangeMode   string       `json:"rangeMode"`
	StartM      int          `json:"startM"`
	EndM        int          `json:"endM"`
	Stops       []RoadStopVO `json:"stops"`
	Status      string       `json:"status"`
	StatusLabel string       `json:"statusLabel"`
	Conflict    bool         `json:"conflict"`
}

type RoadStateVO struct {
	FeatureID    string              `json:"featureId"`
	Name         string              `json:"name"`
	Area         string              `json:"area"`
	Tone         string              `json:"tone"`
	ToneLabel    string              `json:"toneLabel"`
	RoadLengthM  float64             `json:"roadLengthM"`
	Applications []RoadApplicationVO `json:"applications"`
}

// ApproveBatchVO 一键审批结果：批成功的张数 + 逐张失败原因（某张失败不影响其它）。
type ApproveBatchVO struct {
	Approved int                     `json:"approved"`
	Failed   []ApproveBatchFailureVO `json:"failed"`
}

type ApproveBatchFailureVO struct {
	ID      int64  `json:"id"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type OverviewSummaryVO struct {
	Total    int `json:"total"`
	Full     int `json:"full"`
	Half     int `json:"half"`
	Conflict int `json:"conflict"`
	// Pending / SitePending 是「待审批」的两段：Pending 还没到片区经理环节、
	// SitePending 已到片区经理环节。总图只画预审批与已审批的点位；
	// SitePending 是「一键审批」的待终审张数，Pending 仅随总图返回、不参与批量。
	Pending     int `json:"pending"`
	SitePending int `json:"sitePending"`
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

// OverviewBundleVO 占道总图首屏批量结果：一次请求返回总图 + 底图要素 + 字典。
// 三个字段分别与 /api/map/overview、/api/map/site、/api/meta 的 data 完全同构，
// 原有单接口保留不变，其它页面与旧调用方无需修改。
type OverviewBundleVO struct {
	Overview *OverviewVO `json:"overview"`
	Site     *MapSiteVO  `json:"site"`
	Meta     MetaVO      `json:"meta"`
}

// LivePointVO 实时地图上的一个占道点位：当前时刻正在占道（ACTIVE）
// 或 30 分钟内即将占道（UPCOMING）的一台车（无车辆时退化为一段占道路段）。
//
// 与总图的 RoadApplicationVO 区别在于这里是点位粒度：带 atM（沿路段里程），
// 前端据此在地图上画车辆点并贴气泡，所以不带联系方式等无关字段。
type LivePointVO struct {
	// Key 点位唯一键（单据 + 路段 + 序号），前端用作气泡与点位的关联 id
	Key         string `json:"key"`
	AppID       int64  `json:"appId"`
	Code        string `json:"code"`
	FeatureID   string `json:"featureId"`
	RoadName    string `json:"roadName"`
	AtM         int    `json:"atM"`
	VehicleType string `json:"vehicleType"`
	Quantity    int    `json:"quantity"`
	OccupyType  string `json:"occupyType"`
	StartTime   string `json:"startTime"`
	EndTime     string `json:"endTime"`
	// Phase 点位阶段：ACTIVE=此刻正在占道，UPCOMING=30 分钟内即将占道
	Phase         string    `json:"phase"`
	StartAt       Timestamp `json:"startAt"`
	EndAt         Timestamp `json:"endAt"`
	Date          Date      `json:"date"`
	EndDate       *Date     `json:"endDate,omitempty"`
	ApplicantUnit string    `json:"applicantUnit"`
	UnitShort     string    `json:"unitShort"`
	Status        string    `json:"status"`
	StatusLabel   string    `json:"statusLabel"`
}

// LiveRoadVO 路段此刻的着色（full / half / free）。
type LiveRoadVO struct {
	FeatureID string `json:"featureId"`
	Name      string `json:"name"`
	Tone      string `json:"tone"`
}

// LiveMapVO 实时地图快照：服务器当前时刻 + 正在占道 / 即将占道的点位 + 路段着色。
// 路段着色与 fullCount/halfCount/roadCount 只统计 ACTIVE 点位，UPCOMING 不改变道路状态。
type LiveMapVO struct {
	Now       Timestamp     `json:"now"`
	Date      Date          `json:"date"`
	Points    []LivePointVO `json:"points"`
	Roads     []LiveRoadVO  `json:"roads"`
	FullCount int           `json:"fullCount"`
	HalfCount int           `json:"halfCount"`
	RoadCount int           `json:"roadCount"`
	// MapUpdatedAt 当前地图快照的同步时间（与 /api/map/site 的 updatedAt 同值）。
	// 实时地图前端据此判断管理台是否重新同步过地图，变了就自动重拉底图与道路要素，不用整页刷新。
	MapUpdatedAt *Timestamp `json:"mapUpdatedAt,omitempty"`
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

// ReasonHistoryVO 当前用户最近使用的申请原因（最新在前，最多 5 条）。
type ReasonHistoryVO struct {
	Items []string `json:"items"`
}

// ApplicationFieldHistoryVO 当前用户申请表单历史填写记录（最新在前），
// 字段名对应表单里的申请单位（四字展示名 / 全称）、联系人、联系电话。
type ApplicationFieldHistoryVO struct {
	UnitShorts     []string `json:"unitShorts"`
	ApplicantUnits []string `json:"applicantUnits"`
	Contacts       []string `json:"contacts"`
	Phones         []string `json:"phones"`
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

// MapDistrictVO 移动端占道区域选项：片区名称 / 颜色 / 道路范围。
// 一个区域可包含多条道路，交界道路允许同时出现在多个区域中。
type MapDistrictVO struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Color     string   `json:"color"`
	RoadIDs   []string `json:"roadIds"`
	RoadCount int      `json:"roadCount"`
}
