package web

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// apiDocsJSON Java（springdoc）生成的 OpenAPI 描述，构建期固化，运行时按请求来源改写 servers。
//
//go:embed apidocs.json
var apiDocsJSON []byte

// swaggerAssets swagger-ui 静态资源，与 Java 侧 /swagger-ui/** 输出一致。
//
//go:embed swagger
var swaggerAssets embed.FS

// actuatorHealth 复刻 Spring Boot Actuator 的 /actuator/health。
// 未认证时只返回 status/groups；携带有效令牌时按 show-details=when_authorized 展开 components。
func (a *App) actuatorHealth(w http.ResponseWriter, r *http.Request) {
	body := actuatorHealthBody{Status: "UP", Groups: []string{"liveness", "readiness"}}
	if principalFromHeader(r, a) != nil {
		components := map[string]any{
			"db":             actuatorDb(databaseStatus(r, a)),
			"diskSpace":      actuatorDiskSpace(),
			"livenessState":  map[string]any{"status": "UP"},
			"ping":           map[string]any{"status": "UP"},
			"readinessState": map[string]any{"status": "UP"},
		}
		body.Components = components
		if databaseStatus(r, a) != "UP" {
			body.Status = "DOWN"
		}
	}
	writeJSON(w, http.StatusOK, body)
}

type actuatorHealthBody struct {
	Status     string         `json:"status"`
	Components map[string]any `json:"components,omitempty"`
	Groups     []string       `json:"groups"`
}

type actuatorDbDetails struct {
	Database        string `json:"database"`
	ValidationQuery string `json:"validationQuery"`
}

type actuatorDbComponent struct {
	Status  string            `json:"status"`
	Details actuatorDbDetails `json:"details"`
}

type actuatorDiskDetails struct {
	Total     uint64 `json:"total"`
	Free      uint64 `json:"free"`
	Threshold uint64 `json:"threshold"`
	Exists    bool   `json:"exists"`
}

type actuatorDiskComponent struct {
	Status  string              `json:"status"`
	Details actuatorDiskDetails `json:"details"`
}

func actuatorDb(status string) actuatorDbComponent {
	return actuatorDbComponent{
		Status:  status,
		Details: actuatorDbDetails{Database: "MySQL", ValidationQuery: "isValid()"},
	}
}

// actuatorDiskSpace 对应 Spring DiskSpaceHealthIndicator：工作目录所在卷的总量/剩余量与阈值。
func actuatorDiskSpace() actuatorDiskComponent {
	const threshold uint64 = 10 * 1024 * 1024
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}
	total, free, ok := diskSpaceOf(dir)
	if !ok {
		return actuatorDiskComponent{Status: "UNKNOWN"}
	}
	status := "UP"
	if free < threshold {
		status = "DOWN"
	}
	return actuatorDiskComponent{
		Status: status,
		Details: actuatorDiskDetails{
			Total:     total,
			Free:      free,
			Threshold: threshold,
			Exists:    true,
		},
	}
}

func databaseStatus(r *http.Request, a *App) string {
	if err := a.Store.DB().PingContext(r.Context()); err != nil {
		return "DOWN"
	}
	return "UP"
}

// actuatorInfo 复刻 /actuator/info（未配置 info.* 时为空对象）。
func (a *App) actuatorInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{})
}

// apiDocs 输出 OpenAPI 描述，servers[0].url 按请求来源改写（与 springdoc 行为一致）。
func (a *App) apiDocs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(replaceServerURL(apiDocsJSON, originOf(r)))
}

// swaggerConfig 复刻 /v3/api-docs/swagger-config。
func (a *App) swaggerConfig(w http.ResponseWriter, r *http.Request) {
	body := map[string]any{
		"configUrl":         "/v3/api-docs/swagger-config",
		"oauth2RedirectUrl": originOf(r) + "/swagger-ui/oauth2-redirect.html",
		"tagsSorter":        "alpha",
		"url":               "/v3/api-docs",
		"validatorUrl":      "",
	}
	writeJSON(w, http.StatusOK, body)
}

// swaggerIndex /swagger-ui.html 与 /swagger-ui/ 均落到 index.html。
func (a *App) swaggerIndex(w http.ResponseWriter, r *http.Request) {
	a.serveSwaggerAsset(w, r, "index.html")
}

// swaggerUI 静态资源：/swagger-ui/{file}。
func (a *App) swaggerUI(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/swagger-ui/")
	if name == "" {
		name = "index.html"
	}
	a.serveSwaggerAsset(w, r, name)
}

func (a *App) serveSwaggerAsset(w http.ResponseWriter, r *http.Request, name string) {
	cleaned := path.Clean("/" + name)
	if strings.Contains(cleaned, "..") {
		notFound(w, r)
		return
	}
	data, err := swaggerAssets.ReadFile("swagger" + cleaned)
	if err != nil || len(data) == 0 {
		notFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentTypeOf(cleaned))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func contentTypeOf(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".html":
		return "text/html;charset=UTF-8"
	case ".css":
		return "text/css;charset=UTF-8"
	case ".js":
		return "application/javascript;charset=UTF-8"
	case ".png":
		return "image/png"
	case ".json":
		return "application/json;charset=UTF-8"
	default:
		return "application/octet-stream"
	}
}

// springErrorPage 复刻直接访问 /error 时 Spring BasicErrorController 的空异常响应。
func (a *App) springErrorPage(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"timestamp": time.Now().Format("2006-01-02T15:04:05.000Z07:00"),
		"status":    999,
		"error":     "None",
	})
}

// originOf 由请求推导 scheme://host，等价 springdoc 生成 servers 的方式。
func originOf(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); forwarded != "" {
		scheme = forwarded
	}
	host := r.Host
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); forwarded != "" {
		host = forwarded
	}
	return scheme + "://" + host
}

// replaceServerURL 就地替换 "servers":[{"url":"…"} 中的地址，其余字节原样保留。
func replaceServerURL(doc []byte, origin string) []byte {
	marker := []byte(`"servers":[{"url":"`)
	start := bytes.Index(doc, marker)
	if start < 0 {
		return doc
	}
	from := start + len(marker)
	to := bytes.IndexByte(doc[from:], '"')
	if to < 0 {
		return doc
	}
	out := make([]byte, 0, len(doc)+len(origin))
	out = append(out, doc[:from]...)
	out = append(out, origin...)
	out = append(out, doc[from+to:]...)
	return out
}

// 保证 embed.FS 在本包被真实使用（避免仅测试引用时的未使用告警）。
var _ fs.FS = swaggerAssets
