-- =============================================================================
-- 水平交通临时占道综合管理系统 V3：演示单据
-- 日期相对启动日生成：昨日 1 张（启动后自动置为已完成）、今日 2 张、
-- 明日 9 张（含 2 组冲突：vAm 全幅/全幅严重冲突、vEm 半幅/全幅一般冲突）。
-- =============================================================================

INSERT INTO occupy_application
(id, code, owner_id, applicant_unit, unit_short, contact, phone, reason, purpose, apply_date, start_time, end_time,
 default_occupy, status, source, remark, submitted_at, approver_id, approver_name, approver_dept, approved_at,
 approval_opinion, approval_action, adjust_note, created_at, updated_at) VALUES

(1001, 'ZD-${yesterdayCompact}-001', 1, '中建三局劳务', '三局', '张伟', '13812348001', '昨日钢筋进场卸车', '材料堆放',
 '${yesterday}', '08:00', '12:00', 'HALF', 'APPROVED', 'LABOR', '', '${yesterday} 15:00:00',
 2, '鲍铸', '场保部', '${yesterday} 16:30:00', '同意昨日半幅卸车', 'APPROVE', NULL,
 '${yesterday} 14:40:00', '${yesterday} 16:30:00'),

(1002, 'ZD-${todayCompact}-001', 6, '中建三局安装', '安装', '周宁', '13300001006', '夜间材料运输进场', '其他',
 '${today}', '18:00', '22:00', 'FULL', 'APPROVED', 'LABOR', '今晚进场，走西侧主干', '${yesterday} 15:10:00',
 2, '鲍铸', '场保部', '${yesterday} 16:40:00', '同意今晚全幅，须设夜间红灯和指挥人员', 'APPROVE', NULL,
 '${yesterday} 15:04:00', '${yesterday} 16:40:00'),

(1003, 'ZD-${todayCompact}-002', 1, '中建三局劳务', '三局', '张伟', '13812348001', '西区钢筋绑扎材料周转', '材料堆放',
 '${today}', '08:00', '17:30', 'HALF', 'APPROVED', 'LABOR', '', '${yesterday} 14:20:00',
 2, '鲍铸', '场保部', '${yesterday} 16:50:00', '同意半幅，保留一侧通行', 'APPROVE', NULL,
 '${yesterday} 14:12:00', '${yesterday} 16:50:00'),

(1004, 'ZD-${tomorrowCompact}-001', 1, '中建三局劳务', '三局', '张伟', '13812348001', '主厂房东侧钢梁吊装，汽车吊占道', '钢结构吊装',
 '${tomorrow}', '08:00', '12:00', 'FULL', 'PENDING', 'LABOR', '', '${today} 08:25:00',
 NULL, NULL, NULL, NULL, NULL, NULL, NULL,
 '${today} 08:20:00', '${today} 08:25:00'),

(1005, 'ZD-${tomorrowCompact}-002', 3, '中建三局钢构', '钢构', '李强', '13700001002', '东段屋面钢构吊装', '钢结构吊装',
 '${tomorrow}', '10:00', '14:00', 'FULL', 'PENDING', 'LABOR', '', '${today} 08:35:00',
 NULL, NULL, NULL, NULL, NULL, NULL, NULL,
 '${today} 08:30:00', '${today} 08:35:00'),

(1006, 'ZD-${tomorrowCompact}-003', 4, '浙江建工混凝土', '浙建', '王磊', '13600001003', '二层梁板混凝土浇筑', '混凝土浇筑',
 '${tomorrow}', '13:00', '17:00', 'HALF', 'PENDING', 'LABOR', '', '${today} 08:45:00',
 NULL, NULL, NULL, NULL, NULL, NULL, NULL,
 '${today} 08:40:00', '${today} 08:45:00'),

(1007, 'ZD-${tomorrowCompact}-004', 5, '上海宝冶构件', '宝冶', '赵敏', '13500001004', '预制构件卸车', '构件卸车',
 '${tomorrow}', '15:00', '18:00', 'FULL', 'PENDING', 'LABOR', '', '${today} 08:55:00',
 NULL, NULL, NULL, NULL, NULL, NULL, NULL,
 '${today} 08:50:00', '${today} 08:55:00'),

