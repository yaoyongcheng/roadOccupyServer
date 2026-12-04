package com.pcxx.roadoccupy.service;

import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.stream.Collectors;

import org.springframework.stereotype.Component;

import com.pcxx.roadoccupy.domain.entity.Application;
import com.pcxx.roadoccupy.domain.entity.ApplicationHistory;
import com.pcxx.roadoccupy.domain.entity.ApplicationSafety;
import com.pcxx.roadoccupy.domain.entity.ApplicationSegment;
import com.pcxx.roadoccupy.domain.entity.ApplicationVehicle;
import com.pcxx.roadoccupy.domain.entity.Road;
import com.pcxx.roadoccupy.domain.enums.AppStatus;
import com.pcxx.roadoccupy.domain.enums.OccupyType;
import com.pcxx.roadoccupy.security.UserPrincipal;
import com.pcxx.roadoccupy.support.FormatUtils;
import com.pcxx.roadoccupy.support.JsonCodec;
import com.pcxx.roadoccupy.vo.ActionFlagsVO;
import com.pcxx.roadoccupy.vo.ApplicationDetailVO;
import com.pcxx.roadoccupy.vo.ApplicationSummaryVO;
import com.pcxx.roadoccupy.vo.ApprovalVO;
import com.pcxx.roadoccupy.vo.ComplaintVO;
import com.pcxx.roadoccupy.vo.ConflictHitVO;
import com.pcxx.roadoccupy.vo.HistoryVO;
import com.pcxx.roadoccupy.vo.SegmentVO;
import com.pcxx.roadoccupy.vo.VehicleVO;

/** 实体到 VO 的装配，集中处理展示文本与按钮状态，避免各 Controller 重复拼装。 */
@Component
public class ApplicationMapper {

    private final RoadCatalog roadCatalog;
    private final JsonCodec jsonCodec;

    public ApplicationMapper(RoadCatalog roadCatalog, JsonCodec jsonCodec) {
        this.roadCatalog = roadCatalog;
        this.jsonCodec = jsonCodec;
    }

    public ApplicationSummaryVO toSummary(Application app, boolean conflict, String conflictSeverity) {
        List<ApplicationSegment> segments = app.getSegments();
        String occupyType;
        String occupyText;
        if (segments.isEmpty()) {
            occupyType = app.getDefaultOccupy() == null ? "" : app.getDefaultOccupy().name();
            occupyText = app.getDefaultOccupy() == null ? "未选" : app.getDefaultOccupy().getLabel();
        } else {
            Set<OccupyType> types = segments.stream().map(ApplicationSegment::getOccupyType)
                    .collect(Collectors.toCollection(LinkedHashSet::new));
            if (types.size() == 1) {
                OccupyType only = types.iterator().next();
                occupyType = only.name();
                occupyText = only.getLabel();
            } else {
                occupyType = "MIXED";
                occupyText = "全占/半占";
            }
        }

        return ApplicationSummaryVO.builder()
                .id(app.getId())
                .code(app.getCode())
                .status(app.getStatus())
                .statusLabel(app.getStatus().getLabel())
                .source(app.getSource())
                .sourceLabel(app.getSource().getLabel())
                .occupyType(occupyType)
                .occupyText(occupyText)
                .roadNames(roadNames(app))
                .applyDate(app.getApplyDate())
                .startTime(app.getStartTime())
                .endTime(app.getEndTime())
                .slotText(slotText(app))
                .applicantUnit(app.getApplicantUnit())
                .unitShort(app.getUnitShort())
                .contact(app.getContact())
                .phone(app.getPhone())
                .purpose(app.getPurpose())
                .submittedAt(app.getSubmittedAt())
                .createdAt(app.getCreatedAt())
                .updatedAt(app.getUpdatedAt())
                .conflict(conflict)
                .conflictSeverity(conflictSeverity)
                .build();
    }

    public ApplicationDetailVO toDetail(Application app, List<ComplaintVO> complaints,
            List<ConflictHitVO> conflicts, UserPrincipal user) {
        return ApplicationDetailVO.builder()
                .id(app.getId())
                .code(app.getCode())
                .status(app.getStatus())
                .statusLabel(app.getStatus().getLabel())
                .statusSentence(statusSentence(app))
                .source(app.getSource())
                .sourceLabel(app.getSource().getLabel())
                .ownerId(app.getOwnerId())
                .applicantUnit(app.getApplicantUnit())
                .unitShort(app.getUnitShort())
                .contact(app.getContact())
                .phone(app.getPhone())
                .reason(app.getReason())
                .purpose(app.getPurpose())
                .applyDate(app.getApplyDate())
                .startTime(app.getStartTime())
                .endTime(app.getEndTime())
                .slotText(slotText(app))
                .defaultOccupy(app.getDefaultOccupy())
                .defaultOccupyText(FormatUtils.occupyText(app.getDefaultOccupy()))
                .remark(app.getRemark())
                .submittedAt(app.getSubmittedAt())
                .createdAt(app.getCreatedAt())
                .updatedAt(app.getUpdatedAt())
                .segments(segments(app))
                .vehicles(vehicles(app))
                .safety(app.getSafety().stream().map(ApplicationSafety::getMeasure).collect(Collectors.toList()))
                .history(history(app))
                .complaints(complaints == null ? new ArrayList<>() : complaints)
                .conflicts(conflicts == null ? new ArrayList<>() : conflicts)
                .approval(approval(app))
                .actions(actions(app, user))
                .conflict(conflicts != null && !conflicts.isEmpty())
                .build();
    }

