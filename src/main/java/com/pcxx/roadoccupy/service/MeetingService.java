package com.pcxx.roadoccupy.service;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import com.pcxx.roadoccupy.common.ApiException;
import com.pcxx.roadoccupy.common.ErrorCode;
import com.pcxx.roadoccupy.domain.entity.Application;
import com.pcxx.roadoccupy.domain.entity.ApplicationHistory;
import com.pcxx.roadoccupy.domain.enums.AppStatus;
import com.pcxx.roadoccupy.domain.enums.ApprovalAction;
import com.pcxx.roadoccupy.repository.ApplicationRepository;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.support.ConflictGroup;
import com.pcxx.roadoccupy.support.ConflictSeverity;
import com.pcxx.roadoccupy.vo.ApplicationSummaryVO;
import com.pcxx.roadoccupy.vo.ConflictGroupVO;
import com.pcxx.roadoccupy.vo.MeetingResultVO;
import com.pcxx.roadoccupy.vo.MeetingVO;

/** 次日协调会：冲突分组、通过原单、一键确认生成次日占道总图。 */
@Service
public class MeetingService {

    private final ApplicationRepository applicationRepository;
    private final ConflictService conflictService;
    private final ApplicationMapper applicationMapper;
    private final RoadCatalog roadCatalog;

    public MeetingService(ApplicationRepository applicationRepository, ConflictService conflictService,
            ApplicationMapper applicationMapper, RoadCatalog roadCatalog) {
        this.applicationRepository = applicationRepository;
        this.conflictService = conflictService;
        this.applicationMapper = applicationMapper;
        this.roadCatalog = roadCatalog;
    }

    @Transactional(readOnly = true)
    public MeetingVO meeting(LocalDate date) {
        LocalDate target = date == null ? LocalDate.now().plusDays(1) : date;
        List<ConflictGroup> groups = conflictService.groups(target);
        long pending = applicationRepository.countByApplyDateAndStatus(target, AppStatus.PENDING);
        return MeetingVO.builder()
                .date(target)
                .meetingWindow("16:00–17:00")
                .pendingCount(pending)
                .conflictCount(groups.size())
                .groups(toVOs(groups))
                .build();
    }

    @Transactional(readOnly = true)
    public List<ConflictGroupVO> groups(LocalDate date) {
        LocalDate target = date == null ? LocalDate.now().plusDays(1) : date;
        return toVOs(conflictService.groups(target));
    }

    @Transactional(readOnly = true)
    public ConflictGroupVO group(LocalDate date, String featureId) {
        LocalDate target = date == null ? LocalDate.now().plusDays(1) : date;
        for (ConflictGroupVO group : toVOs(conflictService.groups(target))) {
            if (group.getFeatureId().equals(featureId)) {
                return group;
            }
        }
        throw ApiException.notFound("这组冲突已经处理完");
    }

    @Transactional
    public MeetingResultVO confirm(LocalDate date, boolean force, UserPrincipal user) {
        LocalDate target = date == null ? LocalDate.now().plusDays(1) : date;
        List<ConflictGroup> groups = conflictService.groups(target);
        if (!groups.isEmpty() && !force) {
            throw new ApiException(ErrorCode.CONFLICT_EXISTS,
                    "还有 " + groups.size() + " 处冲突，确认后剩余待审批将全部置为已通过",
                    toVOs(groups));
        }
        List<Application> pending = applicationRepository.findByApplyDateAndStatus(target, AppStatus.PENDING);
        LocalDateTime now = LocalDateTime.now();
        for (Application app : pending) {
            app.setStatus(AppStatus.APPROVED);
            app.setApproverId(user.getId());
            app.setApproverName(user.getName());
            app.setApproverDept(user.getUnit());
            app.setApprovedAt(now);
            app.setApprovalAction(ApprovalAction.APPROVE);
            app.setApprovalOpinion("协调会确认");
            app.setUpdatedAt(now);
            ApplicationHistory history = new ApplicationHistory();
            history.setAction("协调会确认通过");
            history.setOperatorId(user.getId());
            history.setOperatorName(user.getName());
            history.setOccurredAt(now);
            app.addHistory(history);
            applicationRepository.save(app);
        }
        return MeetingResultVO.builder()
                .date(target)
                .approvedCount(pending.size())
                .conflictCount(groups.size())
                .message("次日占道总图已生成")
                .build();
    }

    private List<ConflictGroupVO> toVOs(List<ConflictGroup> groups) {
        List<ConflictGroupVO> list = new ArrayList<>();
        for (ConflictGroup group : groups) {
            List<ApplicationSummaryVO> apps = new ArrayList<>();
            for (Application app : group.getApplications()) {
                apps.add(applicationMapper.toSummary(app, true, group.getSeverity().name()));
            }
            com.pcxx.roadoccupy.domain.entity.Road road = roadCatalog.find(group.getFeatureId());
            list.add(ConflictGroupVO.builder()
                    .key(group.getKey())
                    .date(group.getDate())
                    .featureId(group.getFeatureId())
                    .roadName(road == null ? group.getFeatureId() : road.getName())
                    .severity(group.getSeverity() == ConflictSeverity.SEVERE ? "SEVERE" : "GENERAL")
                    .severityLabel(group.getSeverity().getLabel())
                    .overlapText(group.getOverlapText())
                    .applications(apps)
                    .build());
        }
        return list.isEmpty() ? Collections.<ConflictGroupVO>emptyList() : list;
    }
}
