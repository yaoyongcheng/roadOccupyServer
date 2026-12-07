package svc

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
)

// SourceMapClient 源系统（武汉楚能二期项目地图）的只读客户端。
//
// 凭据由 CredentialService 解密后传入，不缓存明文；登录拿到令牌后
// 依次拉取地块、路线、路名点位。所有请求都有短超时，失败返回 SourceUnavailable，
// 由调用方回退本地底图。
type SourceMapClient struct {
	cfg  *config.Config
	http *http.Client
}

// SourceUnavailable 源系统不可用（网络、鉴权、数据格式异常），调用方应回退本地数据。
type SourceUnavailable struct{ Message string }

func (e *SourceUnavailable) Error() string { return e.Message }

func unavailable(format string, args ...any) error {
	return &SourceUnavailable{Message: fmt.Sprintf(format, args...)}
}

func IsSourceUnavailable(err error) bool {
	var target *SourceUnavailable
	return errors.As(err, &target)
}

// Session 源系统登录会话：一次同步共用同一个令牌，避免反复登录。
type Session struct{ Token string }

// VersionInfo 地图版本元数据（/map-versions/{id}）。
type VersionInfo struct {
	ID          int64
	ProjectID   string
	ProjectName string
	VersionName string
	Description string
	Active      bool
	UpdatedAt   string
}

// PictureInfo 版本预览图元数据（/map-version-pictures/version/{id}）。
type PictureInfo struct {
	PictureID int64
	VersionID int64
	Name      string
	URL       string
}

const (
	sourceConnectTimeout = 3500 * time.Millisecond
	sourceReadTimeout    = 8000 * time.Millisecond
	sourcePageSize       = 100
)

func NewSourceMapClient(cfg *config.Config) *SourceMapClient {
	// 显式不走系统代理：源系统是公网直连地址，代理变量一旦生效会拖慢或直接失败
	transport := &http.Transport{
		Proxy:                 nil,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: sourceReadTimeout,
	}
	return &SourceMapClient{cfg: cfg, http: &http.Client{Transport: transport, Timeout: sourceReadTimeout}}
}

// Open 登录并返回会话；调用方负责在同一个会话里取完全部资源。
func (c *SourceMapClient) Open(credential *core.CredentialSecretVO) (*Session, error) {
	authBase := trimSlash(c.cfg.Integration.MapAuthBase)
	token, err := c.login(authBase, credential.Account, credential.Password)
	if err != nil {
		return nil, err
	}
	return &Session{Token: token}, nil
}

// Fetch 登录后一次性拉取（凭据直连版，供兜底路径使用）。
func (c *SourceMapClient) Fetch(credential *core.CredentialSecretVO) (*RawMap, error) {
	session, err := c.Open(credential)
	if err != nil {
		return nil, err
	}
	return c.FetchWithSession(session)
}

// FetchWithSession 拉取地块 / 路线 / 点位。
func (c *SourceMapClient) FetchWithSession(session *Session) (*RawMap, error) {
	apiBase := trimSlash(c.cfg.Integration.MapAPIBase)
	query := "project_id=" + c.cfg.Integration.MapProjectID +
		"&map_version_id=" + strconv.FormatInt(c.cfg.Integration.MapVersionID, 10)

	raw := &RawMap{Polygons: make([]map[string]any, 0, 256),
		Polylines: make([]map[string]any, 0, 256), Points: make([]map[string]any, 0, 64)}

	total := -1
	for page := 1; total < 0 || len(raw.Polygons) < total; page++ {
		data, err := c.getJSON(apiBase+"/api/map/polygons?page="+strconv.Itoa(page)+
			"&page_size="+strconv.Itoa(sourcePageSize)+"&"+query, session.Token)
		if err != nil {
			return nil, err
		}
		nodes, totalValue, err := decodePage(data)
		if err != nil {
			return nil, err
		}
		if len(nodes) == 0 {
			break
		}
		if totalValue >= 0 {
			total = totalValue
		} else {
			total = len(raw.Polygons) + len(nodes)
		}
		raw.Polygons = append(raw.Polygons, nodes...)
		if page >= 50 {
			break
		}
	}

	lineData, err := c.getJSON(apiBase+"/api/map/polylines?page=1&page_size=1000&"+query, session.Token)
	if err != nil {
		return nil, err
	}
	lines, _, err := decodePage(lineData)
	if err != nil {
		return nil, err
	}
	raw.Polylines = append(raw.Polylines, lines...)

	pointData, err := c.getJSON(apiBase+"/api/map/points?"+query, session.Token)
	if err != nil {
		return nil, err
	}
	points, err := DecodeNodes(pointData)
	if err != nil {
		return nil, err
	}
	raw.Points = append(raw.Points, points...)

	if len(raw.Polygons) == 0 && len(raw.Polylines) == 0 {
		return nil, unavailable("源系统返回的地图数据为空")
	}
	log.Printf("源系统地图已拉取 polygons=%d polylines=%d points=%d",
		len(raw.Polygons), len(raw.Polylines), len(raw.Points))
	return raw, nil
}

