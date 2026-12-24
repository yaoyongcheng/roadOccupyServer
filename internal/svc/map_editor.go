package svc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
)

// MapEditorProxyPrefix 编辑器静态资源同源反向代理挂载前缀。
// 编辑器页面由本服务在管理台同源下 /map-editor/* 提供，桥接页写入 localStorage 后
// 编辑器即可直接读取到登录会话，实现点击跳转免登录。
const MapEditorProxyPrefix = "/map-editor"

const mapEditorDefaultEntryPath = "/map-locator"

// MapEditorService 使用集成账号登录「工地数字地图管理云平台」编辑器，
// 签发桥接页写入编辑器 localStorage 所需的会话数据。
//
// 编辑器前端把会话存在自身域名的 localStorage（token / tokenExpiresAt / userInfo / permissions），
// 登录接口要求 RSA(PKCS1 v1.5) 加密的账号密码；这些细节全部收敛在服务端，凭据不下发浏览器。
type MapEditorService struct {
	cfg  *config.Config
	http *http.Client
}

func NewMapEditorService(cfg *config.Config) *MapEditorService {
	transport := &http.Transport{
		Proxy:                 nil, // 编辑器是公网直连地址，显式不走系统代理
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
	}
	return &MapEditorService{
		cfg:  cfg,
		http: &http.Client{Transport: transport, Timeout: 10 * time.Second},
	}
}

// MapEditorRoleVO 对应编辑器 localStorage.userInfo.role 结构。
type MapEditorRoleVO struct {
	ID       int64  `json:"id"`
	RoleName string `json:"roleName"`
	RoleID   string `json:"roleId"`
}

// MapEditorUserInfoVO 对应编辑器 userStore 写入 localStorage.userInfo 的字段。
type MapEditorUserInfoVO struct {
	UserID        string          `json:"userId"`
	UserName      string          `json:"userName"`
	Gender        string          `json:"gender"`
	Email         string          `json:"email"`
	Avatar        string          `json:"avatar"`
	Phone         string          `json:"phone"`
	AccountType   string          `json:"accountType"`
	Status        int             `json:"status"`
	CompanyID     string          `json:"companyId"`
	Organization  string          `json:"organization"`
	LastLoginTime string          `json:"lastLoginTime"`
	CreatedAt     string          `json:"createdAt"`
	Role          MapEditorRoleVO `json:"role"`
	OrgID         *int64          `json:"orgId,omitempty"`
}

// MapEditorLaunchVO 管理台桥接页写入编辑器会话所需的全部数据。
type MapEditorLaunchVO struct {
	Entry          string              `json:"entry"`
	Token          string              `json:"token"`
	TokenExpiresAt int64               `json:"tokenExpiresAt"`
	UserInfo       MapEditorUserInfoVO `json:"userInfo"`
	Permissions    []string            `json:"permissions"`
}

type editorLoginPermission struct {
	PermID any `json:"perm_id"`
}

type editorLoginRole struct {
	ID          json.Number             `json:"id"`
	RoleID      any                     `json:"role_id"`
	RoleName    string                  `json:"role_name"`
	Permissions []editorLoginPermission `json:"permissions"`
}

type editorLoginUser struct {
	ID            json.Number       `json:"id"`
	UserID        any               `json:"user_id"`
	Username      any               `json:"username"`
	Gender        any               `json:"gender"`
	Email         any               `json:"email"`
	Avatar        any               `json:"avatar"`
	Phone         any               `json:"phone"`
	AccountType   any               `json:"account_type"`
	Status        *json.Number      `json:"status"`
	CompanyID     any               `json:"company_id"`
	Organization  any               `json:"organization"`
	LastLoginTime any               `json:"last_login_time"`
	CreatedAt     any               `json:"created_at"`
	RoleID        any               `json:"role_id"`
	Roles         []editorLoginRole `json:"roles"`
}

type editorLoginResult struct {
	AccessToken string           `json:"access_token"`
	TokenType   string           `json:"token_type"`
	ExpiresIn   json.Number      `json:"expires_in"`
	User        *editorLoginUser `json:"user"`
}

