package core

// ErrorCode 对应 Java 侧 common/ErrorCode.java：HTTP 状态 + 业务码 + 默认文案。
type ErrorCode struct {
	HTTP           int
	Code           string
	DefaultMessage string
}

var (
	CodeOK                      = ErrorCode{200, "OK", "成功"}
	CodeInvalidParam            = ErrorCode{400, "INVALID_PARAM", "请求参数不合法"}
	CodeValidationError         = ErrorCode{400, "VALIDATION_ERROR", "参数校验失败"}
	CodeUnauthorized            = ErrorCode{401, "UNAUTHORIZED", "未携带访问令牌，请登录后再使用"}
	CodeTokenExpired            = ErrorCode{401, "TOKEN_EXPIRED", "登录已过期，请重新登录后再使用"}
	CodeTokenInvalid            = ErrorCode{401, "TOKEN_INVALID", "登录凭证无效，请重新登录后再使用"}
	CodeBadCredentials          = ErrorCode{401, "BAD_CREDENTIALS", "账号或密码不正确"}
	CodeForbidden               = ErrorCode{403, "FORBIDDEN", "无权访问该资源"}
	CodeNotFound                = ErrorCode{404, "NOT_FOUND", "资源不存在"}
	CodeStateConflict           = ErrorCode{409, "STATE_CONFLICT", "当前状态不允许该操作"}
	CodeComplaintAlreadyReplied = ErrorCode{409, "COMPLAINT_ALREADY_REPLIED", "这条投诉已回复"}
	CodeConflictExists          = ErrorCode{409, "CONFLICT_EXISTS", "仍有路段存在冲突，请确认后强制生成"}
	CodeInternalError           = ErrorCode{500, "INTERNAL_ERROR", "服务器内部错误"}
)

// ApiError 业务异常：携带错误码与可选详情（例如冲突分组）。
type ApiError struct {
	Code    ErrorCode
	Message string
	Details any
}

func (e *ApiError) Error() string { return e.Message }

func NewError(code ErrorCode) *ApiError {
	return &ApiError{Code: code, Message: code.DefaultMessage}
}

func NewErrorMsg(code ErrorCode, message string) *ApiError {
	return &ApiError{Code: code, Message: message}
}

func NewErrorDetails(code ErrorCode, message string, details any) *ApiError {
	return &ApiError{Code: code, Message: message, Details: details}
}

func NotFound(message string) *ApiError  { return NewErrorMsg(CodeNotFound, message) }
func Forbidden(message string) *ApiError { return NewErrorMsg(CodeForbidden, message) }
func Invalid(message string) *ApiError   { return NewErrorMsg(CodeInvalidParam, message) }
func State(message string) *ApiError     { return NewErrorMsg(CodeStateConflict, message) }
