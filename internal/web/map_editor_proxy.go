package web

import (
	"context"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// 地图编辑器静态资源反向代理。
//
// 为什么需要代理：编辑器前端把登录会话保存在自身域名的 localStorage
// （token / tokenExpiresAt / userInfo / permissions），管理台与 115.159.67.12:8080
// 不同源，无法直接写入。把编辑器静态站点代理到管理台同源 /map-editor/ 下后，
// 管理台桥接页先写入会话再跳转 /map-editor/map-locator，编辑器启动即视为已登录。
//
// 这里只代理前端静态资源（编辑器自己的接口地址写在构建产物里，直连 115.159.67.12:8081~8090），
// 并按同源前缀重写产物里的根绝对路径、Vite 预加载前缀和路由 history base。

var (
	// index.html：href="/xxx"、src="/xxx" 改写到 /map-editor/ 下，跳过 //cdn 这类协议相对地址
	editorHTMLRootRe = regexp.MustCompile(`(href|src)="/([^/"])`)
	// Vite 预加载辅助函数：function(e){return"/"+e} -> function(e){return"/map-editor/"+e}
	editorPreloadRe = regexp.MustCompile(`=function\((\w+)\)\{return"/"\+(\w+)\}`)
	// 编辑器路由 history base：history:createWebHistory("/") -> "/map-editor/"
	editorRouterBaseRe = regexp.MustCompile(`history:([A-Za-z0-9_$]+)\("/"\)`)
)

var mapEditorProxyClient = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		Proxy:                 nil,
		MaxIdleConns:          20,
		IdleConnTimeout:       60 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
	},
}

func (a *App) mapEditorProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	base := strings.TrimRight(strings.TrimSpace(a.Cfg.MapEditor.BaseURL), "/")
	if base == "" {
		http.Error(w, "地图编辑器地址未配置", http.StatusBadGateway)
		return
	}

	rel := strings.TrimPrefix(r.URL.EscapedPath(), "/map-editor")
	if rel == "" {
		rel = "/"
	}
	if !strings.HasPrefix(rel, "/") {
		rel = "/" + rel
	}
	if strings.Contains(rel, "..") {
		http.NotFound(w, r)
		return
	}

	target := base + rel
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	status, contentType, body, err := fetchMapEditorResource(r.Context(), target)
	if err != nil {
		log.Printf("地图编辑器静态资源代理失败 %s：%v", rel, err)
		http.Error(w, "地图编辑器服务暂时不可用，请稍后重试", http.StatusBadGateway)
		return
	}
	// 编辑器是 history 路由：非资源路径的 404 回退到编辑器首页
	if status != http.StatusOK && !hasFileExtension(rel) {
		fbStatus, fbType, fbBody, fbErr := fetchMapEditorResource(r.Context(), base+"/")
		if fbErr == nil && fbStatus == http.StatusOK {
			status, contentType, body, rel = fbStatus, fbType, fbBody, "/"
		}
	}
	switch status {
	case http.StatusOK:
	case http.StatusNotFound:
		http.NotFound(w, r)
		return
	default:
		log.Printf("地图编辑器静态资源返回 HTTP %d：%s", status, rel)
		http.Error(w, "地图编辑器服务暂时不可用，请稍后重试", http.StatusBadGateway)
		return
	}

	kind := editorContentKind(rel, contentType)
	output := string(body)
	switch kind {
	case "html":
		output = rewriteMapEditorHTML(output)
	case "js":
		output = rewriteMapEditorJS(output)
	case "css":
		output = rewriteMapEditorCSS(output)
	}

	header := w.Header()
	header.Set("Content-Type", editorContentType(kind, contentType))
	if kind == "html" {
		header.Set("Cache-Control", "no-store")
	} else {
		header.Set("Cache-Control", "public, max-age=600")
	}
	header.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(output))
	}
}

func fetchMapEditorResource(ctx context.Context, target string) (int, string, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, "", nil, err
	}
	// 明确要求不压缩，保证文本响应可以安全改写
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("Accept", "*/*")
	response, err := mapEditorProxyClient.Do(request)
	if err != nil {
		return 0, "", nil, err
	}
	defer response.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(response.Body, 64<<20))
	if readErr != nil {
		return response.StatusCode, "", nil, readErr
	}
	return response.StatusCode, response.Header.Get("Content-Type"), body, nil
}

func rewriteMapEditorHTML(input string) string {
	return editorHTMLRootRe.ReplaceAllString(input, `${1}="/map-editor/${2}`)
}

func rewriteMapEditorJS(input string) string {
	output := input
	output = strings.ReplaceAll(output, `"/assets/`, `"/map-editor/assets/`)
	output = strings.ReplaceAll(output, `'/assets/`, `'/map-editor/assets/`)
	output = strings.ReplaceAll(output, "`/assets/", "`/map-editor/assets/")
	output = strings.ReplaceAll(output, `(/assets/`, `(/map-editor/assets/`)
	output = editorPreloadRe.ReplaceAllString(output, `=function(${1}){return"/map-editor/"+${2}}`)
	output = editorRouterBaseRe.ReplaceAllString(output, `history:${1}("/map-editor/")`)
	return output
}

func rewriteMapEditorCSS(input string) string {
	output := input
	output = strings.ReplaceAll(output, `url(/assets/`, `url(/map-editor/assets/`)
	output = strings.ReplaceAll(output, `url("/assets/`, `url("/map-editor/assets/`)
	output = strings.ReplaceAll(output, `url('/assets/`, `url('/map-editor/assets/`)
	return output
}

func editorContentKind(rel, contentType string) string {
	lowerType := strings.ToLower(contentType)
	switch {
	case strings.Contains(lowerType, "text/html"):
		return "html"
	case strings.Contains(lowerType, "javascript"), strings.Contains(lowerType, "ecmascript"):
		return "js"
	case strings.Contains(lowerType, "text/css"):
		return "css"
	}
	lowerPath := strings.ToLower(rel)
	switch {
	case strings.HasSuffix(lowerPath, ".html"), strings.HasSuffix(lowerPath, ".htm"), !hasFileExtension(rel):
		return "html"
	case strings.HasSuffix(lowerPath, ".js"), strings.HasSuffix(lowerPath, ".mjs"):
		return "js"
	case strings.HasSuffix(lowerPath, ".css"):
		return "css"
	}
	return "other"
}

func editorContentType(kind, upstream string) string {
	if upstream != "" {
		return upstream
	}
	switch kind {
	case "html":
		return "text/html; charset=utf-8"
	case "js":
		return "text/javascript; charset=utf-8"
	case "css":
		return "text/css; charset=utf-8"
	}
	return "application/octet-stream"
}

func hasFileExtension(rel string) bool {
	base := rel
	if index := strings.LastIndex(base, "/"); index >= 0 {
		base = base[index+1:]
	}
	dot := strings.LastIndex(base, ".")
	return dot > 0 && dot < len(base)-1
}
