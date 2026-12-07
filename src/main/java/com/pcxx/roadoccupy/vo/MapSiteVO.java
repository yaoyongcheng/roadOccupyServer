package com.pcxx.roadoccupy.vo;

import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;

import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Getter;
import lombok.NoArgsConstructor;
import lombok.Setter;

/** 场内平面图（底图 + 道路要素），供画布渲染与路段选择。 */
@Getter
@Setter
@Builder
@NoArgsConstructor
@AllArgsConstructor
public class MapSiteVO {

    private String version;
    private String generator;
    private String projectName;
    private LocalDateTime updatedAt;
    private Base base;

    @Builder.Default
    private List<Feature> features = new ArrayList<>();

    /**
     * 建筑名标签：锚点（落在建筑内部）+ 建筑外接框尺寸。
     * <p>前端画布按「固定屏幕字号」围绕锚点绘制，放大缩小时字号不变、位置不漂。
     */
    @Builder.Default
    private List<Label> labels = new ArrayList<>();

    @Getter
    @Setter
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class Label {
        private String name;
        private double x;
        private double y;
        private double w;
        private double h;
    }

    @Getter
    @Setter
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class Base {
        private String kind;
        private String viewBox;
        private String content;
    }

    @Getter
    @Setter
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class Feature {
        private String id;
        private String type;
        private String name;
        private String area;
        private Geometry geometry;
        private Props props;
    }

    @Getter
    @Setter
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class Geometry {
        private String kind;
        private Object points;
        private double lengthM;
    }

    @Getter
    @Setter
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class Props {
        private double width;
        private boolean allowHalf;
    }
}
