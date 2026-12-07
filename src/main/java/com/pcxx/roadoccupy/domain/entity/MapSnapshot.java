package com.pcxx.roadoccupy.domain.entity;

import java.time.LocalDateTime;

import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.GeneratedValue;
import javax.persistence.GenerationType;
import javax.persistence.Id;
import javax.persistence.Table;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 一次源系统地图同步的版本级快照。 */
@Entity
@Table(name = "map_snapshot")
@Getter
@Setter
@NoArgsConstructor
public class MapSnapshot {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "system_code", length = 64, nullable = false)
    private String systemCode;

    @Column(name = "project_id", length = 64, nullable = false)
    private String projectId;

    @Column(name = "version_id", nullable = false)
    private Long versionId;

    @Column(name = "version_name", length = 64)
    private String versionName;

    @Column(name = "version_desc", length = 255)
    private String versionDesc;

    @Column(name = "source_updated_at")
    private LocalDateTime sourceUpdatedAt;

    @Column(name = "fetched_at", nullable = false)
    private LocalDateTime fetchedAt;

    @Column(name = "view_w", nullable = false)
    private Integer viewW;

    @Column(name = "view_h", nullable = false)
    private Integer viewH;

    @Column(name = "base_svg", columnDefinition = "MEDIUMTEXT", nullable = false)
    private String baseSvg;

    @Column(name = "polygon_count", nullable = false)
    private Integer polygonCount;

    @Column(name = "line_count", nullable = false)
    private Integer lineCount;

    @Column(name = "point_count", nullable = false)
    private Integer pointCount;

    @Column(name = "road_count", nullable = false)
    private Integer roadCount;

    @Column(name = "is_current", nullable = false)
    private Boolean current;

    @Column(name = "created_at", nullable = false)
    private LocalDateTime createdAt;
}
