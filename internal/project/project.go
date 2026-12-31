// Package project 管理多项目配置与请求级项目上下文。
//
// 项目配置集中在 config/projects.json（可用 PROJECT_CONFIG_PATH 覆盖）：
//   - 项目标识 code：数据库隔离与接口鉴权的唯一键；
//   - 名称：name 为管理台展示名，mobileName 为移动端展示名（未配置时回退 name），
//     两者可以不同（例如管理台“武汉楚能二期”、移动端“武汉储能二期”）；
//   - 默认归属：defaultProject / default=true，未指定项目时所有功能归属默认项目；
//   - 移动端关联：mobile.key 供移动端标识自己、mobile.enabled 控制是否开放；
//   - 入口配置：features.disabledModules 控制该项目下隐藏的功能模块（默认全部开启）。
//
// 后续新增同类项目只需在配置文件补充一项，再在管理台按项目维护数据即可，
// 不需要改代码；服务启动时会为每个启用项目补齐内置流程节点与默认图例基线。
package project

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
)

// DefaultPath 默认项目配置文件路径（相对进程工作目录，可用环境变量覆盖）。
const DefaultPath = "config/projects.json"

var codePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)

// Mobile 项目与移动端的关联关系。
type Mobile struct {
	// Key 移动端专属标识（可写入请求头 X-Project-Code 或 URL ?project=），为空时用项目 code。
	Key string `json:"key"`
	// Enabled 是否开放移动端接入，未配置时默认 true。
	Enabled *bool `json:"enabled"`
	// Entry 可选：该项目移动端入口地址（供后续多移动端部署时配置）。
	Entry string `json:"entry"`
}

// IsEnabled 是否允许移动端接入。
func (m Mobile) IsEnabled() bool { return m.Enabled == nil || *m.Enabled }

// MobileKey 移动端标识（缺省回退项目 code）。
func (m Mobile) MobileKey(code string) string {
	if key := strings.TrimSpace(m.Key); key != "" {
		return key
	}
	return code
}

// Features 项目功能入口配置。
type Features struct {
	// DisabledModules 在该项目下隐藏的功能模块标识列表（例如 liveMap / overview / legends 等），
	// 留空表示全部模块按默认开启，保持既有功能不变。
	DisabledModules []string `json:"disabledModules"`
}

// Project 单个项目配置。
type Project struct {
	Code       string   `json:"code"`
	Name       string   `json:"name"`
	MobileName string   `json:"mobileName"`
	Default    bool     `json:"default"`
	Enabled    *bool    `json:"enabled"`
	Mobile     Mobile   `json:"mobile"`
	Features   Features `json:"features"`
}

// IsEnabled 项目是否启用（未配置时默认启用）。
func (p *Project) IsEnabled() bool { return p.Enabled == nil || *p.Enabled }

// AdminName 管理台展示名。
func (p *Project) AdminName() string { return p.Name }

// EffectiveMobileName 移动端展示名：优先 mobileName，未配置时兼容回退管理台名称。
func (p *Project) EffectiveMobileName() string {
	if name := strings.TrimSpace(p.MobileName); name != "" {
		return name
	}
	return p.Name
}

// ModuleDisabled 指定功能模块在该项目下是否被隐藏。
func (p *Project) ModuleDisabled(module string) bool {
	needle := strings.ToLower(strings.TrimSpace(module))
	for _, item := range p.Features.DisabledModules {
		if strings.ToLower(strings.TrimSpace(item)) == needle {
			return true
		}
	}
	return false
}

// Public 接口对外返回的项目信息（管理台与移动端按各自展示名渲染）。
type Public struct {
	Code            string   `json:"code"`
	Name            string   `json:"name"`
	AdminName       string   `json:"adminName"`
	MobileName      string   `json:"mobileName"`
	Default         bool     `json:"default"`
	MobileKey       string   `json:"mobileKey"`
	MobileEnabled   bool     `json:"mobileEnabled"`
	MobileEntry     string   `json:"mobileEntry,omitempty"`
	DisabledModules []string `json:"disabledModules"`
}

// PublicProjects 对外项目列表。
type PublicProjects struct {
	DefaultProject string   `json:"defaultProject"`
	Projects       []Public `json:"projects"`
}

