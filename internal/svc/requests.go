package svc

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"roadoccupy.local/server/internal/core"
)

/* -------------------------------- 请求体 -------------------------------- */

type SegmentRequest struct {
	FeatureID  string   `json:"featureId"`
	RangeMode  string   `json:"rangeMode"`
	StartM     *FlexInt `json:"startM"`
	EndM       *FlexInt `json:"endM"`
	OccupyType string   `json:"occupyType"`
}

func (s SegmentRequest) StartValue() int {
	if s.StartM == nil {
		return 0
	}
	return int(*s.StartM)
}

func (s SegmentRequest) EndValue() int {
	if s.EndM == nil {
		return 0
	}
	return int(*s.EndM)
}

// VehicleRequest.Count 对应 Java 的 `int count = 1`：缺省按 1 处理。
//
// 设计稿把车辆挂在路段下（每车自带占道方式、时段、地图点位），因此这里多了
// featureId / startTime / endTime / occupyType / atM 五个可选字段；
// 全部缺省时等价于旧的「申请级车辆」。
type VehicleRequest struct {
	Type       string   `json:"type"`
	Count      *FlexInt `json:"count"`
	Note       *string  `json:"note"`
	FeatureID  string   `json:"featureId"`
	StartTime  string   `json:"startTime"`
	EndTime    string   `json:"endTime"`
	OccupyType string   `json:"occupyType"`
	AtM        *FlexInt `json:"atM"`
}

func (v VehicleRequest) AtValue() *int {
	if v.AtM == nil {
		return nil
	}
	value := int(*v.AtM)
	return &value
}

func (v VehicleRequest) CountValue() int {
	if v.Count == nil {
		return 1
	}
	if int(*v.Count) < 1 {
		return 1
	}
	return int(*v.Count)
}

type ApplicationSaveRequest struct {
	ApplicantUnit string           `json:"applicantUnit"`
	Contact       string           `json:"contact"`
	Phone         string           `json:"phone"`
	Reason        string           `json:"reason"`
	Purpose       string           `json:"purpose"`
	ApplyDate     string           `json:"applyDate"`
	// ApplyEndDate 跨日时段的结束日期；不传表示当日单据。
	ApplyEndDate string           `json:"applyEndDate"`
	StartTime     string           `json:"startTime"`
	EndTime       string           `json:"endTime"`
	DefaultOccupy string           `json:"defaultOccupy"`
	Segments      []SegmentRequest `json:"segments"`
	Vehicles      []VehicleRequest `json:"vehicles"`
	Safety        []string         `json:"safety"`
	Remark        *string          `json:"remark"`
	Submit        bool             `json:"submit"`
}

type ManagerEditApproveRequest struct {
	ApplicationSaveRequest
	AdjustNote string `json:"adjustNote"`
}

// ManagerEditRequest 场保部「编辑本单」。
//
// Scope 为空 = 详情页的完整编辑（时段、类型、车辆都能改）；
// Scope=MAP = 从占道总图气泡进来的改单，只允许改占道位置、申请原因、安全措施，
// 其余字段一律按库中原值落库，状态不变（见 ApplicationService.ManagerEdit）。
type ManagerEditRequest struct {
	ApplicationSaveRequest
	Scope string `json:"scope"`
}

// EditScopeMap 总图改单的作用域标识。
const EditScopeMap = "MAP"

// ApproveBatchRequest 一键审批：按日期 + 时段把待审批单据一次批完。
type ApproveBatchRequest struct {
	Date      string `json:"date"`
	StartTime string `json:"startTime"`
	EndTime   string `json:"endTime"`
	Opinion   string `json:"opinion"`
}

type ApprovalRequest struct {
	Opinion string `json:"opinion"`
}

type RejectRequest struct {
	Opinion string `json:"opinion"`
}

type ComplaintCreateRequest struct {
	Reason string   `json:"reason"`
	Photos []string `json:"photos"`
}

type ComplaintReplyRequest struct {
	Opinion string `json:"opinion"`
}

type LoginRequest struct {
	Account  string `json:"account"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refreshToken"`
}

type ProfileUpdateRequest struct {
	Name  string `json:"name"`
	Unit  string `json:"unit"`
	Phone string `json:"phone"`
}

type ResolveConflictRequest struct {
	ApplicationIDs []FlexInt64 `json:"applicationIds"`
}

type MeetingConfirmRequest struct {
	Force bool `json:"force"`
}

type CredentialSaveRequest struct {
	SystemName string `json:"systemName"`
	BaseURL    string `json:"baseUrl"`
	Account    string `json:"account"`
	Password   string `json:"password"`
	Enabled    *bool  `json:"enabled"`
}

// SegmentRequest 的 startM/endM 用指针表达「未传」，对应 Java 的 @NotNull；
// FlexInt 兼容 JSON 数字与数字字符串（Jackson 默认允许这种宽松转换）。
type FlexInt = core.FlexInt
type FlexInt64 = core.FlexInt64

