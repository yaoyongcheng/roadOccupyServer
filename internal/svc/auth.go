// Package svc 承载业务逻辑，行为与 Java 侧 service/*.java 逐条对齐。
package svc

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"roadoccupy.local/server/internal/config"
	"roadoccupy.local/server/internal/core"
)

// TokenFailure 令牌校验失败的具体原因，用于 401 文案分流。
type TokenFailure int

const (
	TokenOK TokenFailure = iota
	TokenMissing
	TokenExpired
	TokenInvalid
)

// JwtProvider 对应 Java 的 JwtTokenProvider：
// 访问令牌是 HS256 JWT，刷新令牌是不透明随机串（只存 SHA-256 摘要）。
type JwtProvider struct {
	secret           []byte
	accessTokenDays  int
	refreshTokenDays int
	issuer           string
}

func NewJwtProvider(cfg *config.Config) *JwtProvider {
	return &JwtProvider{
		secret:           []byte(cfg.Jwt.Secret),
		accessTokenDays:  cfg.Jwt.AccessTokenDays,
		refreshTokenDays: cfg.Jwt.RefreshTokenDays,
		issuer:           cfg.Jwt.Issuer,
	}
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ,omitempty"`
}

type jwtClaims struct {
	Sub     string `json:"sub"`
	Iss     string `json:"iss"`
	Account string `json:"account,omitempty"`
	Role    string `json:"role,omitempty"`
	Name    string `json:"name,omitempty"`
	Iat     int64  `json:"iat"`
	Exp     int64  `json:"exp"`
}

func b64encode(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

func b64decode(value string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(value)
}

func (p *JwtProvider) CreateAccessToken(principal *core.Principal) (string, error) {
	now := time.Now()
	claims := jwtClaims{
		Sub:     strconv.FormatInt(principal.ID, 10),
		Iss:     p.issuer,
		Account: principal.Account,
		Role:    string(principal.Role),
		Name:    principal.Name,
		Iat:     now.Unix(),
		Exp:     now.Add(time.Duration(p.accessTokenDays) * 24 * time.Hour).Unix(),
	}
	headerJSON, err := json.Marshal(jwtHeader{Alg: "HS256"})
	if err != nil {
		return "", err
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signingInput := b64encode(headerJSON) + "." + b64encode(claimsJSON)
	mac := hmac.New(sha256.New, p.secret)
	mac.Write([]byte(signingInput))
	return signingInput + "." + b64encode(mac.Sum(nil)), nil
}

// Parse 校验签名与有效期，返回用户 id 与订阅声明。
func (p *JwtProvider) Parse(token string) (int64, *jwtClaims, TokenFailure) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0, nil, TokenInvalid
	}
	headerBytes, err := b64decode(parts[0])
	if err != nil {
		return 0, nil, TokenInvalid
	}
	var header jwtHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil || !strings.EqualFold(header.Alg, "HS256") {
		return 0, nil, TokenInvalid
	}
	mac := hmac.New(sha256.New, p.secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	expected := mac.Sum(nil)
	actual, err := b64decode(parts[2])
	if err != nil || subtle.ConstantTimeCompare(expected, actual) != 1 {
		return 0, nil, TokenInvalid
	}
	claimsBytes, err := b64decode(parts[1])
	if err != nil {
		return 0, nil, TokenInvalid
	}
	var claims jwtClaims
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return 0, nil, TokenInvalid
	}
	if claims.Exp > 0 && time.Now().Unix() >= claims.Exp {
		return 0, nil, TokenExpired
	}
	userID, err := strconv.ParseInt(claims.Sub, 10, 64)
	if err != nil {
		return 0, nil, TokenInvalid
	}
	return userID, &claims, TokenOK
}

func (p *JwtProvider) AccessTokenSeconds() int64 {
	return int64(p.accessTokenDays) * 86400
}

// NewRefreshToken 生成刷新令牌原文（36 字节随机数的 base64url），服务端只存摘要。
func (p *JwtProvider) NewRefreshToken() (string, error) {
	bytes := make([]byte, 36)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func (p *JwtProvider) RefreshTokenExpiry() time.Time {
	return time.Now().AddDate(0, 0, p.refreshTokenDays)
}

// HashToken 刷新令牌摘要（SHA-256 十六进制小写）。
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// VerifyPassword 校验 BCrypt 密码（与 Spring BCryptPasswordEncoder 同一算法）。
func VerifyPassword(hash, plain string) bool {
	if hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// HashPassword 生成 BCrypt 密码哈希（管理台新增账号 / 重置密码用，与存量账号同一算法与成本）。
func HashPassword(plain string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

var errNoUser = errors.New("账号不存在")

func tokenFailureCode(failure TokenFailure) core.ErrorCode {
	switch failure {
	case TokenMissing:
		return core.CodeUnauthorized
	case TokenExpired:
		return core.CodeTokenExpired
	default:
		return core.CodeTokenInvalid
	}
}

func parseBearer(header string) (string, bool) {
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

func describeTokenFailure(failure TokenFailure) string {
	switch failure {
	case TokenMissing:
		return "未携带访问令牌"
	case TokenExpired:
		return "访问令牌已过期"
	default:
		return fmt.Sprintf("访问令牌无效")
	}
}
