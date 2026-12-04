package com.pcxx.roadoccupy.common;

import org.springframework.http.HttpStatus;

/** 错误码字典：HTTP 状态 + 业务码 + 默认文案。 */
public enum ErrorCode {

    OK(HttpStatus.OK, "OK", "成功"),
    INVALID_PARAM(HttpStatus.BAD_REQUEST, "INVALID_PARAM", "请求参数不合法"),
    VALIDATION_ERROR(HttpStatus.BAD_REQUEST, "VALIDATION_ERROR", "参数校验失败"),
    OCCUPY_DEADLINE_PASSED(HttpStatus.BAD_REQUEST, "OCCUPY_DEADLINE_PASSED", "今日申请已截止，请线下与场保部沟通"),
    UNAUTHORIZED(HttpStatus.UNAUTHORIZED, "UNAUTHORIZED", "未携带访问令牌，请登录后再使用"),
    TOKEN_EXPIRED(HttpStatus.UNAUTHORIZED, "TOKEN_EXPIRED", "登录已过期，请重新登录后再使用"),
    TOKEN_INVALID(HttpStatus.UNAUTHORIZED, "TOKEN_INVALID", "登录凭证无效，请重新登录后再使用"),
    BAD_CREDENTIALS(HttpStatus.UNAUTHORIZED, "BAD_CREDENTIALS", "账号或密码不正确"),
    FORBIDDEN(HttpStatus.FORBIDDEN, "FORBIDDEN", "无权访问该资源"),
    NOT_FOUND(HttpStatus.NOT_FOUND, "NOT_FOUND", "资源不存在"),
    STATE_CONFLICT(HttpStatus.CONFLICT, "STATE_CONFLICT", "当前状态不允许该操作"),
    COMPLAINT_ALREADY_REPLIED(HttpStatus.CONFLICT, "COMPLAINT_ALREADY_REPLIED", "这条投诉已回复"),
    CONFLICT_EXISTS(HttpStatus.CONFLICT, "CONFLICT_EXISTS", "仍有路段存在冲突，请确认后强制生成"),
    INTERNAL_ERROR(HttpStatus.INTERNAL_SERVER_ERROR, "INTERNAL_ERROR", "服务器内部错误");

    private final HttpStatus httpStatus;
    private final String code;
    private final String defaultMessage;

    ErrorCode(HttpStatus httpStatus, String code, String defaultMessage) {
        this.httpStatus = httpStatus;
        this.code = code;
        this.defaultMessage = defaultMessage;
    }

    public HttpStatus getHttpStatus() {
        return httpStatus;
    }

    public String getCode() {
        return code;
    }

    public String getDefaultMessage() {
        return defaultMessage;
    }
}