(1008, 'ZD-${tomorrowCompact}-005', 8, '江苏南通劳务', '南通', '陈刚', '13400001005', '钢筋半成品临时堆放', '材料堆放',
 '${tomorrow}', '08:00', '11:30', 'HALF', 'PENDING', 'LABOR', '', '${today} 09:05:00',
 NULL, NULL, NULL, NULL, NULL, NULL, NULL,
 '${today} 09:00:00', '${today} 09:05:00'),

(1009, 'ZD-${tomorrowCompact}-006', 7, '华西屋面', '华西', '孙涛', '13200001007', '屋面压瓦车占道', '其他',
 '${tomorrow}', '07:00', '09:30', 'FULL', 'APPROVED', 'LABOR', '6#路不允许半幅，申请全幅', '${today} 08:10:00',
 2, '鲍铸', '场保部', '${today} 08:40:00', '同意明早全幅，9:30 前恢复通行', 'APPROVE', NULL,
 '${today} 08:04:00', '${today} 08:40:00'),

(1010, 'ZD-${tomorrowCompact}-007', 1, '中建三局劳务', '三局', '张伟', '13812348001', '联络道临时卸货', '构件卸车',
 '${tomorrow}', '08:00', '10:00', 'HALF', 'REJECTED', 'LABOR', '', '${today} 09:20:00',
 2, '鲍铸', '场保部', '${today} 09:50:00', '时段不合适，与上午浇筑交叉', 'REJECT', NULL,
 '${today} 09:15:00', '${today} 09:50:00'),

(1011, 'ZD-${tomorrowCompact}-008', 1, '中建三局劳务', '三局', '张伟', '13812348001', '待补充：危废库南路夜间材料周转', '材料堆放',
 '${tomorrow}', '19:00', '21:30', 'HALF', 'DRAFT', 'LABOR', '', NULL,
 NULL, NULL, NULL, NULL, NULL, NULL, NULL,
 '${now}', '${now}'),

(1012, 'ZD-${tomorrowCompact}-009', 2, '安徽送变电', '送变电', '鲍铸', '13900002222', '口头协调补录：动力电芯东路中段半幅电缆盘占用', '材料堆放',
 '${tomorrow}', '10:30', '12:00', 'HALF', 'APPROVED', 'MANAGER', '', '${today} 10:48:00',
 2, '鲍铸', '场保部', '${today} 10:48:00', '管理员现场补录', 'APPROVE', NULL,
 '${today} 10:48:00', '${today} 10:48:00');

-- 占道路段
INSERT INTO occupy_segment (application_id, feature_id, range_mode, start_m, end_m, occupy_type, sort_no) VALUES
(1001, 'vWs', 'CUSTOM', 0, 50, 'HALF', 0),
(1002, 'vBn', 'ALL', 0, 80, 'FULL', 0),
(1003, 'h4m', 'ALL', 0, 70, 'HALF', 0),
(1004, 'vAm', 'ALL', 0, 60, 'FULL', 0),
(1005, 'vAm', 'CUSTOM', 0, 45, 'FULL', 0),
(1006, 'vEm', 'ALL', 0, 80, 'HALF', 0),
(1007, 'vEm', 'CUSTOM', 20, 70, 'FULL', 0),
(1008, 'h2w', 'ALL', 0, 80, 'HALF', 0),
(1009, 'hSe', 'ALL', 0, 110, 'FULL', 0),
(1010, 'h4w', 'CUSTOM', 0, 60, 'HALF', 0),
(1011, 'h3e', 'ALL', 0, 90, 'HALF', 0),
(1012, 'h3e', 'ALL', 0, 90, 'HALF', 0);

-- 车辆设备
INSERT INTO occupy_vehicle (application_id, vehicle_type, quantity, note, sort_no) VALUES
(1001, '随车吊', 1, NULL, 0),
(1002, '其他', 2, '运输车', 0),
(1003, '地泵', 1, NULL, 0),
(1004, '汽车吊', 1, NULL, 0),
(1005, '汽车吊', 2, NULL, 0),
(1006, '天泵', 1, NULL, 0),
(1006, '混凝土泵车', 1, NULL, 1),
(1007, '随车吊', 1, NULL, 0),
(1008, '地泵', 1, NULL, 0),
(1009, '其他', 1, '屋压瓦车', 0),
(1010, '随车吊', 1, NULL, 0),
(1012, '其他', 1, '电缆盘', 0);

