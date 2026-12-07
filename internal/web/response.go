// Package web 暴露 HTTP 接口，路由、鉴权、响应外壳与 Java 侧 Controller 一一对应。
package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
)

// apiResponse 统一响应外壳：code/message/data/traceId/timestamp。
// 对应 Java 的 ApiResponse：成功时 message 固定为 "ok"，data 为 null 时整体省略。
type apiResponse struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data,omitempty"`
	TraceID   string `json:"traceId,omitempty"`
	Timestamp string `json:"timestamp"`
}

type ctxKey string

const (
	ctxTraceID   ctxKey = "traceId"
	ctxPrincipal ctxKey = "principal"
)

func traceOf(ctx context.Context) string {
	if value, ok := ctx.Value(ctxTraceID).(string); ok {
		return value
	}
	return ""
}

// principalOf 取当前登录用户；未认证时为 nil。
func principalOf(ctx context.Context) *core.Principal {
	if value, ok := ctx.Value(ctxPrincipal).(*core.Principal); ok {
		return value
	}
	return nil
}

// writeJSON 用 Marshal 而非 Encoder，避免在响应体末尾多出一个换行（Java 侧 Jackson 不追加）。
func writeJSON(w http.ResponseWriter, status int, body any) {
	payload, err := json.Marshal(body)
	if err != nil {
		log.Printf("响应序列化失败：%v", err)
		payload = []byte(`{"code":"INTERNAL_ERROR","message":"服务端异常，请稍后再试"}`)
		status = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")
	w.WriteHeader(status)
	if _, err := w.Write(payload); err != nil {
		log.Printf("响应写出失败：%v", err)
	}
}

func writeOK(w http.ResponseWriter, r *http.Request, payload any) {
	writeJSON(w, http.StatusOK, apiResponse{
		Code:      core.CodeOK.Code,
		Message:   "ok",
		Data:      payload,
		TraceID:   traceOf(r.Context()),
		Timestamp: core.FormatDateTime(time.Now()),
	})
}

func writeFail(w http.ResponseWriter, r *http.Request, code core.ErrorCode, message string, details any) {
	if message == "" {
		message = code.DefaultMessage
	}
	writeJSON(w, code.HTTP, apiResponse{
		Code:      code.Code,
		Message:   message,
		Data:      details,
		TraceID:   traceOf(r.Context()),
		Timestamp: core.FormatDateTime(time.Now()),
	})
}

// handle 统一处理业务错误到响应体，避免每个 handler 重复判断。
func handle(w http.ResponseWriter, r *http.Request, fn func() (any, error)) {
	payload, err := fn()
	if err == nil {
		writeOK(w, r, payload)
		return
	}
	writeError(w, r, err)
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	if apiErr, ok := err.(*core.ApiError); ok {
		writeFail(w, r, apiErr.Code, apiErr.Message, apiErr.Details)
		return
	}
	if data.IsForeignKeyError(err) {
		log.Printf("数据完整性冲突：%v", err)
		writeFail(w, r, core.CodeStateConflict, "数据冲突，请刷新后重试", nil)
		return
	}
	log.Printf("未捕获异常：%v", err)
	writeFail(w, r, core.CodeInternalError, core.CodeInternalError.DefaultMessage, nil)
}

// badRequest 请求体无法解析（对应 Spring 的 HttpMessageNotReadable）。
func badRequest(w http.ResponseWriter, r *http.Request) {
	writeFail(w, r, core.CodeInvalidParam, "请求参数格式不正确", nil)
}

// validationFailed 参数校验失败（对应 @Valid 的 MethodArgumentNotValid）。
func validationFailed(w http.ResponseWriter, r *http.Request, details any) {
	writeFail(w, r, core.CodeValidationError, "参数校验失败", details)
}

// notFound 与 Spring Boot 默认错误页保持一致（未匹配路由会 forward 到 /error）。
func notFound(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusNotFound, map[string]any{
		"timestamp": time.Now().Format("2006-01-02T15:04:05.000Z07:00"),
		"status":    http.StatusNotFound,
		"error":     "Not Found",
		"path":      r.URL.Path,
	})
}

// decodeBody 解析请求体；allowEmpty 表示请求体可省略（对应 @RequestBody(required=false)）。
func decodeBody(r *http.Request, target any, allowEmpty bool) error {
	if r.Body == nil {
		if allowEmpty {
			return nil
		}
		return errEmptyBody
	}
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(target); err != nil {
		if allowEmpty && errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	return nil
}

type emptyBodyError struct{}

func (emptyBodyError) Error() string { return "请求体为空" }

var errEmptyBody = emptyBodyError{}
