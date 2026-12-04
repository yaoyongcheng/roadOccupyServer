package com.pcxx.roadoccupy.config;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.HttpMethod;
import org.springframework.security.config.annotation.method.configuration.EnableGlobalMethodSecurity;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.http.SessionCreationPolicy;
import org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.UsernamePasswordAuthenticationFilter;

import com.pcxx.roadoccupy.security.JwtAuthenticationFilter;
import com.pcxx.roadoccupy.security.RestAccessDeniedHandler;
import com.pcxx.roadoccupy.security.RestAuthenticationEntryPoint;

/**
 * 无状态 JWT 安全配置。
 * <p>
 * 除登录、登出、刷新令牌三个认证流程接口外，所有业务接口都必须携带有效访问令牌；
 * 健康检查、Actuator 与 Swagger 属运维/联调端点，保留公开访问。
 */
@Configuration
@EnableGlobalMethodSecurity(prePostEnabled = true)
public class SecurityConfig {

    /** 仅认证流程自身与运维端点放行，其余接口一律要求令牌。 */
    private static final String[] PUBLIC_PATHS = {
            // 登录：换取令牌，必然不能要求令牌
            "/api/auth/login",
            // 登出：幂等设计，无有效令牌时直接返回成功，避免前端因令牌过期而卡在登出页
            "/api/auth/logout",
            // 刷新：凭证是 body 里的 refreshToken（服务端存摘要并一次性轮换），不能用 accessToken 自证
            "/api/auth/refresh",
            // 运维探针与接口文档
            "/api/health",
            "/api/ready",
            "/actuator/health",
            "/actuator/info",
            "/v3/api-docs/**",
            "/swagger-ui/**",
            "/swagger-ui.html",
            "/error"
    };

    @Bean
    public PasswordEncoder passwordEncoder() {
        return new BCryptPasswordEncoder();
    }

    @Bean
    public SecurityFilterChain securityFilterChain(HttpSecurity http,
            JwtAuthenticationFilter jwtAuthenticationFilter,
            RestAuthenticationEntryPoint authenticationEntryPoint,
            RestAccessDeniedHandler accessDeniedHandler) throws Exception {
        http.csrf().disable()
                .cors().and()
                .formLogin().disable()
                .httpBasic().disable()
                .sessionManagement().sessionCreationPolicy(SessionCreationPolicy.STATELESS).and()
                .exceptionHandling()
                .authenticationEntryPoint(authenticationEntryPoint)
                .accessDeniedHandler(accessDeniedHandler).and()
                .authorizeRequests()
                .antMatchers(HttpMethod.OPTIONS, "/**").permitAll()
                .antMatchers(PUBLIC_PATHS).permitAll()
                .anyRequest().authenticated().and()
                .addFilterBefore(jwtAuthenticationFilter, UsernamePasswordAuthenticationFilter.class);
        return http.build();
    }
}