    public List<SegmentVO> segments(Application app) {
        List<SegmentVO> list = new ArrayList<>();
        for (ApplicationSegment segment : app.getSegments()) {
            Road road = roadCatalog.find(segment.getFeatureId());
            list.add(SegmentVO.builder()
                    .featureId(segment.getFeatureId())
                    .roadName(road == null ? segment.getFeatureId() : road.getName())
                    .area(road == null ? "" : road.getArea())
                    .roadLengthM(road == null || road.getLengthM() == null ? 0 : road.getLengthM().doubleValue())
                    .rangeMode(segment.getRangeMode() == null ? "ALL" : segment.getRangeMode().name())
                    .startM(segment.getStartM())
                    .endM(segment.getEndM())
                    .occupyType(segment.getOccupyType().name())
                    .occupyText(segment.getOccupyType().getLabel())
                    .chainageText(FormatUtils.segmentText(road, segment.getStartM(), segment.getEndM()))
                    .build());
        }
        return list;
    }

    public List<VehicleVO> vehicles(Application app) {
        List<VehicleVO> list = new ArrayList<>();
        for (ApplicationVehicle vehicle : app.getVehicles()) {
            String name = "其他".equals(vehicle.getVehicleType()) && vehicle.getNote() != null
                    && !vehicle.getNote().trim().isEmpty() ? vehicle.getNote() : vehicle.getVehicleType();
            list.add(VehicleVO.builder()
                    .type(vehicle.getVehicleType())
                    .count(vehicle.getQuantity())
                    .note(vehicle.getNote())
                    .displayText(name + "×" + vehicle.getQuantity())
                    .build());
        }
        return list;
    }

    public List<HistoryVO> history(Application app) {
        List<HistoryVO> list = new ArrayList<>();
        for (ApplicationHistory entry : app.getHistory()) {
            list.add(HistoryVO.builder()
                    .time(entry.getOccurredAt())
                    .operator(entry.getOperatorName())
                    .action(entry.getAction())
                    .changes(jsonCodec.readChanges(entry.getChangesJson()))
                    .build());
        }
        return list;
    }

    public ApprovalVO approval(Application app) {
        if (app.getApproverName() == null) {
            return null;
        }
        return ApprovalVO.builder()
                .approverId(app.getApproverId())
                .approver(app.getApproverName())
                .dept(app.getApproverDept())
                .time(app.getApprovedAt())
                .opinion(app.getApprovalOpinion())
                .action(app.getApprovalAction())
                .actionText(app.getApprovalAction() == null ? "" : app.getApprovalAction().getLabel())
                .adjustNote(app.getAdjustNote())
                .build();
    }

    public String roadNames(Application app) {
        if (app.getSegments().isEmpty()) {
            return "未选路段";
        }
        List<String> names = new ArrayList<>();
        for (ApplicationSegment segment : app.getSegments()) {
            Road road = roadCatalog.find(segment.getFeatureId());
            names.add(road == null ? segment.getFeatureId() : road.getName());
        }
        return String.join("、", names);
    }

    public String slotText(Application app) {
        if (app.getApplyDate() == null) {
            return "";
        }
        return String.format("%02d-%02d %s-%s", app.getApplyDate().getMonthValue(),
                app.getApplyDate().getDayOfMonth(), app.getStartTime(), app.getEndTime());
    }

    private ActionFlagsVO actions(Application app, UserPrincipal user) {
        boolean owner = app.getOwnerId().equals(user.getId());
        boolean manager = user.isManager();
        AppStatus status = app.getStatus();
        return ActionFlagsVO.builder()
                .canWithdraw(owner && !manager && status == AppStatus.PENDING)
                .canResubmit(owner && !manager && status == AppStatus.REJECTED)
                .canContinue(owner && !manager && status == AppStatus.DRAFT)
                .canComplain(owner && !manager && status != AppStatus.DRAFT)
                .canApprove(manager && status == AppStatus.PENDING)
                .canEdit(manager && (status == AppStatus.PENDING || status == AppStatus.APPROVED))
                .build();
    }

    private String statusSentence(Application app) {
        switch (app.getStatus()) {
            case PENDING:
                return "已提交，等待场保部审批";
            case APPROVED:
                return app.getAdjustNote() != null && !app.getAdjustNote().isEmpty()
                        ? "已通过。场保部已调整本单，请按调整说明落实现场"
                        : "已通过，请按安全措施落实现场";
            case REJECTED:
                return "已驳回，可修改后重新提交";
            case EXPIRED:
                return "占道已结束，本单已完成";
            default:
                return "草稿未提交";
        }
    }
}