// Registry 项目注册表（从配置文件加载）。
type Registry struct {
	DefaultCode string
	Projects    []*Project

	byCode map[string]*Project
	byKey  map[string]*Project
	byName map[string]*Project
}

// ConfigFile 配置文件结构。
type ConfigFile struct {
	DefaultProject string     `json:"defaultProject"`
	Projects       []*Project `json:"projects"`
}

func fallbackProject() *Project {
	enabled := true
	return &Project{
		Code:       "chuneng2",
		Name:       "武汉楚能二期",
		MobileName: "武汉储能二期",
		Default:    true,
		Enabled:    &enabled,
		Mobile:     Mobile{Key: "chuneng2-mobile", Enabled: &enabled},
	}
}

func fallbackRegistry() *Registry {
	registry, err := newRegistry(&ConfigFile{
		DefaultProject: "chuneng2",
		Projects:       []*Project{fallbackProject()},
	})
	if err != nil {
		panic(err)
	}
	return registry
}

func newRegistry(file *ConfigFile) (*Registry, error) {
	if file == nil || len(file.Projects) == 0 {
		return nil, errors.New("项目配置为空：至少配置一个项目")
	}
	registry := &Registry{
		Projects: make([]*Project, 0, len(file.Projects)),
		byCode:   make(map[string]*Project),
		byKey:    make(map[string]*Project),
		byName:   make(map[string]*Project),
	}
	for index, raw := range file.Projects {
		if raw == nil {
			return nil, fmt.Errorf("第 %d 个项目配置为空", index+1)
		}
		code := strings.ToLower(strings.TrimSpace(raw.Code))
		if !codePattern.MatchString(code) {
			return nil, fmt.Errorf("项目标识不合法：%q（需为 2~64 位小写字母、数字、下划线或中划线）", raw.Code)
		}
		name := strings.TrimSpace(raw.Name)
		if name == "" {
			return nil, fmt.Errorf("项目 %s 缺少名称", code)
		}
		raw.Code = code
		raw.Name = name
		raw.MobileName = strings.TrimSpace(raw.MobileName)
		raw.Mobile.Key = strings.TrimSpace(raw.Mobile.Key)
		if _, exists := registry.byCode[code]; exists {
			return nil, fmt.Errorf("项目标识重复：%s", code)
		}
		registry.Projects = append(registry.Projects, raw)
		registry.byCode[code] = raw
		registry.byName[strings.ToLower(name)] = raw
		if mobileName := raw.EffectiveMobileName(); mobileName != "" {
			if _, exists := registry.byName[strings.ToLower(mobileName)]; !exists {
				registry.byName[strings.ToLower(mobileName)] = raw
			}
		}
		mobileKey := strings.ToLower(raw.Mobile.MobileKey(code))
		if existing, exists := registry.byKey[mobileKey]; exists && existing != raw {
			return nil, fmt.Errorf("移动端关联标识重复：%s", mobileKey)
		}
		registry.byKey[mobileKey] = raw
	}

	defaultCode := strings.ToLower(strings.TrimSpace(file.DefaultProject))
	if defaultCode == "" {
		for _, item := range registry.Projects {
			if item.Default {
				if defaultCode != "" {
					return nil, errors.New("只能配置一个默认项目（default=true 或 defaultProject）")
				}
				defaultCode = item.Code
			}
		}
	}
	if defaultCode == "" {
		defaultCode = registry.Projects[0].Code
	}
	def, ok := registry.byCode[defaultCode]
	if !ok {
		return nil, fmt.Errorf("默认项目不存在：%s", defaultCode)
	}
	if !def.IsEnabled() {
		return nil, fmt.Errorf("默认项目 %s 不能停用", def.Code)
	}
	registry.DefaultCode = defaultCode
	for index := range registry.Projects {
		registry.Projects[index].Default = registry.Projects[index].Code == defaultCode
	}
	return registry, nil
}

// Load 从 JSON 文件加载项目配置；文件不存在时回退内置默认配置（保持单项目默认行为）。
func Load(path string) (*Registry, error) {
	if strings.TrimSpace(path) == "" {
		path = DefaultPath
	}
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return fallbackRegistry(), nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取项目配置失败 %s：%w", path, err)
	}
	var file ConfigFile
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, fmt.Errorf("解析项目配置失败 %s：%w", path, err)
	}
	return newRegistry(&file)
}