// Launch 用集成账号调用编辑器登录接口，返回可直接写入编辑器本地会话的数据。
func (s *MapEditorService) Launch(ctx context.Context) (*MapEditorLaunchVO, error) {
	authBase := trimSlash(s.cfg.MapEditor.AuthBaseURL)
	account := strings.TrimSpace(s.cfg.MapEditor.Account)
	password := s.cfg.MapEditor.Password
	if authBase == "" || account == "" || password == "" {
		log.Printf("地图编辑器登录失败：未配置编辑器地址或账号")
		return nil, mapEditorUnavailable()
	}

	publicKey, err := s.fetchEditorPublicKey(ctx, authBase)
	if err != nil {
		log.Printf("地图编辑器登录失败（获取公钥）：%v", err)
		return nil, mapEditorUnavailable()
	}

	// 与编辑器登录页提交的字段保持一致（userName / password / rememberMe）
	body, err := json.Marshal(map[string]any{
		"userName":   account,
		"password":   password,
		"rememberMe": false,
	})
	if err != nil {
		return nil, mapEditorUnavailable()
	}
	encrypted, err := rsaEncrypt(publicKey, string(body))
	if err != nil {
		log.Printf("地图编辑器登录失败（加密凭据）：%v", err)
		return nil, mapEditorUnavailable()
	}
	payload, err := json.Marshal(map[string]string{"encrypted_data": encrypted})
	if err != nil {
		return nil, mapEditorUnavailable()
	}

	data, err := s.editorRequest(ctx, http.MethodPost, authBase+"/api/user/auth/login", string(payload))
	if err != nil {
		log.Printf("地图编辑器登录失败：%v", err)
		return nil, mapEditorUnavailable()
	}
	var login editorLoginResult
	if err := json.Unmarshal(data, &login); err != nil || login.AccessToken == "" || login.User == nil {
		log.Printf("地图编辑器登录响应异常：%v", err)
		return nil, mapEditorUnavailable()
	}
	return s.buildLaunchVO(&login), nil
}

// buildLaunchVO 按编辑器前端 userStore.login 的规则组装本地会话字段。
func (s *MapEditorService) buildLaunchVO(login *editorLoginResult) *MapEditorLaunchVO {
	tokenType := strings.TrimSpace(login.TokenType)
	token := login.AccessToken
	switch {
	case tokenType != "" && strings.EqualFold(tokenType, "bearer"):
		token = "Bearer " + login.AccessToken
	case tokenType != "":
		token = tokenType + " " + login.AccessToken
	case !strings.HasPrefix(strings.ToLower(login.AccessToken), "bearer "):
		token = "Bearer " + login.AccessToken
	}

	expiresIn, _ := strconv.ParseInt(strings.TrimSpace(login.ExpiresIn.String()), 10, 64)
	if expiresIn <= 0 {
		// 编辑器未返回有效期时给一个保守的兜底，避免写入后立即判定过期
		expiresIn = 3600
	}
	expiresAt := time.Now().UnixMilli() + expiresIn*1000

	user := login.User
	roleName := "未知角色"
	roleID := "user"
	roleInternalID := int64(0)
	if len(user.Roles) > 0 {
		primary := user.Roles[0]
		if primary.RoleName != "" {
			roleName = primary.RoleName
		}
		roleID = editorRoleID(editorText(primary.RoleID))
		if parsed, err := strconv.ParseInt(strings.TrimSpace(primary.ID.String()), 10, 64); err == nil {
			roleInternalID = parsed
		}
	}

	permissions := make([]string, 0, 8)
	for _, role := range user.Roles {
		for _, permission := range role.Permissions {
			if id := editorText(permission.PermID); id != "" {
				permissions = append(permissions, id)
			}
		}
	}

	userInfo := MapEditorUserInfoVO{
		UserID:        editorText(user.UserID),
		UserName:      editorText(user.Username),
		Gender:        editorText(user.Gender),
		Email:         editorText(user.Email),
		Avatar:        editorText(user.Avatar),
		Phone:         editorText(user.Phone),
		AccountType:   editorText(user.AccountType),
		CompanyID:     editorText(user.CompanyID),
		Organization:  editorText(user.Organization),
		LastLoginTime: editorText(user.LastLoginTime),
		CreatedAt:     editorText(user.CreatedAt),
		Role:          MapEditorRoleVO{ID: roleInternalID, RoleName: roleName, RoleID: roleID},
	}
	if user.Status != nil {
		if status, err := strconv.Atoi(strings.TrimSpace(user.Status.String())); err == nil {
			userInfo.Status = status
		}
	}
	if orgID := jwtOrganizationID(login.AccessToken); orgID != nil {
		userInfo.OrgID = orgID
	}

	return &MapEditorLaunchVO{
		Entry:          s.entryPath(),
		Token:          token,
		TokenExpiresAt: expiresAt,
		UserInfo:       userInfo,
		Permissions:    permissions,
	}
}

