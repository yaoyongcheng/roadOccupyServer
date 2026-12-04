package com.pcxx.roadoccupy.vo;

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
public class LoginVO {

    private String tokenType;
    private String accessToken;
    private String refreshToken;
    /** 访问令牌有效期（秒）。 */
    private long expiresIn;
    private UserVO user;
}
