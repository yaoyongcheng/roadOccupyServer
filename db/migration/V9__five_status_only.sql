-- V9 单据状态收敛为五种：草稿 / 待审批 / 预审批 / 已审批 / 已驳回
--
-- 背景：以前 APPROVED 的单据过了占道时段会被定时任务改成 EXPIRED（已完成），
-- 于是同一张单在列表里既是「已审批」又是「已完成」，筛选各档之和与「全部」对不上。
-- 现在状态只表达审批结论，占道有没有结束由 `apply_date + start_time/end_time` 判断，
-- 因此把历史 EXPIRED 全部并回 APPROVED，并停止该派生状态。

UPDATE occupy_application
SET status = 'APPROVED'
WHERE status = 'EXPIRED';

-- 历史记录里的动作文案同步去掉「已完成」（记录本身与时间保留，不动 updated_at 以免列表顺序变化）
UPDATE application_history
SET action = '占道结束'
WHERE action = '占道结束，已完成';
