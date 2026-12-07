package com.pcxx.roadoccupy.web;

import javax.validation.Valid;

import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import com.pcxx.roadoccupy.common.ApiException;
import com.pcxx.roadoccupy.common.ApiResponse;
import com.pcxx.roadoccupy.dto.CredentialSaveRequest;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.service.CredentialService;
import com.pcxx.roadoccupy.vo.CredentialSecretVO;
import com.pcxx.roadoccupy.vo.CredentialVO;

import io.swagger.v3.oas.annotations.Operation;
import io.swagger.v3.oas.annotations.tags.Tag;

/**
 * 外部系统集成凭据。
 * <p>
 * 仅项目管理人员可用；凭据写入即加密，默认读取只返回掩码，
 * 只有显式 {@code reveal=true} 才解密返回，且服务端会记审计日志。
 */
@Tag(name = "外部系统集成", description = "仅项目管理人员可用")
@RestController
@RequestMapping("/api/integrations")
@PreAuthorize("hasRole('MANAGER')")
public class IntegrationController {

    private final CredentialService credentialService;

    public IntegrationController(CredentialService credentialService) {
        this.credentialService = credentialService;
    }

    @Operation(summary = "写入/更新外部系统凭据（加密落库，响应不含明文）")
    @PutMapping("/credentials/{systemCode}")
    public ApiResponse<CredentialVO> save(@PathVariable String systemCode,
            @Valid @RequestBody CredentialSaveRequest request,
            @AuthenticationPrincipal UserPrincipal user) {
        return ApiResponse.ok(credentialService.save(systemCode, request, user.getAccount()));
    }

    @Operation(summary = "查询凭据状态（账号掩码，不返回密码）")
    @GetMapping("/credentials/{systemCode}")
    public ApiResponse<CredentialVO> status(@PathVariable String systemCode) {
        return ApiResponse.ok(credentialService.status(systemCode));
    }

    @Operation(summary = "按需解密读取凭据（需显式 reveal=true，服务端记审计日志）")
    @GetMapping("/credentials/{systemCode}/secret")
    public ApiResponse<CredentialSecretVO> reveal(@PathVariable String systemCode,
            @RequestParam(name = "reveal", defaultValue = "false") boolean reveal,
            @AuthenticationPrincipal UserPrincipal user) {
        if (!reveal) {
            // 默认不返回明文：避免误打开页面或随手请求就把账号密码带走
            throw ApiException.invalid("读取明文凭据必须显式传入 reveal=true");
        }
        return ApiResponse.ok(credentialService.resolve(systemCode, user.getAccount(), "api-reveal"));
    }
}
