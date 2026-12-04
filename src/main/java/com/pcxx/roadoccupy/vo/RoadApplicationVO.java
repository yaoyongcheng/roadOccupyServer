package com.pcxx.roadoccupy.vo;

import java.util.ArrayList;
import java.util.List;

import com.pcxx.roadoccupy.domain.enums.AppStatus;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 总图气泡中的一条占道记录。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class RoadApplicationVO {

    private Long id;
    private String code;
    private String applicantUnit;
    private String contact;
    private String phone;
    private String purpose;
    private String occupyType;
    private String occupyText;
    private String time;

    @Builder.Default
    private List<String> vehicles = new ArrayList<>();

    private AppStatus status;
    private String statusLabel;
    private boolean conflict;
}