/* -------------------------------- 校验 -------------------------------- */

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

var (
	phonePattern    = regexp.MustCompile(`^[0-9+\-]{6,20}$`)
	startTimePattern = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	endTimePattern   = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$|^24:00$`)
	urlPattern       = regexp.MustCompile(`^https?://.+`)
)

func charLen(value string) int { return utf8.RuneCountInString(value) }

func isBlank(value string) bool { return strings.TrimSpace(value) == "" }

func validationError(errors []FieldError) *core.ApiError {
	details := make([]any, 0, len(errors))
	for _, item := range errors {
		details = append(details, item)
	}
	return core.NewErrorDetails(core.CodeValidationError, "参数校验失败", details)
}

func addNotBlank(into *[]FieldError, field, value, message string) {
	if isBlank(value) {
		*into = append(*into, FieldError{Field: field, Message: message})
	}
}

func addMax(into *[]FieldError, field, value string, max int, message string) {
	if charLen(value) > max {
		*into = append(*into, FieldError{Field: field, Message: message})
	}
}

// ValidateApplicationSave 对应 @Valid ApplicationSaveRequest 的 Bean Validation。
func ValidateApplicationSave(req *ApplicationSaveRequest) []FieldError {
	errors := make([]FieldError, 0, 8)
	addNotBlank(&errors, "applicantUnit", req.ApplicantUnit, "请填写申请单位")
	addMax(&errors, "applicantUnit", req.ApplicantUnit, 128, "申请单位不能超过 128 字")
	addNotBlank(&errors, "contact", req.Contact, "请填写联系人")
	addMax(&errors, "contact", req.Contact, 64, "联系人不能超过 64 字")
	addNotBlank(&errors, "phone", req.Phone, "请填写联系电话")
	if !isBlank(req.Phone) && !phonePattern.MatchString(req.Phone) {
		errors = append(errors, FieldError{Field: "phone", Message: "联系电话格式不正确"})
	}
	addNotBlank(&errors, "reason", req.Reason, "请填写申请原因 / 作业内容")
	addMax(&errors, "reason", req.Reason, 500, "作业内容不能超过 500 字")
	addNotBlank(&errors, "purpose", req.Purpose, "请选择用途")
	if isBlank(req.ApplyDate) {
		errors = append(errors, FieldError{Field: "applyDate", Message: "请选择申请日期"})
	}
	addNotBlank(&errors, "startTime", req.StartTime, "请选择开始时间")
	if !isBlank(req.StartTime) && !startTimePattern.MatchString(req.StartTime) {
		errors = append(errors, FieldError{Field: "startTime", Message: "开始时间格式应为 HH:mm"})
	}
	addNotBlank(&errors, "endTime", req.EndTime, "请选择结束时间")
	if !isBlank(req.EndTime) && !endTimePattern.MatchString(req.EndTime) {
		errors = append(errors, FieldError{Field: "endTime", Message: "结束时间格式应为 HH:mm 或 24:00"})
	}
	addNotBlank(&errors, "defaultOccupy", req.DefaultOccupy, "请选择占道类型")

	if len(req.Segments) == 0 {
		errors = append(errors, FieldError{Field: "segments", Message: "请至少选择一段道路"})
	}
	for index, segment := range req.Segments {
		prefix := "segments[" + itoa(index) + "]."
		addNotBlank(&errors, prefix+"featureId", segment.FeatureID, "请选择占道道路")
		if segment.StartM == nil {
			errors = append(errors, FieldError{Field: prefix + "startM", Message: "请填写起始里程"})
		} else if int(*segment.StartM) < 0 {
			errors = append(errors, FieldError{Field: prefix + "startM", Message: "起始里程不能为负"})
		}
		if segment.EndM == nil {
			errors = append(errors, FieldError{Field: prefix + "endM", Message: "请填写结束里程"})
		} else if int(*segment.EndM) < 0 {
			errors = append(errors, FieldError{Field: prefix + "endM", Message: "结束里程不能为负"})
		}
		addNotBlank(&errors, prefix+"occupyType", segment.OccupyType, "请选择占道类型")
	}
	for index, vehicle := range req.Vehicles {
		prefix := "vehicles[" + itoa(index) + "]."
		if vehicle.Count != nil && int(*vehicle.Count) < 1 {
			errors = append(errors, FieldError{Field: prefix + "count", Message: "车辆数量至少为 1"})
		}
		if vehicle.Note != nil && charLen(*vehicle.Note) > 64 {
			errors = append(errors, FieldError{Field: prefix + "note", Message: "车辆名称不能超过 64 字"})
		}
	}
	if req.Remark != nil && charLen(*req.Remark) > 500 {
		errors = append(errors, FieldError{Field: "remark", Message: "备注不能超过 500 字"})
	}
	return errors
}

