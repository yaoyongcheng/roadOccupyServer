package com.pcxx.roadoccupy.security;

import javax.servlet.http.HttpServletRequest;

import com.pcxx.roadoccupy.common.ErrorCode;

/**
 * 令牌校验失败的具体原因，由 {@link JwtAuthenticationFilter} 写入请求属性，
 * 供 {@link RestAuthenticationEntryPoint} 生成对应提示，便于前端判断是否需要跳转登录。
 */
public enum AuthFailure {

    /** 完全没带 Authorization 头。 */
    MISSING(ErrorCode.UNAUTHORIZED),
    /** 带了令牌但已过有效期。 */
    EXPIRED(ErrorCode.TOKEN_EXPIRED),
    /** 签名错误、格式不正确等。 */
    INVALID(ErrorCode.TOKEN_INVALID),
    /** 令牌本身有效，但对应账号已不存在或被停用。 */
    DISABLED(ErrorCode.TOKEN_INVALID);

    private static final String ATTRIBUTE = AuthFailure.class.getName();

    private final ErrorCode errorCode;

    AuthFailure(ErrorCode errorCode) {
        this.errorCode = errorCode;
    }

    public ErrorCode getErrorCode() {
        return errorCode;
    }

    static void mark(HttpServletRequest request, AuthFailure failure) {
        request.setAttribute(ATTRIBUTE, failure);
    }

    /** 读取本次请求的失败原因，未标记时按「未携带令牌」处理。 */
    static AuthFailure of(HttpServletRequest request) {
        Object value = request.getAttribute(ATTRIBUTE);
        return value instanceof AuthFailure ? (AuthFailure) value : MISSING;
    }
}
