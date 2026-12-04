package com.pcxx.roadoccupy.common;

import java.time.LocalDateTime;

import org.slf4j.MDC;

import lombok.Getter;

/** 统一响应结构：所有成功与失败都返回同一外壳，便于前端统一处理。 */
@Getter
public class ApiResponse<T> {

    /** 业务码，OK 表示成功，其余为错误码。 */
    private final String code;

    private final String message;

    private final T data;

    /** 请求链路 ID，日志中可检索。 */
    private final String traceId;

    private final LocalDateTime timestamp;

    private ApiResponse(String code, String message, T data) {
        this.code = code;
        this.message = message;
        this.data = data;
        this.traceId = MDC.get(TraceIdFilter.TRACE_ID);
        this.timestamp = LocalDateTime.now();
    }

    public static <T> ApiResponse<T> ok(T data) {
        return new ApiResponse<>(ErrorCode.OK.getCode(), "ok", data);
    }

    public static ApiResponse<Void> ok() {
        return new ApiResponse<>(ErrorCode.OK.getCode(), "ok", null);
    }

    public static <T> ApiResponse<T> fail(ErrorCode errorCode, String message, T details) {
        return new ApiResponse<>(errorCode.getCode(), message, details);
    }
}