// Version 版本元数据；取不到返回 nil（不阻断同步）。
func (c *SourceMapClient) Version(session *Session, versionID int64) *VersionInfo {
	url := trimSlash(c.cfg.Integration.MapAPIBase) + "/api/map/map-versions/" + strconv.FormatInt(versionID, 10)
	data, err := c.getJSON(url, session.Token)
	if err != nil {
		log.Printf("源系统版本元数据读取失败，按版本号继续：%v", err)
		return nil
	}
	node, err := decodeObject(data)
	if err != nil {
		log.Printf("源系统版本元数据格式异常，按版本号继续：%v", err)
		return nil
	}
	info := &VersionInfo{
		ID:          jsonLong(node, "id"),
		ProjectID:   jsonText(node, "project_id", ""),
		ProjectName: jsonText(node, "project_name", ""),
		VersionName: jsonText(node, "version_name", ""),
		Description: jsonText(node, "description", ""),
		Active:      jsonInt(node, "is_use", 0) == 1,
		UpdatedAt:   jsonText(node, "updated_at", ""),
	}
	if info.ID == 0 {
		info.ID = versionID
	}
	return info
}

// Picture 版本预览图元数据；没有截图时返回 nil（不阻断同步）。
func (c *SourceMapClient) Picture(session *Session, versionID int64) *PictureInfo {
	url := trimSlash(c.cfg.Integration.MapAPIBase) + "/api/map/map-version-pictures/version/" +
		strconv.FormatInt(versionID, 10)
	data, err := c.getJSON(url, session.Token)
	if err != nil {
		log.Printf("源系统版本预览图不存在，跳过：%v", err)
		return nil
	}
	node, err := decodeObject(data)
	if err != nil || node == nil {
		return nil
	}
	info := &PictureInfo{
		PictureID: jsonLong(node, "id"),
		VersionID: jsonLong(node, "map_version_id"),
		Name:      jsonText(node, "picture_name", ""),
		URL:       jsonText(node, "map_version_picture", ""),
	}
	if info.VersionID == 0 {
		info.VersionID = versionID
	}
	if info.URL == "" {
		return nil
	}
	return info
}

// Image 下载预览图二进制（PNG/JPEG）。
func (c *SourceMapClient) Image(session *Session, picture *PictureInfo) ([]byte, error) {
	request, err := http.NewRequest(http.MethodGet, picture.URL, nil)
	if err != nil {
		return nil, unavailable("源系统图片下载失败：%s", picture.URL)
	}
	request.Header.Set("Authorization", bearerOf(session.Token))
	// 源系统原地覆盖同一个预览图地址（id 不变、文件名按截图时间变），
	// 中间层一旦缓存就会「同步了还是旧图」，这里显式禁用缓存
	request.Header.Set("Cache-Control", "no-cache")
	request.Header.Set("Pragma", "no-cache")
	client := &http.Client{Transport: c.http.Transport, Timeout: sourceReadTimeout * 3}
	response, err := client.Do(request)
	if err != nil {
		return nil, unavailable("源系统图片下载失败：%s", picture.URL)
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return nil, unavailable("源系统图片返回 HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, unavailable("源系统图片下载失败：%s", picture.URL)
	}
	return body, nil
}

/* ------------------------------- 登录流程 ------------------------------- */

func (c *SourceMapClient) login(authBase, account, password string) (string, error) {
	publicKeyPEM, err := c.fetchPublicKey(authBase)
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(map[string]string{"username": account, "password": password})
	if err != nil {
		return "", unavailable("源系统登录失败：%v", err)
	}
	encrypted, err := rsaEncrypt(publicKeyPEM, string(body))
	if err != nil {
		return "", unavailable("源系统登录失败：%v", err)
	}
	payload, err := json.Marshal(map[string]string{"encrypted_data": encrypted})
	if err != nil {
		return "", unavailable("源系统登录失败：%v", err)
	}
	data, err := c.postJSON(authBase+"/api/user/auth/login", string(payload))
	if err != nil {
		return "", err
	}
	node, err := decodeObject(data)
	if err != nil || node == nil {
		return "", unavailable("源系统登录未返回 access_token")
	}
	token := jsonText(node, "access_token", "")
	if token == "" {
		return "", unavailable("源系统登录未返回 access_token")
	}
	return token, nil
}

func (c *SourceMapClient) fetchPublicKey(authBase string) (string, error) {
	data, err := c.getJSON(authBase+"/api/user/auth/public-key", "")
	if err != nil {
		return "", err
	}
	node, err := decodeObject(data)
	if err != nil || node == nil {
		return "", unavailable("源系统未返回 RSA 公钥")
	}
	pemText := jsonText(node, "public_key", "")
	if pemText == "" {
		return "", unavailable("源系统未返回 RSA 公钥")
	}
	return pemText, nil
}

// rsaEncrypt jsencrypt 用 RSA/ECB/PKCS1Padding 加密 JSON 串，这里保持一致。
func rsaEncrypt(pemText, plain string) (string, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemText)))
	var der []byte
	if block != nil {
		der = block.Bytes
	} else {
		cleaned := strings.NewReplacer("\r", "", "\n", "", " ", "", "\t", "").Replace(pemText)
		cleaned = strings.ReplaceAll(cleaned, "-----BEGIN PUBLIC KEY-----", "")
		cleaned = strings.ReplaceAll(cleaned, "-----END PUBLIC KEY-----", "")
		decoded, err := base64.StdEncoding.DecodeString(cleaned)
		if err != nil {
			return "", err
		}
		der = decoded
	}
	publicKey, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return "", err
	}
	rsaKey, ok := publicKey.(*rsa.PublicKey)
	if !ok {
		return "", fmt.Errorf("公钥类型不是 RSA")
	}
	cipher, err := rsa.EncryptPKCS1v15(rand.Reader, rsaKey, []byte(plain))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(cipher), nil
}