// entryPath 点击跳转后落地的编辑器菜单（默认「地图及定位管理 / 地图列表」）。
func (s *MapEditorService) entryPath() string {
	raw := strings.TrimSpace(s.cfg.MapEditor.EntryPath)
	if raw == "" {
		raw = mapEditorDefaultEntryPath
	}
	raw = strings.TrimPrefix(raw, MapEditorProxyPrefix)
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	return MapEditorProxyPrefix + raw
}

func (s *MapEditorService) fetchEditorPublicKey(ctx context.Context, authBase string) (string, error) {
	data, err := s.editorRequest(ctx, http.MethodGet, authBase+"/api/user/auth/public-key", "")
	if err != nil {
		return "", err
	}
	node, err := decodeObject(data)
	if err != nil || node == nil {
		return "", fmt.Errorf("未返回公钥")
	}
	pemText := jsonText(node, "public_key", "")
	if pemText == "" {
		return "", fmt.Errorf("公钥为空")
	}
	return pemText, nil
}

// editorRequest 调用编辑器接口并取出统一外壳 {code, message, data} 中的 data。
func (s *MapEditorService) editorRequest(ctx context.Context, method, target, body string) (json.RawMessage, error) {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败：%w", err)
	}
	request.Header.Set("Accept", "application/json")
	if body != "" {
		request.Header.Set("Content-Type", "application/json;charset=utf-8")
	}
	response, err := s.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("请求失败：%w", err)
	}
	defer response.Body.Close()
	payload, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode >= 400 {
		return nil, fmt.Errorf("编辑器返回 HTTP %d", response.StatusCode)
	}
	if readErr != nil {
		return nil, fmt.Errorf("读取响应失败：%w", readErr)
	}
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.UseNumber()
	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		return nil, fmt.Errorf("响应不是合法 JSON")
	}
	if code := jsonInt(root, "code", 200); code != 200 {
		return nil, fmt.Errorf("业务码 %d：%s", code, jsonText(root, "message", ""))
	}
	return jsonValueBytes(root["data"])
}

// editorRoleID 与编辑器前端 roleId 归一化规则保持一致。
func editorRoleID(raw string) string {
	normalized := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, strings.ToLower(raw))
	switch normalized {
	case "superadmin", "super_admin":
		return "super_admin"
	case "projectadmin", "project_admin":
		return "project_admin"
	case "driver":
		return "driver"
	default:
		return "user"
	}
}

// editorText 模拟 JS 字符串化：null/缺省为空串。
func editorText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case json.Number:
		return typed.String()
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	default:
		return fmt.Sprintf("%v", typed)
	}
}

// jwtOrganizationID 解析编辑器令牌载荷里的 organization_id（数字类型才采用）。
func jwtOrganizationID(token string) *int64 {
	trimmed := strings.TrimPrefix(token, "Bearer ")
	parts := strings.Split(trimmed, ".")
	if len(parts) != 3 {
		return nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil
	}
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.UseNumber()
	var claims map[string]any
	if err := decoder.Decode(&claims); err != nil {
		return nil
	}
	raw, ok := claims["organization_id"]
	if !ok {
		return nil
	}
	number, ok := raw.(json.Number)
	if !ok {
		return nil
	}
	value, err := strconv.ParseInt(number.String(), 10, 64)
	if err != nil {
		return nil
	}
	return &value
}

func mapEditorUnavailable() error {
	return core.NewErrorMsg(core.CodeInternalError, "地图编辑器暂时无法登录，请稍后重试或联系管理员")
}
