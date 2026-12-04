package com.pcxx.roadoccupy.domain.entity;

import java.time.LocalDateTime;

import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.EnumType;
import javax.persistence.Enumerated;
import javax.persistence.GeneratedValue;
import javax.persistence.GenerationType;
import javax.persistence.Id;
import javax.persistence.Table;

import com.pcxx.roadoccupy.domain.enums.Role;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 系统用户（劳务分包人员 / 场保部管理人员）。 */
@Entity
@Table(name = "sys_user")
@Getter
@Setter
@NoArgsConstructor
public class User {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "account", nullable = false, length = 64)
    private String account;

    @Column(name = "password_hash", nullable = false, length = 100)
    private String passwordHash;

    @Column(name = "name", nullable = false, length = 64)
    private String name;

    /** 所属单位，例如「中建三局劳务」「场保部」。 */
    @Column(name = "unit", nullable = false, length = 128)
    private String unit;

    @Column(name = "phone", nullable = false, length = 32)
    private String phone;

    /** 身份描述，例如「劳务分包人员」「项目管理人员」。 */
    @Column(name = "title", nullable = false, length = 64)
    private String title;

    @Enumerated(EnumType.STRING)
    @Column(name = "role", nullable = false, length = 16)
    private Role role;

    @Column(name = "enabled", nullable = false)
    private boolean enabled = true;

    @Column(name = "created_at", nullable = false)
    private LocalDateTime createdAt;

    @Column(name = "updated_at", nullable = false)
    private LocalDateTime updatedAt;
}
