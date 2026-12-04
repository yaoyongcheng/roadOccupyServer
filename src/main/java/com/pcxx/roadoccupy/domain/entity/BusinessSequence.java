package com.pcxx.roadoccupy.domain.entity;

import java.time.LocalDate;

import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.Id;
import javax.persistence.Table;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/**
 * 单号日流水：按申请日期生成 ZD-yyyyMMdd-001。
 *
 * <p>通过行锁（SELECT ... FOR UPDATE）保证多实例下不重号。</p>
 */
@Entity
@Table(name = "business_sequence")
@Getter
@Setter
@NoArgsConstructor
public class BusinessSequence {

    @Id
    @Column(name = "biz_date")
    private LocalDate bizDate;

    @Column(name = "prefix", nullable = false, length = 16)
    private String prefix;

    @Column(name = "current_value", nullable = false)
    private int currentValue;
}
