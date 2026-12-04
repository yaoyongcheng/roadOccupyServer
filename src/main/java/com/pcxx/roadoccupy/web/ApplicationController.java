package com.pcxx.roadoccupy.web;

import java.time.LocalDate;
import java.util.List;

import javax.validation.Valid;

import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import com.pcxx.roadoccupy.common.ApiResponse;
import com.pcxx.roadoccupy.common.PageResult;
import com.pcxx.roadoccupy.domain.enums.AppStatus;
import com.pcxx.roadoccupy.dto.ApplicationSaveRequest;
import com.pcxx.roadoccupy.dto.ApprovalRequest;
import com.pcxx.roadoccupy.dto.ComplaintCreateRequest;
import com.pcxx.roadoccupy.dto.ManagerEditApproveRequest;
import com.pcxx.roadoccupy.dto.RejectRequest;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.service.ApplicationService;
import com.pcxx.roadoccupy.service.ComplaintService;
import com.pcxx.roadoccupy.vo.ApplicationDetailVO;
import com.pcxx.roadoccupy.vo.ApplicationSummaryVO;
import com.pcxx.roadoccupy.vo.ComplaintVO;
import com.pcxx.roadoccupy.vo.ConflictHitVO;

import io.swagger.v3.oas.annotations.Operation;
import io.swagger.v3.oas.annotations.tags.Tag;

@Tag(name = "占道申请", description = "劳务端申请 / 场保部审批 / 管理员修改与取消")
@RestController
@RequestMapping("/api/applications")
public class ApplicationController {

    private final ApplicationService applicationService;
    private final ComplaintService complaintService;

    public ApplicationController(ApplicationService applicationService, ComplaintService complaintService) {
        this.applicationService = applicationService;
        this.complaintService = complaintService;
    }

    @Operation(summary = "申请列表（劳务只看本人，管理员看全部）")
    @GetMapping
    public ApiResponse<PageResult<ApplicationSummaryVO>> list(
            @AuthenticationPrincipal UserPrincipal principal,
            @RequestParam(required = false) List<AppStatus> status,
            @RequestParam(required = false) String keyword,
            @RequestParam(required = false) String occupyType,
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate date,
            @RequestParam(required = false, defaultValue = "ALL") String dateScope,
            @RequestParam(required = false, defaultValue = "0") int page,
            @RequestParam(required = false, defaultValue = "20") int size,
            @RequestParam(required = false, defaultValue = "UPDATED_DESC") String sort) {
        return ApiResponse.ok(applicationService.list(principal, status, keyword, occupyType, date, dateScope,
                page, size, sort));
    }

    @Operation(summary = "新建申请（submit=true 直接提交，否则保存草稿）")
    @PreAuthorize("hasRole('LABOR')")
    @PostMapping
    public ApiResponse<ApplicationDetailVO> create(@Valid @RequestBody ApplicationSaveRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.create(request, principal));
    }

    @Operation(summary = "管理员现场补录（直接生成已通过单据）")
    @PreAuthorize("hasRole('MANAGER')")
    @PostMapping("/manager-create")
    public ApiResponse<ApplicationDetailVO> createByManager(@Valid @RequestBody ApplicationSaveRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.createByManager(request, principal));
    }

    @Operation(summary = "申请详情")
    @GetMapping("/{id}")
    public ApiResponse<ApplicationDetailVO> detail(@PathVariable Long id,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.detail(id, principal));
    }

    @Operation(summary = "修改草稿 / 已驳回单据（可同时提交）")
    @PreAuthorize("hasRole('LABOR')")
    @PutMapping("/{id}")
    public ApiResponse<ApplicationDetailVO> update(@PathVariable Long id,
            @Valid @RequestBody ApplicationSaveRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.update(id, request, principal));
    }

    @Operation(summary = "提交草稿或修改后重提")
    @PreAuthorize("hasRole('LABOR')")
    @PostMapping("/{id}/submit")
    public ApiResponse<ApplicationDetailVO> submit(@PathVariable Long id,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.submit(id, principal));
    }

    @Operation(summary = "撤回申请（待审批 -> 草稿）")
    @PreAuthorize("hasRole('LABOR')")
    @PostMapping("/{id}/withdraw")
    public ApiResponse<ApplicationDetailVO> withdraw(@PathVariable Long id,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.withdraw(id, principal));
    }

    @Operation(summary = "本单的冲突命中列表")
    @GetMapping("/{id}/conflicts")
    public ApiResponse<List<ConflictHitVO>> conflicts(@PathVariable Long id,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.conflicts(id, principal));
    }

    @Operation(summary = "对本单提交现场投诉")
    @PreAuthorize("hasRole('LABOR')")
    @PostMapping("/{id}/complaints")
    public ApiResponse<ComplaintVO> complain(@PathVariable Long id,
            @Valid @RequestBody ComplaintCreateRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(complaintService.create(id, request, principal));
    }

    @Operation(summary = "审批通过")
    @PreAuthorize("hasRole('MANAGER')")
    @PostMapping("/{id}/approve")
    public ApiResponse<ApplicationDetailVO> approve(@PathVariable Long id,
            @Valid @RequestBody(required = false) ApprovalRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        String opinion = request == null ? null : request.getOpinion();
        return ApiResponse.ok(applicationService.approve(id, opinion, principal));
    }

    @Operation(summary = "驳回（必须填写意见）")
    @PreAuthorize("hasRole('MANAGER')")
    @PostMapping("/{id}/reject")
    public ApiResponse<ApplicationDetailVO> reject(@PathVariable Long id,
            @Valid @RequestBody RejectRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.reject(id, request.getOpinion(), principal));
    }

    @Operation(summary = "修改后通过（必须填写调整说明，分包端可见）")
    @PreAuthorize("hasRole('MANAGER')")
    @PostMapping("/{id}/approve-with-edit")
    public ApiResponse<ApplicationDetailVO> approveWithEdit(@PathVariable Long id,
            @Valid @RequestBody ManagerEditApproveRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.approveWithEdit(id, request, principal));
    }

    @Operation(summary = "编辑本单（保存修改，不改变审批状态）")
    @PreAuthorize("hasRole('MANAGER')")
    @PutMapping("/{id}/manager-edit")
    public ApiResponse<ApplicationDetailVO> managerEdit(@PathVariable Long id,
            @Valid @RequestBody ApplicationSaveRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.managerEdit(id, request, principal));
    }

    @Operation(summary = "取消占道（待审批或已通过 -> 已驳回，动作记 CANCEL）")
    @PreAuthorize("hasRole('MANAGER')")
    @PostMapping("/{id}/cancel")
    public ApiResponse<ApplicationDetailVO> cancel(@PathVariable Long id,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.cancel(id, principal));
    }
}
