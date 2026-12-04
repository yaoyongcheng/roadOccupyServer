package com.pcxx.roadoccupy.service;

import java.time.LocalDate;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import com.pcxx.roadoccupy.config.AppProperties;
import com.pcxx.roadoccupy.domain.entity.Application;
import com.pcxx.roadoccupy.domain.entity.ApplicationSegment;
import com.pcxx.roadoccupy.domain.entity.Road;
import com.pcxx.roadoccupy.domain.enums.AppStatus;
import com.pcxx.roadoccupy.domain.enums.OccupyType;
import com.pcxx.roadoccupy.repository.ApplicationRepository;
import com.pcxx.roadoccupy.support.ConflictGroup;
import com.pcxx.roadoccupy.support.ConflictSeverity;
import com.pcxx.roadoccupy.support.TimeUtils;
import com.pcxx.roadoccupy.vo.ConflictHitVO;

/**
 * 冲突引擎（与设计稿 conflict.ts 规则一致）：
 * 同一日期 + 占用道路有交集 + 时间重叠 ≥ 30 分钟，且两张单均为待审批/已通过，即判冲突；
 * 双方在该路段均为全幅 → 严重，其余 → 一般。冲突不阻断提交，留给 16:00 协调会处理。
 */
@Service
public class ConflictService {

    private static final List<AppStatus> OPEN_STATUSES =
            Collections.unmodifiableList(Arrays.asList(AppStatus.PENDING, AppStatus.APPROVED));

    private final ApplicationRepository applicationRepository;
    private final RoadCatalog roadCatalog;
    private final AppProperties properties;

    public ConflictService(ApplicationRepository applicationRepository, RoadCatalog roadCatalog,
            AppProperties properties) {
        this.applicationRepository = applicationRepository;
        this.roadCatalog = roadCatalog;
        this.properties = properties;
    }

    public static List<AppStatus> openStatuses() {
        return OPEN_STATUSES;
    }

    /** 单张单据对外的冲突命中列表。 */
    @Transactional(readOnly = true)
    public List<ConflictHitVO> hits(Application self) {
        if (self.getApplyDate() == null) {
            return Collections.emptyList();
        }
        return hits(self, pool(self.getApplyDate()));
    }

    public List<ConflictHitVO> hits(Application self, List<Application> pool) {
        List<ConflictHitVO> hits = new ArrayList<>();
        if (self.getSegments() == null || self.getSegments().isEmpty()) {
            return hits;
        }
        int threshold = properties.getOccupy().getConflictOverlapMinutes();
        for (Application other : pool) {
            if (other.getId() != null && other.getId().equals(self.getId())) {
                continue;
            }
            if (other.getStatus() == null || !other.getStatus().isOpen()) {
                continue;
            }
            if (!other.getApplyDate().equals(self.getApplyDate())) {
                continue;
            }
            for (ApplicationSegment segment : self.getSegments()) {
                OccupyType otherType = typeOn(other, segment.getFeatureId());
                if (otherType == null) {
                    continue;
                }
                int overlap = TimeUtils.overlapMinutes(self.getStartTime(), self.getEndTime(),
                        other.getStartTime(), other.getEndTime());
                if (overlap < threshold) {
                    continue;
                }
                ConflictSeverity severity = segment.getOccupyType() == OccupyType.FULL
                        && otherType == OccupyType.FULL ? ConflictSeverity.SEVERE : ConflictSeverity.GENERAL;
                Road road = roadCatalog.find(segment.getFeatureId());
                hits.add(ConflictHitVO.builder()
                        .otherId(other.getId())
                        .otherCode(other.getCode())
                        .featureId(segment.getFeatureId())
                        .roadName(road == null ? segment.getFeatureId() : road.getName())
                        .severity(severity.name())
                        .severityLabel(severity.getLabel())
                        .overlapMinutes(overlap)
                        .otherUnit(other.getApplicantUnit())
                        .otherPurpose(other.getPurpose())
                        .otherTime(TimeUtils.periodLabel(other.getStartTime(), other.getEndTime()))
                        .otherType(otherType.getLabel())
                        .selfTime(TimeUtils.periodLabel(self.getStartTime(), self.getEndTime()))
                        .build());
            }
        }
        hits.sort(Comparator
                .comparing((ConflictHitVO hit) -> !ConflictSeverity.SEVERE.name().equals(hit.getSeverity()))
                .thenComparing(ConflictHitVO::getOverlapMinutes, Comparator.reverseOrder()));
        return hits;
    }

