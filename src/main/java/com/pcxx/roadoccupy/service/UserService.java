package com.pcxx.roadoccupy.service;

import java.time.LocalDateTime;

import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import com.pcxx.roadoccupy.common.ApiException;
import com.pcxx.roadoccupy.common.ErrorCode;
import com.pcxx.roadoccupy.domain.entity.User;
import com.pcxx.roadoccupy.dto.ProfileUpdateRequest;
import com.pcxx.roadoccupy.repository.UserRepository;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.vo.UserVO;

/** 个人中心。 */
@Service
public class UserService {

    private final UserRepository userRepository;

    public UserService(UserRepository userRepository) {
        this.userRepository = userRepository;
    }

    @Transactional(readOnly = true)
    public UserVO profile(UserPrincipal principal) {
        return AuthService.toUserVO(require(principal.getId()));
    }

    @Transactional
    public UserVO updateProfile(UserPrincipal principal, ProfileUpdateRequest request) {
        User user = require(principal.getId());
        user.setName(request.getName().trim());
        user.setUnit(request.getUnit().trim());
        user.setPhone(request.getPhone().trim());
        user.setUpdatedAt(LocalDateTime.now());
        userRepository.save(user);
        return AuthService.toUserVO(user);
    }

    private User require(Long id) {
        return userRepository.findById(id)
                .orElseThrow(() -> new ApiException(ErrorCode.NOT_FOUND, "用户不存在"));
    }
}
