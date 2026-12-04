package com.pcxx.roadoccupy.security;

import java.util.Collection;
import java.util.Collections;

import org.springframework.security.core.GrantedAuthority;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.userdetails.UserDetails;

import com.pcxx.roadoccupy.domain.entity.User;
import com.pcxx.roadoccupy.domain.enums.Role;

import lombok.Getter;

/** 登录用户上下文，随请求存放于 SecurityContext。 */
@Getter
public class UserPrincipal implements UserDetails {

    private final Long id;
    private final String account;
    private final String name;
    private final String unit;
    private final String phone;
    private final String title;
    private final Role role;

    public UserPrincipal(Long id, String account, String name, String unit, String phone, String title, Role role) {
        this.id = id;
        this.account = account;
        this.name = name;
        this.unit = unit;
        this.phone = phone;
        this.title = title;
        this.role = role;
    }

    public static UserPrincipal of(User user) {
        return new UserPrincipal(user.getId(), user.getAccount(), user.getName(), user.getUnit(), user.getPhone(),
                user.getTitle(), user.getRole());
    }

    public boolean isManager() {
        return role == Role.MANAGER;
    }

    @Override
    public Collection<? extends GrantedAuthority> getAuthorities() {
        return Collections.singletonList(new SimpleGrantedAuthority("ROLE_" + role.name()));
    }

    @Override
    public String getPassword() {
        return "";
    }

    @Override
    public String getUsername() {
        return account;
    }

    @Override
    public boolean isAccountNonExpired() {
        return true;
    }

    @Override
    public boolean isAccountNonLocked() {
        return true;
    }

    @Override
    public boolean isCredentialsNonExpired() {
        return true;
    }

    @Override
    public boolean isEnabled() {
        return true;
    }
}
