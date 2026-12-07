package com.pcxx.roadoccupy.web;

import java.time.Duration;
import java.time.LocalDate;
import java.util.List;

import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.http.CacheControl;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import com.pcxx.roadoccupy.common.ApiException;
import com.pcxx.roadoccupy.common.ApiResponse;
import com.pcxx.roadoccupy.domain.entity.MapSnapshotPicture;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.service.MapService;
import com.pcxx.roadoccupy.service.MapSnapshotService;
import com.pcxx.roadoccupy.vo.MapSiteVO;
import com.pcxx.roadoccupy.vo.MapSnapshotVO;
import com.pcxx.roadoccupy.vo.OverviewVO;

import io.swagger.v3.oas.annotations.Operation;
import io.swagger.v3.oas.annotations.tags.Tag;

@Tag(name = "平面图 / 占道总图")
@RestController
@RequestMapping("/api/map")
public class MapController {

    private final MapService mapService;
    private final MapSnapshotService mapSnapshotService;

    public MapController(MapService mapService, MapSnapshotService mapSnapshotService) {
        this.mapService = mapService;
        this.mapSnapshotService = mapSnapshotService;
    }

    @Operation(summary = "场内平面图（底图 SVG + 道路要素，优先读库内地图快照）")
    @GetMapping("/site")
    public ApiResponse<MapSiteVO> site() {
        return ApiResponse.ok(mapService.site());
    }

    @Operation(summary = "占道总图（按日期与时段返回道路着色与占道明细）")
    @GetMapping("/overview")
    public ApiResponse<OverviewVO> overview(
            @RequestParam(required = false) @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate date,
            @RequestParam(required = false) String startTime,
            @RequestParam(required = false) String endTime,
            @RequestParam(required = false) Boolean showConflict,
            @AuthenticationPrincipal UserPrincipal principal) {
        boolean conflictVisible = showConflict != null ? showConflict : principal.isManager();
        return ApiResponse.ok(mapService.overview(date, startTime, endTime, conflictVisible));
    }

    @Operation(summary = "当前地图快照状态（版本、要素数量、截图信息）")
    @GetMapping("/snapshot")
    public ApiResponse<MapSnapshotVO> snapshot() {
        return ApiResponse.ok(mapSnapshotService.status());
    }

    @Operation(summary = "历史地图快照（最多 10 条，按同步时间倒序）")
    @GetMapping("/snapshot/history")
    @PreAuthorize("hasRole('MANAGER')")
    public ApiResponse<List<MapSnapshotVO>> snapshotHistory() {
        return ApiResponse.ok(mapSnapshotService.history());
    }

    @Operation(summary = "当前快照的源系统地图预览截图（PNG 原图）")
    @GetMapping("/picture")
    public ResponseEntity<byte[]> picture() {
        MapSnapshotPicture picture = mapSnapshotService.picture();
        if (picture == null || picture.getContent() == null) {
            throw ApiException.notFound("还没有同步过地图预览图");
        }
        MediaType type = MediaType
                .parseMediaType(picture.getContentType() == null ? "image/png" : picture.getContentType());
        return ResponseEntity.ok()
                .contentType(type)
                // 一张截图对应一个快照，浏览器可以放心缓存
                .cacheControl(CacheControl.maxAge(Duration.ofHours(1)).cachePublic())
                .body(picture.getContent());
    }

    @Operation(summary = "从源系统完整拉取一次地图资源并写库（仅项目管理人员）")
    @PostMapping("/snapshot/sync")
    @PreAuthorize("hasRole('MANAGER')")
    public ApiResponse<MapSnapshotVO> sync(@AuthenticationPrincipal UserPrincipal principal) {
        return ApiResponse.ok(mapSnapshotService.sync(principal.getAccount()));
    }
}
