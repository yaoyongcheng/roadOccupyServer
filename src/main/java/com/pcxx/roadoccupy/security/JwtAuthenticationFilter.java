package com.pcxx.roadoccupy.security;

import java.io.IOException;

import javax.servlet.FilterChain;
import javax.servlet.ServletException;
import javax.servlet.http.HttpServletRequest;
import javax.servlet.http.HttpServletResponse;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.web.authentication.WebAuthenticationDetailsSource;
import org.springframework.stereotype.Component;
import org.springframework.util.StringUtils;
import org.springframework.web.filter.OncePerRequestFilter;

import com.pcxx.roadoccupy.domain.entity.User;
import com.pcxx.roadoccupy.repository.UserRepository;

import io.jsonwebtoken.Claims;
import io.jsonwebtoken.ExpiredJwtException;
import io.jsonwebtoken.JwtException;

/**
 * 解析 Authorization: Bearer &lt;accessToken&gt;，校验通过后写入 SecurityContext。
 * <p>
 * 令牌缺失、无效、过期或账号被停用时只记录失败原因、不在此处直接返回，
 * 由授权链拒绝后交给 {@link RestAuthenticationEntryPoint} 输出统一的 401 提示。
 */
@Component
public class JwtAuthenticationFilter extends OncePerRequestFilter {

    private static final Logger log = LoggerFactory.getLogger(JwtAuthenticationFilter.class);
    private static final String PREFIX = "Bearer ";

    private final JwtTokenProvider tokenProvider;
    private final UserRepository userRepository;

    public JwtAuthenticationFilter(JwtTokenProvider tokenProvider, UserRepository userRepository) {
        this.tokenProvider = tokenProvider;
        this.userRepository = userRepository;
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
            throws ServletException, IOException {
        String header = request.getHeader("Authorization");
        if (!StringUtils.hasText(header) || !header.startsWith(PREFIX)) {
            AuthFailure.mark(request, AuthFailure.MISSING);
            chain.doFilter(request, response);
            return;
        }
        if (SecurityContextHolder.getContext().getAuthentication() != null) {
            chain.doFilter(request, response);
            return;
        }

        String token = header.substring(PREFIX.length()).trim();
        if (!StringUtils.hasText(token)) {
            AuthFailure.mark(request, AuthFailure.MISSING);
            chain.doFilter(request, response);
            return;
        }
        try {
            Claims claims = tokenProvider.parse(token);
            Long userId = Long.valueOf(claims.getSubject());
            User user = userRepository.findById(userId).orElse(null);
            if (user == null || !user.isEnabled()) {
                AuthFailure.mark(request, AuthFailure.DISABLED);
                log.debug("访问令牌对应账号不存在或已停用 userId={}", userId);
            } else {
                UserPrincipal principal = UserPrincipal.of(user);
                UsernamePasswordAuthenticationToken authentication =
                        new UsernamePasswordAuthenticationToken(principal, null, principal.getAuthorities());
                authentication.setDetails(new WebAuthenticationDetailsSource().buildDetails(request));
                SecurityContextHolder.getContext().setAuthentication(authentication);
            }
        } catch (ExpiredJwtException ex) {
            AuthFailure.mark(request, AuthFailure.EXPIRED);
            log.debug("访问令牌已过期：{}", ex.getMessage());
            SecurityContextHolder.clearContext();
        } catch (JwtException | IllegalArgumentException ex) {
            AuthFailure.mark(request, AuthFailure.INVALID);
            log.debug("访问令牌无效：{}", ex.getMessage());
            SecurityContextHolder.clearContext();
        }
        chain.doFilter(request, response);
    }
}
