package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"strings"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
	"roadoccupy.local/server/internal/data"
	"roadoccupy.local/server/internal/project"
	"roadoccupy.local/server/internal/svc"
)

// publicPaths 仅认证流程自身与运维端点放行，其余接口一律要求令牌。
var publicPaths = map[string]bool{
	"/api/auth/login":   true,
	"/api/auth/logout":  true,
	"/api/auth/refresh": true,
	"/api/health":       true,
	"/api/ready":        true,
	"/api/projects":     true,
	"/actuator/health":  true,
	"/actuator/info":    true,
	"/error":            true,
}

func isPublicPath(path string) bool {
	if publicPaths[path] {
		return true
	}
	// 地图编辑器静态站点走同源代理，页面与资源本身不带业务令牌（其接口由编辑器服务自行鉴权）
	if path == svc.MapEditorProxyPrefix || strings.HasPrefix(path, svc.MapEditorProxyPrefix+"/") {
		return true
	}
	return strings.HasPrefix(path, "/v3/api-docs") || strings.HasPrefix(path, "/swagger-ui")
}

// withRecover 捕获 panic，避免单个请求把进程带走。
func withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("未捕获异常：%v", recovered)
				writeFail(w, r, core.CodeInternalError, core.CodeInternalError.DefaultMessage, nil)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// withTrace 为每个请求生成 traceId，写入上下文与响应头，便于日志串联。
func withTrace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traceID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if traceID == "" {
			buffer := make([]byte, 8)
			if _, err := rand.Read(buffer); err == nil {
				traceID = hex.EncodeToString(buffer)
			} else {
				traceID = "unknown"
			}
		}
		w.Header().Set("X-Request-Id", traceID)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxTraceID, traceID)))
	})
}

// withCORS 显式来源配置：只有配置白名单内的 Origin 才回写 CORS 头。
func withCORS(cfg *config.Config, next http.Handler) http.Handler {
	allowed := make(map[string]bool, len(cfg.Cors.AllowedOrigins))
	for _, origin := range cfg.Cors.AllowedOrigins {
		allowed[origin] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && allowed[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			// Spring 在 allowedHeaders=* 时会把预检声明的请求头逐个回显（以 <逗号+空格> 连接），这里保持一致。
			requested := strings.TrimSpace(r.Header.Get("Access-Control-Request-Headers"))
			if requested == "" {
				requested = "Authorization,Content-Type,X-Request-Id,X-Project-Code"
			} else {
				parts := strings.Split(requested, ",")
				for index, part := range parts {
					parts[index] = strings.TrimSpace(part)
				}
				requested = strings.Join(parts, ", ")
			}
			w.Header().Set("Access-Control-Allow-Headers", requested)
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-Id")
			w.Header().Set("Access-Control-Max-Age", itoa64(cfg.Cors.MaxAgeSeconds))
			// Spring 的 CorsUtils 会同时声明这三个 Vary，避免中间缓存串用。
			w.Header().Add("Vary", "Origin")
			w.Header().Add("Vary", "Access-Control-Request-Method")
			w.Header().Add("Vary", "Access-Control-Request-Headers")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// withProject 解析请求归属项目并写入上下文。
// 取值优先级：请求头 X-Project-Code → 查询参数 project → 配置默认项目。
// 取不到或项目已停用时直接拒绝，避免业务数据误落到默认项目。
func withProject(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(r.Header.Get("X-Project-Code"))
		if raw == "" {
			raw = strings.TrimSpace(r.URL.Query().Get("project"))
		}
		// 项目清单接口始终返回全部启用项目，忽略可能已失效的当前项目标识。
		if r.URL.Path == "/api/projects" {
			raw = ""
		}
		registry := project.Current()
		var resolved *project.Project
		if raw == "" {
			resolved = registry.Default()
		} else {
			resolved = registry.ResolveActive(raw)
			if resolved == nil {
				writeFail(w, r, core.CodeInvalidParam, "项目不存在或已停用", nil)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(project.WithContext(r.Context(), resolved)))
	})
}

// withAuth 解析 Authorization: Bearer <accessToken>，校验通过后写入上下文。
// 令牌缺失 / 无效 / 过期 / 账号停用时按失败原因返回统一 401。
func withAuth(store *data.Store, tokens *svc.JwtProvider, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isPublicPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if header == "" {
			unauthorized(w, r, core.CodeUnauthorized)
			return
		}
		token, ok := bearerToken(header)
		if !ok {
			unauthorized(w, r, core.CodeUnauthorized)
			return
		}
		userID, _, failure := tokens.Parse(token)
		switch failure {
		case svc.TokenExpired:
			unauthorized(w, r, core.CodeTokenExpired)
			return
		case svc.TokenInvalid:
			unauthorized(w, r, core.CodeTokenInvalid)
			return
		}

		var principal *core.Principal
		err := store.Read(r.Context(), func(ex data.Ex) error {
			user, err := data.FindUserByID(r.Context(), ex, userID)
			if err != nil {
				return err
			}
			if user == nil || !user.Enabled {
				return errDisabledAccount
			}
			effectiveRole, err := data.ResolveBaseRole(r.Context(), ex, string(user.Role))
			if err != nil {
				return err
			}
			principal = svc.PrincipalOfWithRole(user, effectiveRole)
			return nil
		})
		if err == errDisabledAccount {
			unauthorized(w, r, core.CodeTokenInvalid)
			return
		}
		if err != nil {
			writeError(w, r, err)
			return
		}
		// 业务账号只能访问归属项目的数据；超级管理员可在任意启用项目间切换。
		if principal.Role != core.RoleSuperAdmin {
			if userProject := strings.TrimSpace(principal.ProjectCode); userProject != "" &&
				userProject != project.Code(r.Context()) {
				writeFail(w, r, core.CodeForbidden, "账号不属于当前项目，请切换到所属项目后登录", nil)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxPrincipal, principal)))
	})
}

var errDisabledAccount = &core.ApiError{Code: core.CodeTokenInvalid, Message: "账号不存在或已停用"}

func unauthorized(w http.ResponseWriter, r *http.Request, code core.ErrorCode) {
	writeFail(w, r, code, code.DefaultMessage, nil)
}

func bearerToken(header string) (string, bool) {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return "", false
	}
	token := strings.TrimSpace(header[len(prefix):])
	if token == "" {
		return "", false
	}
	return token, true
}

// requireRole 角色校验，对应 Spring 的 @PreAuthorize("hasRole('X')")。
func requireRole(role core.Role, fn http.HandlerFunc) http.HandlerFunc {
	return requireAnyRole(role)(fn)
}

// requireAnyRole 允许列表中的任一角色访问（如审批接口同时开放给片区经理与场保部）。
func requireAnyRole(roles ...core.Role) func(http.HandlerFunc) http.HandlerFunc {
	return func(fn http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			principal := principalOf(r.Context())
			if principal == nil {
				unauthorized(w, r, core.CodeUnauthorized)
				return
			}
			for _, role := range roles {
				if principal.Role == role {
					fn(w, r)
					return
				}
			}
			writeFail(w, r, core.CodeForbidden, core.CodeForbidden.DefaultMessage, nil)
		}
	}
}

func itoa64(value int64) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	digits := make([]byte, 0, 20)
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		return "-" + string(digits)
	}
	return string(digits)
}
