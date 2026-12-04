package com.pcxx.roadoccupy.vo;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

import com.pcxx.roadoccupy.domain.enums.AppStatus;
import com.pcxx.roadoccupy.domain.enums.OccupySource;
import com.pcxx.roadoccupy.domain.enums.OccupyType;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 申请详情（劳务端详情页 / 管理端审批详情页）。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ApplicationDetailVO {

    private Long id;
    private String code;
    private AppStatus status;
    private String statusLabel;
    private String statusSentence;
    private OccupySource source;
    private String sourceLabel;

    private Long ownerId;
    private String applicantUnit;
    private String unitShort;
    private String contact;
    private String phone;
    private String reason;
    private String purpose;

    private LocalDate applyDate;
    private String startTime;
    private String endTime;
    private String slotText;
    private OccupyType defaultOccupy;
    private String defaultOccupyText;
    private String remark;

    private LocalDateTime submittedAt;
    private LocalDateTime createdAt;
    private LocalDateTime updatedAt;

    @Builder.Default
    private List<SegmentVO> segments = new ArrayList<>();
    @Builder.Default
    private List<VehicleVO> vehicles = new ArrayList<>();
    @Builder.Default
    private List<String> safety = new ArrayList<>();
    @Builder.Default
    private List<HistoryVO> history = new ArrayList<>();
    @Builder.Default
    private List<ComplaintVO> complaints = new ArrayList<>();
    @Builder.Default
    private List<ConflictHitVO> conflicts = new ArrayList<>();

    private ApprovalVO approval;
    private ActionFlagsVO actions;
    private boolean conflict;
}
