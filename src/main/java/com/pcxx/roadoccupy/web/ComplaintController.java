package com.pcxx.roadoccupy.web;

import javax.validation.Valid;

import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import com.pcxx.roadoccupy.common.ApiResponse;
import com.pcxx.roadoccupy.common.PageResult;
import com.pcxx.roadoccupy.domain.enums.ComplaintStatus;
import com.pcxx.roadoccupy.dto.ComplaintReplyRequest;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.service.ComplaintService;
import com.pcxx.roadoccupy.vo.ComplaintVO;

import io.swagger.v3.oas.annotations.Operation;
import io.swagger.v3.oas.annotations.tags.Tag;

@Tag(name = "现场投诉", description = "劳务提交与查看，管理员回复")
@RestController
@RequestMapping("/api/complaints")
public class ComplaintController {

    private final ComplaintService complaintService;

    public ComplaintController(ComplaintService complaintService) {
        this.complaintService = complaintService;
    }

    @Operation(summary = "投诉列表（劳务只看本人，管理员看全部）")
    @GetMapping
    public ApiResponse<PageResult<ComplaintVO>> list(@AuthenticationPrincipal UserPrincipal principal,
            @RequestParam(required = false) ComplaintStatus status,
            @RequestParam(required = false, defaultValue = "0") int page,
            @RequestParam(required = false, defaultValue = "20") int size) {
        return ApiResponse.ok(complaintService.list(principal, status, page, size));
    }

    @Operation(summary = "投诉详情")
    @GetMapping("/{id}")
    public ApiResponse<ComplaintVO> detail(@PathVariable Long id,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(complaintService.detail(id, principal));
    }

    @Operation(summary = "管理员回复投诉（仅待回复状态）")
    @PreAuthorize("hasRole('MANAGER')")
    @PostMapping("/{id}/reply")
    public ApiResponse<ComplaintVO> reply(@PathVariable Long id,
            @Valid @RequestBody ComplaintReplyRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(complaintService.reply(id, request.getOpinion(), principal));
    }
}
