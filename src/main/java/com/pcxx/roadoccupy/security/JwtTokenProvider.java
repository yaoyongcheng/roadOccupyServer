package com.pcxx.roadoccupy.security;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.security.SecureRandom;
import java.time.LocalDateTime;
import java.time.ZoneId;
import java.util.Base64;
import java.util.Date;

import javax.annotation.PostConstruct;

import org.springframework.stereotype.Component;

import com.pcxx.roadoccupy.config.AppProperties;

import io.jsonwebtoken.Claims;
import io.jsonwebtoken.Jwts;
import io.jsonwebtoken.SignatureAlgorithm;
import io.jsonwebtoken.security.Keys;

/**
 * 访问令牌（JWT，短时效）与刷新令牌（不透明随机串，服务端存摘要）的签发工具。
 */
@Component
public class JwtTokenProvider {

    private final AppProperties properties;
    private final SecureRandom random = new SecureRandom();
    private byte[] keyBytes;

    public JwtTokenProvider(AppProperties properties) {
        this.properties = properties;
    }

    @PostConstruct
    void init() {
        String secret = properties.getJwt().getSecret();
        if (secret == null || secret.getBytes(StandardCharsets.UTF_8).length < 32) {
            throw new IllegalStateException("app.jwt.secret 长度必须不少于 32 字节");
        }
        this.keyBytes = secret.getBytes(StandardCharsets.UTF_8);
    }

    public String createAccessToken(UserPrincipal principal) {
        Date now = new Date();
        Date expiry = new Date(now.getTime() + properties.getJwt().getAccessTokenDays() * 86_400_000L);
        return Jwts.builder()
                .setSubject(String.valueOf(principal.getId()))
                .setIssuer(properties.getJwt().getIssuer())
                .claim("account", principal.getAccount())
                .claim("role", principal.getRole().name())
                .claim("name", principal.getName())
                .setIssuedAt(now)
                .setExpiration(expiry)
                .signWith(Keys.hmacShaKeyFor(keyBytes), SignatureAlgorithm.HS256)
                .compact();
    }

    public Claims parse(String token) {
        return Jwts.parserBuilder()
                .setSigningKey(Keys.hmacShaKeyFor(keyBytes))
                .build()
                .parseClaimsJws(token)
                .getBody();
    }

    public long accessTokenSeconds() {
        return properties.getJwt().getAccessTokenDays() * 86_400L;
    }

    /** 生成刷新令牌原文，只返回给客户端一次，服务端仅保存 SHA-256 摘要。 */
    public String newRefreshToken() {
        byte[] bytes = new byte[36];
        random.nextBytes(bytes);
        return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
    }

    public LocalDateTime refreshTokenExpiry() {
        return LocalDateTime.now().plusDays(properties.getJwt().getRefreshTokenDays());
    }

    public String hash(String token) {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            byte[] hashed = digest.digest(token.getBytes(StandardCharsets.UTF_8));
            StringBuilder sb = new StringBuilder(hashed.length * 2);
            for (byte b : hashed) {
                sb.append(String.format("%02x", b));
            }
            return sb.toString();
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("SHA-256 不可用", e);
        }
    }

    public static LocalDateTime toLocalDateTime(Date date) {
        return LocalDateTime.ofInstant(date.toInstant(), ZoneId.systemDefault());
    }
}
