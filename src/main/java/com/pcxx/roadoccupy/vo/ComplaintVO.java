package com.pcxx.roadoccupy.vo;

import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

import com.pcxx.roadoccupy.domain.enums.ComplaintStatus;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class ComplaintVO {

    private Long id;
    private Long applicationId;
    private String appCode;
    private String applicantUnit;
    private String contact;
    private String phone;
    private String roadText;
    private LocalDate date;
    private String startTime;
    private String endTime;
    private String reason;

    @Builder.Default
    private List<String> photos = new ArrayList<>();

    private ComplaintStatus status;
    private String statusLabel;
    private LocalDateTime createdAt;
    private ComplaintReplyVO reply;
}
