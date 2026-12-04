package com.pcxx.roadoccupy.dto;

import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;

import javax.validation.Valid;
import javax.validation.constraints.NotBlank;
import javax.validation.constraints.NotEmpty;
import javax.validation.constraints.NotNull;
import javax.validation.constraints.Pattern;
import javax.validation.constraints.Size;

import com.fasterxml.jackson.annotation.JsonFormat;

import lombok.Getter;
import lombok.Setter;

/** 申请单保存请求（草稿与提交共用，submit=true 表示直接提交）。 */
@Getter
@Setter
public class ApplicationSaveRequest {

    @NotBlank(message = "请填写申请单位")
    @Size(max = 128, message = "申请单位不能超过 128 字")
    private String applicantUnit;

    @NotBlank(message = "请填写联系人")
    @Size(max = 64, message = "联系人不能超过 64 字")
    private String contact;

    @NotBlank(message = "请填写联系电话")
    @Pattern(regexp = "^[0-9+\\-]{6,20}$", message = "联系电话格式不正确")
    private String phone;

    @NotBlank(message = "请填写申请原因 / 作业内容")
    @Size(max = 500, message = "作业内容不能超过 500 字")
    private String reason;

    @NotBlank(message = "请选择用途")
    private String purpose;

    @NotNull(message = "请选择申请日期")
    @JsonFormat(pattern = "yyyy-MM-dd")
    private LocalDate applyDate;

    @NotBlank(message = "请选择开始时间")
    @Pattern(regexp = "^([01]\\d|2[0-3]):[0-5]\\d$", message = "开始时间格式应为 HH:mm")
    private String startTime;

    @NotBlank(message = "请选择结束时间")
    @Pattern(regexp = "^([01]\\d|2[0-3]):[0-5]\\d$|^24:00$", message = "结束时间格式应为 HH:mm 或 24:00")
    private String endTime;

    @NotBlank(message = "请选择占道类型")
    private String defaultOccupy;

    @Valid
    @NotEmpty(message = "请至少选择一段道路")
    @Size(max = 3, message = "一条申请最多 3 段")
    private List<SegmentRequest> segments = new ArrayList<>();

    @Valid
    private List<VehicleRequest> vehicles = new ArrayList<>();

    /** 安全措施名称集合，提交时至少一项。 */
    private List<String> safety = new ArrayList<>();

    @Size(max = 500, message = "备注不能超过 500 字")
    private String remark;

    /** true 表示直接提交（PENDING），false 表示保存草稿（DRAFT）。 */
    private boolean submit;
}