-- 安全措施
INSERT INTO occupy_safety (application_id, measure, sort_no) VALUES
(1001, '交通警示标志', 0), (1001, '指挥人员', 1),
(1002, '交通警示标志', 0), (1002, '夜间红灯', 1), (1002, '指挥人员', 2), (1002, '路锥', 3),
(1003, '交通警示标志', 0), (1003, '指挥人员', 1),
(1004, '交通警示标志', 0), (1004, '警戒线', 1), (1004, '指挥人员', 2),
(1005, '交通警示标志', 0), (1005, '警戒线', 1), (1005, '指挥人员', 2), (1005, '路锥', 3),
(1006, '交通警示标志', 0), (1006, '指挥人员', 1), (1006, '路锥', 2),
(1007, '交通警示标志', 0), (1007, '警戒线', 1), (1007, '指挥人员', 2), (1007, '路锥', 3),
(1008, '交通警示标志', 0), (1008, '围栏栏杆', 1), (1008, '指挥人员', 2),
(1009, '交通警示标志', 0), (1009, '夜间红灯', 1), (1009, '指挥人员', 2), (1009, '路锥', 3),
(1010, '交通警示标志', 0), (1010, '路锥', 1),
(1011, '交通警示标志', 0), (1011, '夜间红灯', 1), (1011, '路锥', 2),
(1012, '交通警示标志', 0), (1012, '夜间红灯', 1), (1012, '路锥', 2);

-- 处理记录
INSERT INTO application_history (application_id, action, operator_id, operator_name, occurred_at, changes_json) VALUES
(1001, '提交申请', 1, '张伟', '${yesterday} 15:00:00', NULL),
(1001, '审批通过', 2, '鲍铸', '${yesterday} 16:30:00', NULL),
(1002, '提交申请', 6, '周宁', '${yesterday} 15:10:00', NULL),
(1002, '审批通过', 2, '鲍铸', '${yesterday} 16:40:00', NULL),
(1003, '提交申请', 1, '张伟', '${yesterday} 14:20:00', NULL),
(1003, '审批通过', 2, '鲍铸', '${yesterday} 16:50:00', NULL),
(1004, '提交申请', 1, '张伟', '${today} 08:25:00', NULL),
(1005, '提交申请', 3, '李强', '${today} 08:35:00', NULL),
(1006, '提交申请', 4, '王磊', '${today} 08:45:00', NULL),
(1007, '提交申请', 5, '赵敏', '${today} 08:55:00', NULL),
(1008, '提交申请', 8, '陈刚', '${today} 09:05:00', NULL),
(1009, '提交申请', 7, '孙涛', '${today} 08:10:00', NULL),
(1009, '审批通过', 2, '鲍铸', '${today} 08:40:00', NULL),
(1010, '提交申请', 1, '张伟', '${today} 09:20:00', NULL),
(1010, '驳回', 2, '鲍铸', '${today} 09:50:00', NULL),
(1011, '保存草稿', 1, '张伟', '${now}', NULL),
(1012, '管理员补录', 2, '鲍铸', '${today} 10:48:00', NULL);

-- 现场投诉（一条待回复、一条已回复）
INSERT INTO complaint
(id, application_id, app_code, owner_id, applicant_unit, contact, phone, road_text, occupy_date,
 start_time, end_time, reason, status, created_at,
 reply_operator_id, reply_operator, reply_dept, reply_at, reply_opinion) VALUES
(2001, 1003, 'ZD-${todayCompact}-002', 1, '中建三局劳务', '张伟', '13812348001',
 '4#结构件库北路 中段 K0+000～K0+070 约 70m（半占）', '${today}', '08:00', '17:30',
 '到达现场时，该路段已被其他车辆占用，无法按审批时段作业。', 'SUBMITTED', '${today} 08:30:00',
 NULL, NULL, NULL, NULL, NULL),
(2002, 1001, 'ZD-${yesterdayCompact}-001', 1, '中建三局劳务', '张伟', '13812348001',
 '4#包膜车间西路 南段 K0+000～K0+050 约 50m（半占）', '${yesterday}', '08:00', '12:00',
 '昨日到场发现路段被材料堆占，影响已审批的半占作业。', 'REPLIED', '${yesterday} 09:10:00',
 2, '鲍铸', '场保部', '${yesterday} 11:20:00', '已通知占用单位立即清场，请按原审批时段进场。');
