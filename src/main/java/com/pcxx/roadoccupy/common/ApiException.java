package com.pcxx.roadoccupy.common;

import lombok.Getter;

/** 业务异常：携带错误码与可选详情（例如冲突分组）。 */
@Getter
public class ApiException extends RuntimeException {

    private final ErrorCode errorCode;
    private final transient Object details;

    public ApiException(ErrorCode errorCode) {
        this(errorCode, errorCode.getDefaultMessage(), null);
    }

    public ApiException(ErrorCode errorCode, String message) {
        this(errorCode, message, null);
    }

    public ApiException(ErrorCode errorCode, String message, Object details) {
        super(message);
        this.errorCode = errorCode;
        this.details = details;
    }

    public static ApiException notFound(String message) {
        return new ApiException(ErrorCode.NOT_FOUND, message);
    }

    public static ApiException forbidden(String message) {
        return new ApiException(ErrorCode.FORBIDDEN, message);
    }

    public static ApiException invalid(String message) {
        return new ApiException(ErrorCode.INVALID_PARAM, message);
    }

    public static ApiException state(String message) {
        return new ApiException(ErrorCode.STATE_CONFLICT, message);
    }
}
