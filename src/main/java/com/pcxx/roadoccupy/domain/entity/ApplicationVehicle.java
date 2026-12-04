package com.pcxx.roadoccupy.domain.entity;

import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.FetchType;
import javax.persistence.GeneratedValue;
import javax.persistence.GenerationType;
import javax.persistence.Id;
import javax.persistence.JoinColumn;
import javax.persistence.ManyToOne;
import javax.persistence.Table;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 占道车辆设备明细。 */
@Entity
@Table(name = "occupy_vehicle")
@Getter
@Setter
@NoArgsConstructor
public class ApplicationVehicle {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @ManyToOne(fetch = FetchType.LAZY, optional = false)
    @JoinColumn(name = "application_id", nullable = false)
    private Application application;

    /** 车辆类型：汽车吊 / 天泵 / 随车吊 / 地泵 / 混凝土泵车 / 其他。 */
    @Column(name = "vehicle_type", nullable = false, length = 32)
    private String vehicleType;

    @Column(name = "quantity", nullable = false)
    private int quantity;

    /** 类型为「其他」时填写名称，例如运输车、电缆盘。 */
    @Column(name = "note", length = 64)
    private String note;

    @Column(name = "sort_no", nullable = false)
    private int sortNo;
}
