package com.pcxx.roadoccupy.domain.entity;

import java.math.BigDecimal;

import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.Id;
import javax.persistence.Table;
import javax.persistence.Transient;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/**
 * 场内道路要素（对应设计稿 site-map.json 的 ROAD 要素）。
 *
 * <p>占道申请只绑定道路 id，不绑定像素；里程以米为单位。</p>
 */
@Entity
@Table(name = "road")
@Getter
@Setter
@NoArgsConstructor
public class Road {

    @Id
    @Column(name = "feature_id", length = 32)
    private String featureId;

    @Column(name = "name", nullable = false, length = 128)
    private String name;

    @Column(name = "area", nullable = false, length = 32)
    private String area;

    @Column(name = "road_type", nullable = false, length = 16)
    private String roadType = "ROAD";

    /** 折线坐标点，格式 [[x,y],[x,y]]，供前端底图叠加使用。 */
    @Column(name = "points_json", nullable = false, length = 2000)
    private String pointsJson;

    @Column(name = "length_m", nullable = false, precision = 8, scale = 1)
    private BigDecimal lengthM;

    @Column(name = "width_m", precision = 6, scale = 1)
    private BigDecimal widthM;

    /** 是否允许半幅占道，false 表示只能全幅。 */
    @Column(name = "allow_half", nullable = false)
    private boolean allowHalf = true;

    @Column(name = "sort_no", nullable = false)
    private int sortNo;

    /**
     * 源系统原始经纬度串（"lng,lat;lng,lat"）。
     * <p>仅供地图快照同步写库使用，不进 {@code road} 表结构。</p>
     */
    @Transient
    private String sourceGeometry;
}
