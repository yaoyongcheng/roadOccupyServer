package com.pcxx.roadoccupy.service;

import java.time.LocalDateTime;
import java.util.List;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import com.pcxx.roadoccupy.common.ApiException;
import com.pcxx.roadoccupy.common.ErrorCode;
import com.pcxx.roadoccupy.domain.entity.RefreshToken;
import com.pcxx.roadoccupy.domain.entity.User;
import com.pcxx.roadoccupy.dto.LoginRequest;
import com.pcxx.roadoccupy.repository.RefreshTokenRepository;
import com.pcxx.roadoccupy.repository.UserRepository;
import com.pcxx.roadoccupy.security.JwtTokenProvider;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.vo.LoginVO;
import com.pcxx.roadoccupy.vo.UserVO;

/** 登录、刷新令牌轮换、登出。 */
@Service
public class AuthService {

    private static final Logger log = LoggerFactory.getLogger(AuthService.class);

    private final UserRepository userRepository;
    private final RefreshTokenRepository refreshTokenRepository;
    private final PasswordEncoder passwordEncoder;
    private final JwtTokenProvider tokenProvider;

    public AuthService(UserRepository userRepository, RefreshTokenRepository refreshTokenRepository,
            PasswordEncoder passwordEncoder, JwtTokenProvider tokenProvider) {
        this.userRepository = userRepository;
        this.refreshTokenRepository = refreshTokenRepository;
        this.passwordEncoder = passwordEncoder;
        this.tokenProvider = tokenProvider;
    }

    @Transactional
    public LoginVO login(LoginRequest request) {
        User user = userRepository.findByAccount(request.getAccount().trim())
                .orElseThrow(() -> new ApiException(ErrorCode.BAD_CREDENTIALS));
        if (!user.isEnabled()) {
            throw new ApiException(ErrorCode.FORBIDDEN, "账号已停用，请联系场保部");
        }
        if (!passwordEncoder.matches(request.getPassword(), user.getPasswordHash())) {
            throw new ApiException(ErrorCode.BAD_CREDENTIALS);
        }
        if (request.getRole() != null && request.getRole() != user.getRole()) {
            throw new ApiException(ErrorCode.FORBIDDEN, "账号与所选角色不匹配，请重新选择身份");
        }
        log.info("用户登录成功 userId={} role={}", user.getId(), user.getRole());
        return issueTokens(user);
    }

    @Transactional
    public LoginVO refresh(String rawToken) {
        String hash = tokenProvider.hash(rawToken);
        RefreshToken stored = refreshTokenRepository.findByTokenHash(hash)
                .orElseThrow(() -> new ApiException(ErrorCode.UNAUTHORIZED, "刷新令牌无效，请重新登录"));
        if (stored.isRevoked() || stored.getExpiresAt().isBefore(LocalDateTime.now())) {
            throw new ApiException(ErrorCode.UNAUTHORIZED, "刷新令牌已失效，请重新登录");
        }
        User user = userRepository.findById(stored.getUserId())
                .filter(User::isEnabled)
                .orElseThrow(() -> new ApiException(ErrorCode.UNAUTHORIZED, "账号不存在或已停用"));
        // 轮换：旧令牌立即失效，防止重放
        stored.setRevoked(true);
        refreshTokenRepository.save(stored);
        return issueTokens(user);
    }

    @Transactional
    public void logout(UserPrincipal principal) {
        if (principal == null) {
            // 登出是幂等操作：令牌已过期或未携带时无需吊销，由客户端清除本地状态即可
            log.debug("登出请求未携带有效令牌，按幂等处理直接返回成功");
            return;
        }
        List<RefreshToken> tokens = refreshTokenRepository.findByUserIdAndRevokedFalse(principal.getId());
        for (RefreshToken token : tokens) {
            token.setRevoked(true);
        }
        refreshTokenRepository.saveAll(tokens);
        log.info("用户登出 userId={}", principal.getId());
    }

    @Transactional(readOnly = true)
    public UserVO me(UserPrincipal principal) {
        User user = userRepository.findById(principal.getId())
                .orElseThrow(() -> new ApiException(ErrorCode.UNAUTHORIZED, "账号不存在"));
        return toUserVO(user);
    }

    private LoginVO issueTokens(User user) {
        UserPrincipal principal = UserPrincipal.of(user);
        String accessToken = tokenProvider.createAccessToken(principal);
        String refreshToken = tokenProvider.newRefreshToken();

        RefreshToken entity = new RefreshToken();
        entity.setUserId(user.getId());
        entity.setTokenHash(tokenProvider.hash(refreshToken));
        entity.setExpiresAt(tokenProvider.refreshTokenExpiry());
        entity.setRevoked(false);
        entity.setCreatedAt(LocalDateTime.now());
        refreshTokenRepository.save(entity);

        return LoginVO.builder()
                .tokenType("Bearer")
                .accessToken(accessToken)
                .refreshToken(refreshToken)
                .expiresIn(tokenProvider.accessTokenSeconds())
                .user(toUserVO(user))
                .build();
    }

    public static UserVO toUserVO(User user) {
        return UserVO.builder()
                .id(user.getId())
                .account(user.getAccount())
                .name(user.getName())
                .unit(user.getUnit())
                .phone(user.getPhone())
                .title(user.getTitle())
                .role(user.getRole())
                .roleLabel(user.getRole().getLabel())
                .build();
    }
}
