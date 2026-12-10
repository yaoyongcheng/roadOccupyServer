-- =============================================================================
-- 水平交通临时占道综合管理系统 V7：跨日时段与按路段录入车辆
--
-- 背景（对齐设计稿「选择占道位置」页）：
--   1) 占道时段由「当日内起止」扩展为「当日 18:00 → 次日 18:00」，
--      需要记录结束日期；为空表示旧的当日单据，行为保持不变。
--   2) 车辆由「申请级」下沉到「路段级」：每辆车绑定一条路段，
--      并各自带占道方式、起止时段与地图点位（沿路段里程，米）。
--      segment_id / 时段 / 点位为空表示旧的申请级车辆，仍按原样展示。
-- =============================================================================

ALTER TABLE occupy_application
    ADD COLUMN apply_end_date DATE NULL AFTER apply_date;

ALTER TABLE occupy_vehicle
    ADD COLUMN segment_id BIGINT NULL AFTER application_id,
    ADD COLUMN start_time VARCHAR(5) NULL AFTER quantity,
    ADD COLUMN end_time VARCHAR(5) NULL AFTER start_time,
    ADD COLUMN occupy_type VARCHAR(8) NULL AFTER end_time,
    ADD COLUMN at_m INT NULL AFTER occupy_type,
    ADD KEY idx_occupy_vehicle_segment (segment_id);
