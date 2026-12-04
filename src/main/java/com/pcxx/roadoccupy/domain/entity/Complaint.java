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

import com.pcxx.roadoccupy.domain.enums.ComplaintStatus;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 现场投诉单。 */
@Entity
@Table(name = "complaint")
@Getter
@Setter
@NoArgsConstructor
public class Complaint {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "application_id", nullable = false)
    private Long applicationId;

    /** 冗余申请单号，列表直接展示，避免关联查询。 */
    @Column(name = "app_code", nullable = false, length = 32)
    private String appCode;

    @Column(name = "owner_id", nullable = false)
    private Long ownerId;

    @Column(name = "applicant_unit", nullable = false, length = 128)
    private String applicantUnit;

    @Column(name = "contact", nullable = false, length = 64)
    private String contact;

    @Column(name = "phone", nullable = false, length = 32)
    private String phone;

    /** 占道位置文本快照，例如「5#动力站房北路 东段 K0+000～K0+090 约 90m（半占）」。 */
    @Column(name = "road_text", nullable = false, length = 500)
    private String roadText;

    @Column(name = "occupy_date", nullable = false)
    private LocalDate occupyDate;

    @Column(name = "start_time", nullable = false, length = 5)
    private String startTime;

    @Column(name = "end_time", nullable = false, length = 5)
    private String endTime;

    @Column(name = "reason", nullable = false, length = 500)
    private String reason;

    @Enumerated(EnumType.STRING)
    @Column(name = "status", nullable = false, length = 16)
    private ComplaintStatus status;

    @Column(name = "created_at", nullable = false)
    private LocalDateTime createdAt;

    @Column(name = "reply_operator_id")
    private Long replyOperatorId;

    @Column(name = "reply_operator", length = 64)
    private String replyOperator;

    @Column(name = "reply_dept", length = 128)
    private String replyDept;

    @Column(name = "reply_at")
    private LocalDateTime replyAt;

    @Column(name = "reply_opinion", length = 500)
    private String replyOpinion;

    @OneToMany(mappedBy = "complaint", cascade = CascadeType.ALL, orphanRemoval = true)
    @OrderBy("sortNo ASC")
    private List<ComplaintPhoto> photos = new ArrayList<>();
}
