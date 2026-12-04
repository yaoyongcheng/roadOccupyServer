package com.pcxx.roadoccupy.domain.entity;

import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.EnumType;
import javax.persistence.Enumerated;
import javax.persistence.FetchType;
import javax.persistence.GeneratedValue;
import javax.persistence.GenerationType;
import javax.persistence.Id;
import javax.persistence.JoinColumn;
import javax.persistence.ManyToOne;
import javax.persistence.Table;

import com.pcxx.roadoccupy.domain.enums.OccupyType;
import com.pcxx.roadoccupy.domain.enums.RangeMode;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 占道路段明细：一条申请绑定一段道路里程。 */
@Entity
@Table(name = "occupy_segment")
@Getter
@Setter
@NoArgsConstructor
public class ApplicationSegment {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @ManyToOne(fetch = FetchType.LAZY, optional = false)
    @JoinColumn(name = "application_id", nullable = false)
    private Application application;

    @Column(name = "feature_id", nullable = false, length = 32)
    private String featureId;

    @Enumerated(EnumType.STRING)
    @Column(name = "range_mode", nullable = false, length = 16)
    private RangeMode rangeMode = RangeMode.ALL;

    /** 起始里程（米）。 */
    @Column(name = "start_m", nullable = false)
    private int startM;

    /** 结束里程（米）。 */
    @Column(name = "end_m", nullable = false)
    private int endM;

    @Enumerated(EnumType.STRING)
    @Column(name = "occupy_type", nullable = false, length = 8)
    private OccupyType occupyType;

    @Column(name = "sort_no", nullable = false)
    private int sortNo;
}
