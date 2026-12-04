package com.pcxx.roadoccupy.vo;

import com.pcxx.roadoccupy.domain.enums.Role;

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
public class UserVO {

    private Long id;
    private String account;
    private String name;
    private String unit;
    private String phone;
    private String title;
    private Role role;
    private String roleLabel;
}