/* ------------------------------- HTTP 基础 ------------------------------- */

func (c *SourceMapClient) getJSON(url, token string) (json.RawMessage, error) {
	return c.request(http.MethodGet, url, "", token)
}

func (c *SourceMapClient) postJSON(url, body string) (json.RawMessage, error) {
	return c.request(http.MethodPost, url, body, "")
}

func (c *SourceMapClient) request(method, url, body, token string) (json.RawMessage, error) {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		return nil, unavailable("源系统请求失败：%s", url)
	}
	request.Header.Set("Accept", "application/json")
	if token != "" {
		request.Header.Set("Authorization", bearerOf(token))
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json;charset=UTF-8")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, unavailable("源系统请求失败：%s", url)
	}
	defer response.Body.Close()
	payload, readErr := io.ReadAll(response.Body)
	if response.StatusCode >= 400 {
		return nil, unavailable("源系统返回 HTTP %d", response.StatusCode)
	}
	if readErr != nil {
		return nil, unavailable("源系统请求失败：%s", url)
	}

	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.UseNumber()
	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		return nil, unavailable("源系统响应不是合法 JSON：%s", url)
	}
	code := jsonInt(root, "code", 200)
	if code != 200 {
		return nil, unavailable("源系统业务码 %d：%s", code, jsonText(root, "message", ""))
	}
	return jsonValueBytes(root["data"])
}

func jsonValueBytes(value any) (json.RawMessage, error) {
	if value == nil {
		return json.RawMessage("null"), nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, unavailable("源系统响应解析失败：%v", err)
	}
	return encoded, nil
}

// decodePage 解析 {list, total} 分页结构。
func decodePage(data json.RawMessage) ([]map[string]any, int, error) {
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	var page struct {
		List  []map[string]any `json:"list"`
		Total *json.Number     `json:"total"`
	}
	if err := decoder.Decode(&page); err != nil {
		return nil, -1, unavailable("源系统分页数据格式异常：%v", err)
	}
	total := -1
	if page.Total != nil {
		if parsed, err := strconv.Atoi(page.Total.String()); err == nil {
			total = parsed
		}
	}
	if page.List == nil {
		page.List = make([]map[string]any, 0)
	}
	return page.List, total, nil
}

// decodeObject 解析单个对象（null 返回 nil）。
func decodeObject(data json.RawMessage) (map[string]any, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	var node map[string]any
	if err := decoder.Decode(&node); err != nil {
		return nil, err
	}
	return node, nil
}

func bearerOf(token string) string {
	if strings.HasPrefix(token, "Bearer ") {
		return token
	}
	return "Bearer " + token
}

func trimSlash(value string) string {
	return strings.TrimRight(strings.TrimSpace(value), "/")
}
