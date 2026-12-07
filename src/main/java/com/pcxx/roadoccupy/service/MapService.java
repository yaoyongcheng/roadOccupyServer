package com.pcxx.roadoccupy.service;

import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;

import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.util.StringUtils;

import com.pcxx.roadoccupy.common.ApiException;
import com.pcxx.roadoccupy.domain.entity.Application;
import com.pcxx.roadoccupy.domain.entity.ApplicationVehicle;
import com.pcxx.roadoccupy.domain.entity.Road;
import com.pcxx.roadoccupy.domain.entity.SiteMapBase;
import com.pcxx.roadoccupy.domain.enums.AppStatus;
import com.pcxx.roadoccupy.domain.enums.OccupyType;
import com.pcxx.roadoccupy.repository.ApplicationRepository;
import com.pcxx.roadoccupy.repository.SiteMapBaseRepository;
import com.pcxx.roadoccupy.support.JsonCodec;
import com.pcxx.roadoccupy.support.TimeUtils;
import com.pcxx.roadoccupy.vo.MapSiteVO;
import com.pcxx.roadoccupy.vo.OverviewVO;
import com.pcxx.roadoccupy.vo.RoadApplicationVO;
import com.pcxx.roadoccupy.vo.RoadStateVO;

/** 场内平面图与占道总图。 */
@Service
public class MapService {

    private final SiteMapBaseRepository siteMapBaseRepository;
    private final RoadCatalog roadCatalog;
    private final SourceMapService sourceMapService;
    private final MapSnapshotService mapSnapshotService;
    private final ApplicationRepository applicationRepository;
    private final ConflictService conflictService;
    private final JsonCodec jsonCodec;

    public MapService(SiteMapBaseRepository siteMapBaseRepository, RoadCatalog roadCatalog,
            SourceMapService sourceMapService, MapSnapshotService mapSnapshotService,
            ApplicationRepository applicationRepository, ConflictService conflictService, JsonCodec jsonCodec) {
        this.siteMapBaseRepository = siteMapBaseRepository;
        this.roadCatalog = roadCatalog;
        this.sourceMapService = sourceMapService;
        this.mapSnapshotService = mapSnapshotService;
        this.applicationRepository = applicationRepository;
        this.conflictService = conflictService;
        this.jsonCodec = jsonCodec;
    }

    /** 底图 + 道路要素（供前端画布渲染和选路）。 */
    @Transactional(readOnly = true)
    public MapSiteVO site() {
        // 依次尝试：库里的地图快照 → 源系统实时拉取 → 本地设计稿底图
        MapSnapshotService.DbSnapshot stored = mapSnapshotService.current();
        if (stored != null) {
            return stored.site;
        }
        SourceMapService.Snapshot snapshot = sourceMapService.snapshot();
        if (snapshot != null) {
            return snapshot.site;
        }
        SiteMapBase base = siteMapBaseRepository.findById(1L).orElse(null);
        List<MapSiteVO.Feature> features = new ArrayList<>();
        for (Road road : roadCatalog.all()) {
            features.add(MapSiteVO.Feature.builder()
                    .id(road.getFeatureId())
                    .type(road.getRoadType())
                    .name(road.getName())
                    .area(road.getArea())
                    .geometry(MapSiteVO.Geometry.builder()
                            .kind("polyline")
                            .points(jsonCodec.readRaw(road.getPointsJson()))
                            .lengthM(road.getLengthM() == null ? 0 : road.getLengthM().doubleValue())
                            .build())
                    .props(MapSiteVO.Props.builder()
                            .width(road.getWidthM() == null ? 0 : road.getWidthM().doubleValue())
                            .allowHalf(road.isAllowHalf())
                            .build())
                    .build());
        }
        return MapSiteVO.builder()
                .version(base == null ? "1.0" : base.getVersion())
                .generator(base == null ? "" : base.getGenerator())
                .projectName(base == null ? "" : base.getProjectName())
                .updatedAt(base == null ? null : base.getMapUpdatedAt())
                .base(MapSiteVO.Base.builder()
                        .kind(base == null ? "svg" : base.getBaseKind())
                        .viewBox(base == null ? "0 0 400 520" : base.getBaseViewBox())
                        .content(base == null ? "" : base.getBaseContent())
                        .build())
                .features(features)
                .build();
    }

