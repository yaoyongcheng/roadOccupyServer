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

/** 安全措施明细（交通警示标志、警戒线、指挥人员……）。 */
@Entity
@Table(name = "occupy_safety")
@Getter
@Setter
@NoArgsConstructor
public class ApplicationSafety {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @ManyToOne(fetch = FetchType.LAZY, optional = false)
    @JoinColumn(name = "application_id", nullable = false)
    private Application application;

    @Column(name = "measure", nullable = false, length = 32)
    private String measure;

    @Column(name = "sort_no", nullable = false)
    private int sortNo;
}
