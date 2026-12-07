package com.pcxx.roadoccupy.domain.entity;

import java.time.LocalDateTime;

import javax.persistence.Basic;
import javax.persistence.Column;
import javax.persistence.Entity;
import javax.persistence.FetchType;
import javax.persistence.GeneratedValue;
import javax.persistence.GenerationType;
import javax.persistence.Id;
import javax.persistence.Lob;
import javax.persistence.Table;

import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/**
 * 快照对应的版本预览图（源系统地图编辑器截图，PNG 原图）。
 * <p>
 * 这张图是编辑器视野的截图，视野范围没有和经纬度绑定，因此只作预览/留档，
 * 不参与底图渲染与坐标换算。
 */
@Entity
@Table(name = "map_snapshot_picture")
@Getter
@Setter
@NoArgsConstructor
public class MapSnapshotPicture {

    @Id
    @GeneratedValue(strategy = GenerationType.IDENTITY)
    private Long id;

    @Column(name = "snapshot_id", nullable = false)
    private Long snapshotId;

    @Column(name = "source_picture_id")
    private Long sourcePictureId;

    @Column(name = "picture_name", length = 255)
    private String pictureName;

    @Column(name = "content_type", length = 64, nullable = false)
    private String contentType;

    @Column(name = "byte_size", nullable = false)
    private Integer byteSize;

    /** PNG 原图。查询图片时才读取，列表接口不加载。 */
    @Lob
    @Basic(fetch = FetchType.LAZY)
    @Column(name = "content", columnDefinition = "LONGBLOB", nullable = false)
    private byte[] content;

    @Column(name = "fetched_at", nullable = false)
    private LocalDateTime fetchedAt;
}