    /**
     * 占道总图：按日期 + 时段返回每条道路的着色（full/half/conflict/free）与占道明细。
     * showConflict=false 时（劳务视角）不展示冲突紫色，只按全幅/半幅着色。
     */
    @Transactional(readOnly = true)
    public OverviewVO overview(java.time.LocalDate date, String startTime, String endTime, boolean showConflict) {
        if (date == null) {
            date = java.time.LocalDate.now();
        }
        String start = StringUtils.hasText(startTime) ? startTime.trim() : "00:00";
        String end = StringUtils.hasText(endTime) ? endTime.trim() : "24:00";
        if (!TimeUtils.isValidTime(start) || !TimeUtils.isValidEndTime(end)) {
            throw ApiException.invalid("时段格式应为 HH:mm（结束可为 24:00）");
        }
        if (TimeUtils.toMinutes(end) <= TimeUtils.toMinutes(start)) {
            throw ApiException.invalid("结束时间要晚于开始时间");
        }

        List<Application> all = applicationRepository.findByApplyDateAndStatusIn(date,
                ConflictService.openStatuses());
        List<Application> viewApps = new ArrayList<>();
        for (Application app : all) {
            if (TimeUtils.overlapMinutes(start, end, app.getStartTime(), app.getEndTime()) > 0) {
                viewApps.add(app);
            }
        }

        OverviewVO.Summary summary = OverviewVO.Summary.builder().build();
        List<RoadStateVO> roads = new ArrayList<>();
        for (Road road : roadCatalog.all()) {
            List<Application> related = new ArrayList<>();
            for (Application app : viewApps) {
                if (ConflictService.typeOn(app, road.getFeatureId()) != null) {
                    related.add(app);
                }
            }
            boolean roadConflict = !related.isEmpty()
                    && conflictService.hasConflictOn(road.getFeatureId(), related);
            String tone = "free";
            if (!related.isEmpty()) {
                boolean conflict = showConflict && roadConflict;
                if (conflict) {
                    tone = "conflict";
                    summary.setConflict(summary.getConflict() + 1);
                } else if (related.stream().anyMatch(app -> ConflictService.typeOn(app, road.getFeatureId())
                        == OccupyType.FULL)) {
                    tone = "full";
                    summary.setFull(summary.getFull() + 1);
                } else {
                    tone = "half";
                    summary.setHalf(summary.getHalf() + 1);
                }
                summary.setTotal(summary.getTotal() + 1);
            }

            List<RoadApplicationVO> appVOs = new ArrayList<>();
            for (Application app : related) {
                Set<String> vehicles = new LinkedHashSet<>();
                for (ApplicationVehicle vehicle : app.getVehicles()) {
                    vehicles.add(vehicle.getVehicleType());
                }
                OccupyType type = ConflictService.typeOn(app, road.getFeatureId());
                appVOs.add(RoadApplicationVO.builder()
                        .id(app.getId())
                        .code(app.getCode())
                        .applicantUnit(app.getApplicantUnit())
                        .contact(app.getContact())
                        .phone(app.getPhone())
                        .purpose(app.getPurpose())
                        .occupyType(type == null ? "" : type.name())
                        .occupyText(type == null ? "" : type.getLabel())
                        .time(app.getStartTime() + "-" + app.getEndTime())
                        .vehicles(new ArrayList<>(vehicles))
                        .status(app.getStatus())
                        .statusLabel(app.getStatus() == AppStatus.PENDING ? "待审批" : "已通过")
                        .conflict(roadConflict)
                        .build());
            }

            roads.add(RoadStateVO.builder()
                    .featureId(road.getFeatureId())
                    .name(road.getName())
                    .area(road.getArea())
                    .tone(tone)
                    .toneLabel(toneLabel(tone))
                    .roadLengthM(road.getLengthM() == null ? 0 : road.getLengthM().doubleValue())
                    .applications(appVOs)
                    .build());
        }

        return OverviewVO.builder()
                .date(date)
                .startTime(start)
                .endTime(end)
                .periodLabel(TimeUtils.periodLabel(start, end))
                .periodText(periodText(start, end))
                .summary(summary)
                .roads(roads)
                .build();
    }

    private String toneLabel(String tone) {
        switch (tone) {
            case "full":
                return "全占";
            case "half":
                return "半占";
            case "conflict":
                return "冲突";
            default:
                return "不占道";
        }
    }

    private String periodText(String start, String end) {
        if ("00:00".equals(start) && "24:00".equals(end)) {
            return "全天";
        }
        return start + "–" + end;
    }
}
