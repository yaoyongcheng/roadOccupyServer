package com.pcxx.roadoccupy.vo;

import java.time.LocalDateTime;

import lombok.Builder;
import lombok.Getter;

/** 地图资源快照的概要信息（同步接口与状态查询返回）。 */
@Getter
@Builder
public class MapSnapshotVO {

    private final Long id;
    private final String systemCode;
    private final String projectId;
    private final Long versionId;
    private final String versionName;
    private final String versionDesc;
    private final LocalDateTime sourceUpdatedAt;
    private final LocalDateTime fetchedAt;
    /** 投影视口尺寸，前端据此换算线宽与字号。 */
    private final Integer viewWidth;
    private final Integer viewHeight;
    private final Integer polygonCount;
    private final Integer lineCount;
    private final Integer pointCount;
    private final Integer roadCount;
    /** 预览截图信息，没有截图时为 null。 */
    private final String pictureName;
    private final Integer pictureBytes;
}