// EnabledProjects 返回启用中的项目（按配置顺序）。
func (r *Registry) EnabledProjects() []*Project {
	result := make([]*Project, 0, len(r.Projects))
	for _, item := range r.Projects {
		if item.IsEnabled() {
			result = append(result, item)
		}
	}
	return result
}

// Default 返回默认项目。
func (r *Registry) Default() *Project {
	if r == nil {
		return fallbackProject()
	}
	return r.byCode[r.DefaultCode]
}

// Lookup 按项目标识 / 移动端标识 / 项目名称（管理台名称或移动端名称）解析项目。
// 找不到返回 nil；停用项目仍可解析，由调用方决定是否拒绝。
func (r *Registry) Lookup(input string) *Project {
	value := strings.ToLower(strings.TrimSpace(input))
	if value == "" || r == nil {
		return nil
	}
	if p, ok := r.byCode[value]; ok {
		return p
	}
	if p, ok := r.byKey[value]; ok {
		return p
	}
	if p, ok := r.byName[value]; ok {
		return p
	}
	return nil
}

// ResolveActive 解析可用项目（存在且启用）；找不到或停用返回 nil。
func (r *Registry) ResolveActive(input string) *Project {
	p := r.Lookup(input)
	if p == nil || !p.IsEnabled() {
		return nil
	}
	return p
}

// PublicList 导出给前端的项目配置（只包含启用项目）。
func (r *Registry) PublicList() PublicProjects {
	projects := make([]Public, 0, len(r.Projects))
	for _, item := range r.EnabledProjects() {
		disabled := item.Features.DisabledModules
		if disabled == nil {
			disabled = make([]string, 0)
		}
		projects = append(projects, Public{
			Code:            item.Code,
			Name:            item.Name,
			AdminName:       item.AdminName(),
			MobileName:      item.EffectiveMobileName(),
			Default:         item.Code == r.DefaultCode,
			MobileKey:       item.Mobile.MobileKey(item.Code),
			MobileEnabled:   item.Mobile.IsEnabled(),
			MobileEntry:     item.Mobile.Entry,
			DisabledModules: disabled,
		})
	}
	return PublicProjects{DefaultProject: r.DefaultCode, Projects: projects}
}

/* ----------------------------- 全局注册表与上下文 ----------------------------- */

var (
	mu       sync.RWMutex
	registry = fallbackRegistry()
)

type contextKey struct{}

// SetRegistry 设置进程级项目注册表（启动时加载配置后调用）。
func SetRegistry(next *Registry) {
	if next == nil {
		return
	}
	mu.Lock()
	registry = next
	mu.Unlock()
}

// Current 返回当前进程使用的项目注册表。
func Current() *Registry {
	mu.RLock()
	defer mu.RUnlock()
	return registry
}

// WithContext 把解析后的项目写入请求上下文。
func WithContext(ctx context.Context, p *Project) context.Context {
	if p == nil {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, p)
}

// FromContext 读取请求上下文中的项目；未设置时返回 nil。
func FromContext(ctx context.Context) *Project {
	if ctx == nil {
		return nil
	}
	if value, ok := ctx.Value(contextKey{}).(*Project); ok && value != nil {
		return value
	}
	return nil
}

// Effective 返回请求上下文中的项目；测试或未经过中间件的调用回退默认项目。
func Effective(ctx context.Context) *Project {
	if p := FromContext(ctx); p != nil {
		return p
	}
	return Current().Default()
}

// Code 返回请求上下文对应的项目标识（数据层隔离统一使用它）。
func Code(ctx context.Context) string {
	if p := FromContext(ctx); p != nil {
		return p.Code
	}
	if def := Current().Default(); def != nil {
		return def.Code
	}
	return "chuneng2"
}

// ModuleDisabled 请求上下文对应项目是否隐藏某功能模块。
func ModuleDisabled(ctx context.Context, module string) bool {
	p := FromContext(ctx)
	if p == nil {
		return false
	}
	return p.ModuleDisabled(module)
}
