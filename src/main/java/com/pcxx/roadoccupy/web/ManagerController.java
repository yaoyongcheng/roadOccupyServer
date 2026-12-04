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
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import com.pcxx.roadoccupy.common.ApiResponse;
import com.pcxx.roadoccupy.dto.MeetingConfirmRequest;
import com.pcxx.roadoccupy.dto.ResolveConflictRequest;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.service.ApplicationService;
import com.pcxx.roadoccupy.service.MeetingService;
import com.pcxx.roadoccupy.vo.ConflictGroupVO;
import com.pcxx.roadoccupy.vo.MeetingResultVO;
import com.pcxx.roadoccupy.vo.MeetingVO;
import com.pcxx.roadoccupy.vo.WorkbenchSummaryVO;

import io.swagger.v3.oas.annotations.Operation;
import io.swagger.v3.oas.annotations.tags.Tag;

@Tag(name = "审批工作台 / 冲突 / 协调会", description = "仅项目管理人员可用")
@RestController
@RequestMapping("/api")
@PreAuthorize("hasRole('MANAGER')")
public class ManagerController {

    private final ApplicationService applicationService;
    private final MeetingService meetingService;

    public ManagerController(ApplicationService applicationService, MeetingService meetingService) {
        this.applicationService = applicationService;
        this.meetingService = meetingService;
    }

    @Operation(summary = "工作台指标：待审批、冲突申请、今日/明日已通过")
    @GetMapping("/workbench/summary")
    public ApiResponse<WorkbenchSummaryVO> summary(@AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.workbenchSummary(principal));
    }

    @Operation(summary = "冲突分组列表（默认明日）")
    @GetMapping("/conflicts")
    public ApiResponse<List<ConflictGroupVO>> conflicts(
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate date) {
        return ApiResponse.ok(meetingService.groups(date));
    }

    @Operation(summary = "单条道路的冲突分组")
    @GetMapping("/conflicts/{featureId}")
    public ApiResponse<ConflictGroupVO> conflict(@PathVariable String featureId,
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate date) {
        return ApiResponse.ok(meetingService.group(date, featureId));
    }

    @Operation(summary = "协调会：通过原单并驳回其余冲突单（按提交时间保留最早一张）")
    @PostMapping("/conflicts/resolve")
    public ApiResponse<Integer> resolve(@Valid @RequestBody ResolveConflictRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(applicationService.resolveKeepFirst(request, principal));
    }

    @Operation(summary = "次日协调会视图（待审批数量 + 冲突分组）")
    @GetMapping("/meetings/{date}")
    public ApiResponse<MeetingVO> meeting(
            @PathVariable @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate date) {
        return ApiResponse.ok(meetingService.meeting(date));
    }

    @Operation(summary = "全部确认并生成次日占道总图（仍有冲突时需 force=true）")
    @PostMapping("/meetings/{date}/confirm")
    public ApiResponse<MeetingResultVO> confirm(
            @PathVariable @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate date,
            @Valid @RequestBody(required = false) MeetingConfirmRequest request,
            @AuthenticationPrincipal UserPrincipal principal) {
        boolean force = request != null && request.isForce();
        return ApiResponse.ok(meetingService.confirm(date, force, principal));
    }
}
