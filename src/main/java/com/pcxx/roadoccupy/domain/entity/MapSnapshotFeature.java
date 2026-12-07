package com.pcxx.roadoccupy.domain.entity;

import java.math.BigDecimal;

import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.GeneratedValue;
import javax.persistence.GenerationType;
import javax.persistence.Id;
import javax.persistence.Table;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 快照里的一条地图要素（道路 / 地块 / 点位）。 */
@Entity
@Table(name = "map_snapshot_feature")
@Getter
@Setter
@NoArgsConstructor
public class MapSnapshotFeature {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "snapshot_id", nullable = false)
    private Long snapshotId;

    @Column(name = "feature_id", length = 64, nullable = false)
    private String featureId;

    @Column(name = "feature_type", length = 16, nullable = false)
    private String featureType;

    @Column(name = "source_id")
    private Long sourceId;

    @Column(name = "name", length = 128)
    private String name;

    @Column(name = "geometry_json", columnDefinition = "TEXT", nullable = false)
    private String geometryJson;

    @Column(name = "source_geometry", columnDefinition = "TEXT")
    private String sourceGeometry;

    @Column(name = "length_m")
    private BigDecimal lengthM;

    @Column(name = "width_m")
    private BigDecimal widthM;

    @Column(name = "allow_half")
    private Boolean allowHalf;

    @Column(name = "area", length = 16)
    private String area;

    @Column(name = "z_index")
    private Integer zIndex;

    @Column(name = "sort_no")
    private Integer sortNo;
}
