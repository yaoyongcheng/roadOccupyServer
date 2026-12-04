package com.pcxx.roadoccupy.web;

import java.time.LocalDate;

import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import com.pcxx.roadoccupy.common.ApiResponse;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.service.MapService;
import com.pcxx.roadoccupy.vo.MapSiteVO;
import com.pcxx.roadoccupy.vo.OverviewVO;

import io.swagger.v3.oas.annotations.Operation;
import io.swagger.v3.oas.annotations.tags.Tag;

@Tag(name = "平面图 / 占道总图")
@RestController
@RequestMapping("/api/map")
public class MapController {

    private final MapService mapService;

    public MapController(MapService mapService) {
        this.mapService = mapService;
    }

    @Operation(summary = "场内平面图（底图 SVG + 25 条道路要素）")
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
}