func ValidateManagerEditApprove(req *ManagerEditApproveRequest) []FieldError {
	errors := ValidateApplicationSave(&req.ApplicationSaveRequest)
	if isBlank(req.AdjustNote) {
		errors = append(errors, FieldError{Field: "adjustNote", Message: "请填写调整说明，分包端会看到"})
	} else if charLen(req.AdjustNote) > 500 {
		errors = append(errors, FieldError{Field: "adjustNote", Message: "调整说明不能超过 500 字"})
	}
	return errors
}

func ValidateLogin(req *LoginRequest) []FieldError {
	errors := make([]FieldError, 0, 2)
	addNotBlank(&errors, "account", req.Account, "请输入账号")
	addMax(&errors, "account", req.Account, 64, "账号长度不能超过 64")
	addNotBlank(&errors, "password", req.Password, "请输入密码")
	addMax(&errors, "password", req.Password, 64, "密码长度不能超过 64")
	return errors
}

func ValidateRefresh(req *RefreshTokenRequest) []FieldError {
	errors := make([]FieldError, 0, 1)
	addNotBlank(&errors, "refreshToken", req.RefreshToken, "refreshToken 不能为空")
	return errors
}

func ValidateProfile(req *ProfileUpdateRequest) []FieldError {
	errors := make([]FieldError, 0, 4)
	addNotBlank(&errors, "name", req.Name, "请填写姓名")
	addMax(&errors, "name", req.Name, 64, "姓名不能超过 64 字")
	addNotBlank(&errors, "unit", req.Unit, "请填写所属单位")
	addMax(&errors, "unit", req.Unit, 128, "单位不能超过 128 字")
	addNotBlank(&errors, "phone", req.Phone, "请填写联系电话")
	if !isBlank(req.Phone) && !phonePattern.MatchString(req.Phone) {
		errors = append(errors, FieldError{Field: "phone", Message: "联系电话格式不正确"})
	}
	return errors
}

func ValidateComplaintCreate(req *ComplaintCreateRequest) []FieldError {
	errors := make([]FieldError, 0, 2)
	addNotBlank(&errors, "reason", req.Reason, "请填写投诉原因")
	addMax(&errors, "reason", req.Reason, 500, "投诉原因不能超过 500 字")
	if len(req.Photos) > 3 {
		errors = append(errors, FieldError{Field: "photos", Message: "最多 3 张照片"})
	}
	return errors
}

func ValidateComplaintReply(req *ComplaintReplyRequest) []FieldError {
	errors := make([]FieldError, 0, 2)
	addNotBlank(&errors, "opinion", req.Opinion, "请填写回复意见")
	addMax(&errors, "opinion", req.Opinion, 500, "回复意见不能超过 500 字")
	return errors
}

func ValidateReject(req *RejectRequest) []FieldError {
	errors := make([]FieldError, 0, 2)
	addNotBlank(&errors, "opinion", req.Opinion, "驳回必须填写意见")
	addMax(&errors, "opinion", req.Opinion, 500, "驳回意见不能超过 500 字")
	return errors
}

func ValidateApproval(req *ApprovalRequest) []FieldError {
	errors := make([]FieldError, 0, 1)
	if charLen(req.Opinion) > 500 {
		errors = append(errors, FieldError{Field: "opinion", Message: "审批意见不能超过 500 字"})
	}
	return errors
}

func ValidateResolveConflict(req *ResolveConflictRequest) []FieldError {
	errors := make([]FieldError, 0, 2)
	if len(req.ApplicationIDs) == 0 {
		errors = append(errors, FieldError{Field: "applicationIds", Message: "请选择需要处理的申请"})
	}
	if len(req.ApplicationIDs) > 20 {
		errors = append(errors, FieldError{Field: "applicationIds", Message: "一次最多处理 20 张申请"})
	}
	return errors
}

func ValidateCredentialSave(req *CredentialSaveRequest) []FieldError {
	errors := make([]FieldError, 0, 6)
	addNotBlank(&errors, "systemName", req.SystemName, "系统名称不能为空")
	addMax(&errors, "systemName", req.SystemName, 128, "系统名称不能超过 128 字")
	addNotBlank(&errors, "baseUrl", req.BaseURL, "系统地址不能为空")
	addMax(&errors, "baseUrl", req.BaseURL, 255, "系统地址不能超过 255 字")
	if !isBlank(req.BaseURL) && !urlPattern.MatchString(req.BaseURL) {
		errors = append(errors, FieldError{Field: "baseUrl", Message: "系统地址必须以 http:// 或 https:// 开头"})
	}
	addNotBlank(&errors, "account", req.Account, "账号不能为空")
	addMax(&errors, "account", req.Account, 128, "账号不能超过 128 字")
	addNotBlank(&errors, "password", req.Password, "密码不能为空")
	addMax(&errors, "password", req.Password, 256, "密码不能超过 256 字")
	return errors
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	buf := [8]byte{}
	pos := len(buf)
	for value > 0 {
		pos--
		buf[pos] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}
