-- =============================================================================
-- 水平交通临时占道综合管理系统 V6：源系统地图资源快照
--
-- 背景：地图源系统（武汉楚能二期项目 v6）的资源由三部分组成：
--   1) 矢量几何 polygons / polylines / points，坐标为 GCJ-02 经纬度；
--   2) 版本元数据 /api/map/map-versions/{id}；
--   3) 版本预览图 /api/map/map-version-pictures/version/{id} → image/{pictureId}（PNG 截图）。
-- 这里把一次完整拉取的结果整体落库，运行时不再依赖外网；拉取失败也能用上次快照。
--
-- 三张表：
--   map_snapshot          一次同步的版本级快照（底图 SVG + 视口 + 计数）
--   map_snapshot_feature  该次同步的全部要素（道路/地块/点位，含原始经纬度）
--   map_snapshot_picture  该次同步抓到的预览截图（PNG 原图）
-- =============================================================================

CREATE TABLE map_snapshot (
    id BIGINT NOT NULL AUTO_INCREMENT,
    system_code VARCHAR(64) NOT NULL,
    project_id VARCHAR(64) NOT NULL,
    version_id BIGINT NOT NULL,
    version_name VARCHAR(64) NULL,
    version_desc VARCHAR(255) NULL,
    source_updated_at DATETIME NULL,
    fetched_at DATETIME NOT NULL,
    -- 投影后的视口尺寸，前端按它换算线宽与字号
    view_w INT NOT NULL,
    view_h INT NOT NULL,
    -- 由矢量投影生成的底图 SVG（地块 + 路网），前端直接内联渲染
    base_svg MEDIUMTEXT NOT NULL,
    polygon_count INT NOT NULL DEFAULT 0,
    line_count INT NOT NULL DEFAULT 0,
    point_count INT NOT NULL DEFAULT 0,
    road_count INT NOT NULL DEFAULT 0,
    -- 同一系统只保留一条当前快照，历史快照留档便于回滚
    is_current BOOLEAN NOT NULL DEFAULT TRUE,
    created_at DATETIME NOT NULL,
    PRIMARY KEY (id),
    KEY idx_map_snapshot_current (system_code, is_current, id),
    KEY idx_map_snapshot_version (system_code, version_id)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;

CREATE TABLE map_snapshot_feature (
    id BIGINT NOT NULL AUTO_INCREMENT,
    snapshot_id BIGINT NOT NULL,
    -- 本系统要素 id（道路 L{源id}、地块 B{源id}、点位 P{源id}），与业务单据里的 featureId 对应
    feature_id VARCHAR(64) NOT NULL,
    -- ROAD / PARCEL / POINT
    feature_type VARCHAR(16) NOT NULL,
    -- 源系统主键，便于回溯
    source_id BIGINT NULL,
    name VARCHAR(128) NULL,
    -- 投影到视口后的坐标（道路/地块为折线点串，点位为单点）
    geometry_json TEXT NOT NULL,
    -- 源系统原始经纬度串，保留完整资源，换投影方式时可重算
    source_geometry TEXT NULL,
    length_m DECIMAL(10, 1) NULL,
    width_m DECIMAL(10, 1) NULL,
    allow_half BOOLEAN NULL,
    area VARCHAR(16) NULL,
    z_index INT NULL,
    sort_no INT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uk_map_feature (snapshot_id, feature_id),
    KEY idx_map_feature_type (snapshot_id, feature_type)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;

CREATE TABLE map_snapshot_picture (
    id BIGINT NOT NULL AUTO_INCREMENT,
    snapshot_id BIGINT NOT NULL,
    -- 源系统图片主键（/map-version-pictures/image/{id} 里的 id）
    source_picture_id BIGINT NULL,
    picture_name VARCHAR(255) NULL,
    content_type VARCHAR(64) NOT NULL DEFAULT 'image/png',
    byte_size INT NOT NULL DEFAULT 0,
    content LONGBLOB NOT NULL,
    fetched_at DATETIME NOT NULL,
    PRIMARY KEY (id),
    KEY idx_map_picture_snapshot (snapshot_id)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_general_ci;
