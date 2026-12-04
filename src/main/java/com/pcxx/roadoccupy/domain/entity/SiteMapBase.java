package com.pcxx.roadoccupy.domain.entity;

import java.time.LocalDateTime;

import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.Id;
import javax.persistence.Table;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 场内平面图元数据（版本、底图 SVG、视口）。 */
@Entity
@Table(name = "site_map")
@Getter
@Setter
@NoArgsConstructor
public class SiteMapBase {

    @Id
    private Long id;

    @Column(name = "version", length = 32)
    private String version;

    @Column(name = "project_name", length = 128)
    private String projectName;

    @Column(name = "generator", length = 64)
    private String generator;

    @Column(name = "map_updated_at")
    private LocalDateTime mapUpdatedAt;

    @Column(name = "base_kind", length = 16)
    private String baseKind;

    @Column(name = "base_view_box", length = 64)
    private String baseViewBox;

    /** 底图 SVG 源码，前端直接内联渲染。 */
    @Column(name = "base_content", columnDefinition = "TEXT")
    private String baseContent;
}
