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

/** 投诉现场照片（最多 3 张）。 */
@Entity
@Table(name = "complaint_photo")
@Getter
@Setter
@NoArgsConstructor
public class ComplaintPhoto {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @ManyToOne(fetch = FetchType.LAZY, optional = false)
    @JoinColumn(name = "complaint_id", nullable = false)
    private Complaint complaint;

    /** 图片地址或前端压缩后的 data URL（V4 起放宽为 MEDIUMTEXT）。 */
    @Column(name = "photo_url", nullable = false, columnDefinition = "MEDIUMTEXT")
    private String photoUrl;

    @Column(name = "sort_no", nullable = false)
    private int sortNo;
}
