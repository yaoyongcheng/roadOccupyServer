package com.pcxx.roadoccupy.domain.entity;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

import javax.persistence.CascadeType;
import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.EnumType;
import javax.persistence.Enumerated;
import javax.persistence.GeneratedValue;
import javax.persistence.GenerationType;
import javax.persistence.Id;
import javax.persistence.OneToMany;
import javax.persistence.OrderBy;
import javax.persistence.Table;

import com.pcxx.roadoccupy.domain.enums.AppStatus;
import com.pcxx.roadoccupy.domain.enums.ApprovalAction;
import com.pcxx.roadoccupy.domain.enums.OccupySource;
import com.pcxx.roadoccupy.domain.enums.OccupyType;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 占道申请单主表。 */
@Entity
@Table(name = "occupy_application")
@Getter
@Setter
@NoArgsConstructor
public class Application {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    /** 业务单号：ZD-yyyyMMdd-序号。 */
    @Column(name = "code", nullable = false, length = 32)
    private String code;

    @Column(name = "owner_id", nullable = false)
    private Long ownerId;

    @Column(name = "applicant_unit", nullable = false, length = 128)
    private String applicantUnit;

    @Column(name = "unit_short", nullable = false, length = 32)
    private String unitShort;

    @Column(name = "contact", nullable = false, length = 64)
    private String contact;

    @Column(name = "phone", nullable = false, length = 32)
    private String phone;

    @Column(name = "reason", nullable = false, length = 500)
    private String reason;

    @Column(name = "purpose", nullable = false, length = 32)
    private String purpose;

    @Column(name = "apply_date", nullable = false)
    private LocalDate applyDate;

    /** 开始时间 HH:mm。 */
    @Column(name = "start_time", nullable = false, length = 5)
    private String startTime;

    /** 结束时间 HH:mm，允许 24:00 表示当日结束。 */
    @Column(name = "end_time", nullable = false, length = 5)
    private String endTime;

    @Enumerated(EnumType.STRING)
    @Column(name = "default_occupy", nullable = false, length = 8)
    private OccupyType defaultOccupy;

    @Enumerated(EnumType.STRING)
    @Column(name = "status", nullable = false, length = 16)
    private AppStatus status;

    @Enumerated(EnumType.STRING)
    @Column(name = "source", nullable = false, length = 16)
    private OccupySource source;

    @Column(name = "remark", length = 500)
    private String remark;

    @Column(name = "submitted_at")
    private LocalDateTime submittedAt;

    @Column(name = "approver_id")
    private Long approverId;

    @Column(name = "approver_name", length = 64)
    private String approverName;

    @Column(name = "approver_dept", length = 128)
    private String approverDept;

    @Column(name = "approved_at")
    private LocalDateTime approvedAt;

    @Column(name = "approval_opinion", length = 500)
    private String approvalOpinion;

    @Enumerated(EnumType.STRING)
    @Column(name = "approval_action", length = 24)
    private ApprovalAction approvalAction;

    @Column(name = "adjust_note", length = 500)
    private String adjustNote;

    @Column(name = "created_at", nullable = false)
    private LocalDateTime createdAt;

    @Column(name = "updated_at", nullable = false)
    private LocalDateTime updatedAt;

    @OneToMany(mappedBy = "application", cascade = CascadeType.ALL, orphanRemoval = true)
    @OrderBy("sortNo ASC")
    private List<ApplicationSegment> segments = new ArrayList<>();

    @OneToMany(mappedBy = "application", cascade = CascadeType.ALL, orphanRemoval = true)
    @OrderBy("sortNo ASC")
    private List<ApplicationVehicle> vehicles = new ArrayList<>();

    @OneToMany(mappedBy = "application", cascade = CascadeType.ALL, orphanRemoval = true)
    @OrderBy("sortNo ASC")
    private List<ApplicationSafety> safety = new ArrayList<>();

    @OneToMany(mappedBy = "application", cascade = CascadeType.ALL, orphanRemoval = true)
    @OrderBy("occurredAt ASC, id ASC")
    private List<ApplicationHistory> history = new ArrayList<>();

    public void clearSegments() {
        segments.clear();
    }

    public void clearVehicles() {
        vehicles.clear();
    }

    public void clearSafety() {
        safety.clear();
    }

    public void addHistory(ApplicationHistory entry) {
        entry.setApplication(this);
        history.add(entry);
    }
}
