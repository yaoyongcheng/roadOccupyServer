package com.pcxx.roadoccupy.vo;

import java.time.LocalDate;
import java.time.LocalDateTime;

import com.pcxx.roadoccupy.domain.enums.AppStatus;
import com.pcxx.roadoccupy.domain.enums.OccupySource;
import com.pcxx.roadoccupy.domain.enums.OccupyType;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 列表卡片数据（对应设计稿 ApplyFields 展示的字段）。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ApplicationSummaryVO {

    private Long id;
    private String code;
    private AppStatus status;
    private String statusLabel;
    private OccupySource source;
    private String sourceLabel;

    /** 占道类型：路段类型一致时为 FULL/HALF，混合时为 MIXED。 */
    private String occupyType;
    private String occupyText;

    private String roadNames;
    private LocalDate applyDate;
    private String startTime;
    private String endTime;
    /** 例如 12-05 08:00-12:00。 */
    private String slotText;

    private String applicantUnit;
    private String unitShort;
    private String contact;
    private String phone;
    private String purpose;

    private LocalDateTime submittedAt;
    private LocalDateTime createdAt;
    private LocalDateTime updatedAt;

    /** 是否与同日其它待审批/已通过单据存在时段重叠（仅管理员视角返回）。 */
    private boolean conflict;
    private String conflictSeverity;
}
