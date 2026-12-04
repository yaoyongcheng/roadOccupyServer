package com.pcxx.roadoccupy.web;

import javax.validation.Valid;

import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import com.pcxx.roadoccupy.common.ApiResponse;
import com.pcxx.roadoccupy.dto.ProfileUpdateRequest;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.service.UserService;
import com.pcxx.roadoccupy.vo.UserVO;

import io.swagger.v3.oas.annotations.Operation;
import io.swagger.v3.oas.annotations.tags.Tag;

@Tag(name = "个人中心")
@RestController
@RequestMapping("/api/profile")
public class ProfileController {

    private final UserService userService;

    public ProfileController(UserService userService) {
        this.userService = userService;
    }

    @Operation(summary = "查看个人信息")
    @GetMapping
    public ApiResponse<UserVO> profile(@AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(userService.profile(principal));
    }

    @Operation(summary = "修改姓名 / 单位 / 电话")
    @PutMapping
    public ApiResponse<UserVO> update(@Valid @RequestBody ProfileUpdateRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(userService.updateProfile(principal, request));
    }
}
