// Package config 读取与 Java 侧 application.yml 同名的配置项（环境变量优先，缺省值一致）。
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Jwt struct {
	Secret           string
	AccessTokenDays  int
	RefreshTokenDays int
	Issuer           string
}

type Occupy struct {
	Deadline               string
	ApplyDaysAhead         int
	MaxSegments            int
	MaxSubmitSegments      int
	MinSegmentMeters       int
	ConflictOverlapMinutes int
	MaxPhotos              int
}

type Cors struct {
	AllowedOrigins []string
	MaxAgeSeconds  int64
}

type Integration struct {
	EncKey                   string
	MapSystemCode            string
	MapAPIBase               string
	MapAuthBase              string
	MapProjectID             string
	MapVersionID             int64
	MapCacheSeconds          int64
	MapFailureCooldownSecond int64
}

// MapEditor 内嵌的「工地数字地图管理云平台」编辑器配置。
// 管理台「地图管理」通过跳转链接免登录进入编辑器，账号密码只保存在服务端。
type MapEditor struct {
	BaseURL     string
	AuthBaseURL string
	Account     string
	Password    string
	EntryPath   string
}

type Config struct {
	ServerPort int
	DBHost     string
	DBPort     int
	DBName     string
	DBUsername string
	DBPassword string

	Jwt         Jwt
	Occupy      Occupy
	Cors        Cors
	Integration Integration
	MapEditor   MapEditor

	// ProjectConfigPath 多项目配置文件路径（项目标识、名称、默认归属与移动端关联关系）。
	ProjectConfigPath string
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if value, ok := os.LookupEnv(key); ok && strings.TrimSpace(value) != "" {
		if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
			return parsed
		}
	}
	return fallback
}

func envInt64(key string, fallback int64) int64 {
	if value, ok := os.LookupEnv(key); ok && strings.TrimSpace(value) != "" {
		if parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
			return parsed
		}
	}
	return fallback
}

// Load 读取配置并做启动期校验（与 Java 侧 JwtTokenProvider.init 一致）。
func Load() (*Config, error) {
	cfg := &Config{
		ServerPort: envInt("SERVER_PORT", 8080),
		DBHost:     env("DB_HOST", "localhost"),
		DBPort:     envInt("DB_PORT", 3306),
		DBName:     env("DB_NAME", "road_occupy"),
		DBUsername: env("DB_USERNAME", "root"),
		DBPassword: env("DB_PASSWORD", "root"),
		Jwt: Jwt{
			Secret:           env("JWT_SECRET", "pcxx-road-occupy-dev-secret-key-please-change-in-production"),
			AccessTokenDays:  envInt("JWT_ACCESS_DAYS", 30),
			RefreshTokenDays: envInt("JWT_REFRESH_DAYS", 30),
			Issuer:           env("JWT_ISSUER", "road-occupy"),
		},
		Occupy: Occupy{
			Deadline:               env("OCCUPY_DEADLINE", "15:30"),
			ApplyDaysAhead:         envInt("OCCUPY_APPLY_DAYS_AHEAD", 0),
			MaxSegments:            envInt("OCCUPY_MAX_SEGMENTS", 8),
			MaxSubmitSegments:      envInt("OCCUPY_MAX_SUBMIT_SEGMENTS", 8),
			MinSegmentMeters:       envInt("OCCUPY_MIN_SEGMENT_METERS", 10),
			ConflictOverlapMinutes: envInt("OCCUPY_CONFLICT_OVERLAP_MINUTES", 0),
			MaxPhotos:              envInt("OCCUPY_MAX_PHOTOS", 3),
		},
		Cors: Cors{
			AllowedOrigins: splitList(env("CORS_ALLOWED_ORIGINS",
				"http://localhost:5173,http://127.0.0.1:5173,http://localhost:4173,http://127.0.0.1:4173")),
			MaxAgeSeconds: envInt64("CORS_MAX_AGE_SECONDS", 3600),
		},
		Integration: Integration{
			EncKey:                   env("INTEGRATION_ENC_KEY", "pcxx-road-occupy-integration-dev-key-please-change"),
			MapSystemCode:            env("INTEGRATION_MAP_SYSTEM_CODE", "CHUNENG_MAP"),
			MapAPIBase:               env("INTEGRATION_MAP_API_BASE", "http://115.159.67.12:8088"),
			MapAuthBase:              env("INTEGRATION_MAP_AUTH_BASE", "http://115.159.67.12:8081"),
			MapProjectID:             env("INTEGRATION_MAP_PROJECT_ID", "P000000086"),
			MapVersionID:             envInt64("INTEGRATION_MAP_VERSION_ID", 166),
			MapCacheSeconds:          envInt64("INTEGRATION_MAP_CACHE_SECONDS", 600),
			MapFailureCooldownSecond: envInt64("INTEGRATION_MAP_FAILURE_COOLDOWN", 60),
		},
		MapEditor: MapEditor{
			BaseURL:     env("MAP_EDITOR_BASE_URL", "http://115.159.67.12:8080"),
			AuthBaseURL: env("MAP_EDITOR_AUTH_BASE_URL", "http://115.159.67.12:8081"),
			Account:     env("MAP_EDITOR_ACCOUNT", "super_admin"),
			Password:    env("MAP_EDITOR_PASSWORD", "Zj@2025#"),
			EntryPath:   env("MAP_EDITOR_ENTRY_PATH", "/map-locator"),
		},
		ProjectConfigPath: env("PROJECT_CONFIG_PATH", "config/projects.json"),
	}
	if len([]byte(cfg.Jwt.Secret)) < 32 {
		return nil, errors.New("app.jwt.secret 长度必须不少于 32 字节")
	}
	if strings.TrimSpace(cfg.Integration.EncKey) == "" {
		return nil, errors.New("app.integration.enc-key 未配置，外部凭据无法加解密")
	}
	return cfg, nil
}

func splitList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// DSN 生成 MySQL 连接串：parseTime 让 DATE/DATETIME 直接扫成 time.Time。
func (c *Config) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&collation=utf8mb4_general_ci&parseTime=true&loc=Local&timeout=10s&readTimeout=30s&writeTimeout=30s",
		c.DBUsername, c.DBPassword, c.DBHost, c.DBPort, c.DBName)
}