    public boolean isConflicting(Application self, List<Application> pool) {
        return !hits(self, pool).isEmpty();
    }

    /** 某一天的全部冲突分组（协调会 / 冲突对比 / 管理端列表标记）。 */
    @Transactional(readOnly = true)
    public List<ConflictGroup> groups(LocalDate date) {
        return groups(date, pool(date));
    }

    public List<ConflictGroup> groups(LocalDate date, List<Application> pool) {
        Map<String, List<Application>> buckets = new LinkedHashMap<>();
        for (Application app : pool) {
            if (app.getStatus() == null || !app.getStatus().isOpen()) {
                continue;
            }
            Set<String> features = new LinkedHashSet<>();
            for (ApplicationSegment segment : app.getSegments()) {
                if (features.add(segment.getFeatureId())) {
                    List<Application> list = buckets.get(segment.getFeatureId());
                    if (list == null) {
                        list = new ArrayList<>();
                        buckets.put(segment.getFeatureId(), list);
                    }
                    list.add(app);
                }
            }
        }

        int threshold = properties.getOccupy().getConflictOverlapMinutes();
        List<ConflictGroup> groups = new ArrayList<>();
        for (Map.Entry<String, List<Application>> entry : buckets.entrySet()) {
            List<Application> list = entry.getValue();
            if (list.size() < 2) {
                continue;
            }
            Set<Long> involved = new LinkedHashSet<>();
            boolean severe = false;
            int maxOverlap = 0;
            for (int i = 0; i < list.size(); i++) {
                for (int j = i + 1; j < list.size(); j++) {
                    Application a = list.get(i);
                    Application b = list.get(j);
                    int overlap = TimeUtils.overlapMinutes(a.getStartTime(), a.getEndTime(),
                            b.getStartTime(), b.getEndTime());
                    if (overlap < threshold) {
                        continue;
                    }
                    involved.add(a.getId());
                    involved.add(b.getId());
                    maxOverlap = Math.max(maxOverlap, overlap);
                    if (typeOn(a, entry.getKey()) == OccupyType.FULL
                            && typeOn(b, entry.getKey()) == OccupyType.FULL) {
                        severe = true;
                    }
                }
            }
            if (involved.isEmpty()) {
                continue;
            }
            List<Application> involvedApps = new ArrayList<>();
            for (Application app : list) {
                if (involved.contains(app.getId())) {
                    involvedApps.add(app);
                }
            }
            involvedApps.sort(Comparator.comparing(Application::getSubmittedAt,
                    Comparator.nullsLast(Comparator.<java.time.LocalDateTime>naturalOrder()))
                    .thenComparing(Application::getCreatedAt,
                            Comparator.nullsLast(Comparator.<java.time.LocalDateTime>naturalOrder())));
            groups.add(new ConflictGroup(date, entry.getKey(),
                    severe ? ConflictSeverity.SEVERE : ConflictSeverity.GENERAL, involvedApps, maxOverlap));
        }
        groups.sort(Comparator.comparing((ConflictGroup group) -> group.getSeverity() != ConflictSeverity.SEVERE)
                .thenComparing(ConflictGroup::getFeatureId));
        return groups;
    }

    /** 指定道路上这批申请之间是否存在冲突（总图着色用）。 */
    public boolean hasConflictOn(String featureId, List<Application> apps) {
        int threshold = properties.getOccupy().getConflictOverlapMinutes();
        for (int i = 0; i < apps.size(); i++) {
            for (int j = i + 1; j < apps.size(); j++) {
                int overlap = TimeUtils.overlapMinutes(apps.get(i).getStartTime(), apps.get(i).getEndTime(),
                        apps.get(j).getStartTime(), apps.get(j).getEndTime());
                if (overlap >= threshold && typeOn(apps.get(i), featureId) != null
                        && typeOn(apps.get(j), featureId) != null) {
                    return true;
                }
            }
        }
        return false;
    }

    @Transactional(readOnly = true)
    public List<Application> pool(LocalDate date) {
        return applicationRepository.findByApplyDateAndStatusIn(date, OPEN_STATUSES);
    }

    public static OccupyType typeOn(Application app, String featureId) {
        for (ApplicationSegment segment : app.getSegments()) {
            if (segment.getFeatureId().equals(featureId)) {
                return segment.getOccupyType();
            }
        }
        return null;
    }
}
