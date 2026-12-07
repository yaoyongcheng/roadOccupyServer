-- =============================================================================
-- 水平交通临时占道综合管理系统 V2：基础数据
-- 演示账号：1 / 1（劳务分包 张伟）、2 / 1（场保部 鲍铸），密码均为 1
-- 其余为演示数据中的其他单位联系人账号（同密码），仅用于数据完整性。
-- ${now} / ${today} 等占位符由后端启动时按当天日期替换。
-- =============================================================================

INSERT INTO sys_user (id, account, password_hash, name, unit, phone, title, role, enabled, created_at, updated_at) VALUES
(1, '1', '$2a$10$1rvAhmRfG51lXGDWPpyEEuHI/dQy4YE/Xs3WXCT2wu7bEU046mHGu', '张伟', '中建三局劳务', '13812348001', '劳务分包人员', 'LABOR', TRUE, '${now}', '${now}'),
(2, '2', '$2a$10$1rvAhmRfG51lXGDWPpyEEuHI/dQy4YE/Xs3WXCT2wu7bEU046mHGu', '鲍铸', '场保部', '13900002222', '项目管理人员', 'MANAGER', TRUE, '${now}', '${now}'),
(3, 'liqiang', '$2a$10$1rvAhmRfG51lXGDWPpyEEuHI/dQy4YE/Xs3WXCT2wu7bEU046mHGu', '李强', '中建三局钢构', '13700001002', '劳务分包人员', 'LABOR', TRUE, '${now}', '${now}'),
(4, 'wanglei', '$2a$10$1rvAhmRfG51lXGDWPpyEEuHI/dQy4YE/Xs3WXCT2wu7bEU046mHGu', '王磊', '浙江建工混凝土', '13600001003', '劳务分包人员', 'LABOR', TRUE, '${now}', '${now}'),
(5, 'zhaomin', '$2a$10$1rvAhmRfG51lXGDWPpyEEuHI/dQy4YE/Xs3WXCT2wu7bEU046mHGu', '赵敏', '上海宝冶构件', '13500001004', '劳务分包人员', 'LABOR', TRUE, '${now}', '${now}'),
(6, 'zhouning', '$2a$10$1rvAhmRfG51lXGDWPpyEEuHI/dQy4YE/Xs3WXCT2wu7bEU046mHGu', '周宁', '中建三局安装', '13300001006', '劳务分包人员', 'LABOR', TRUE, '${now}', '${now}'),
(7, 'suntao', '$2a$10$1rvAhmRfG51lXGDWPpyEEuHI/dQy4YE/Xs3WXCT2wu7bEU046mHGu', '孙涛', '华西屋面', '13200001007', '劳务分包人员', 'LABOR', TRUE, '${now}', '${now}'),
(8, 'chengang', '$2a$10$1rvAhmRfG51lXGDWPpyEEuHI/dQy4YE/Xs3WXCT2wu7bEU046mHGu', '陈刚', '江苏南通劳务', '13400001005', '劳务分包人员', 'LABOR', TRUE, '${now}', '${now}');

-- 场内 25 条道路（与设计稿 site-map.json 完全一致）
INSERT INTO road (feature_id, name, area, road_type, points_json, length_m, width_m, allow_half, sort_no) VALUES
('vWn', '4#包膜车间西路 北段', '西侧', 'ROAD', '[[36,40],[36,150]]', 90, 7, TRUE, 1),
('vWm', '4#包膜车间西路 中段', '西侧', 'ROAD', '[[36,150],[36,340]]', 140, 7, TRUE, 2),
('vWs', '4#包膜车间西路 南段', '西侧', 'ROAD', '[[36,340],[36,480]]', 100, 7, TRUE, 3),
('vAn', '4#动力电芯车间西路 北段', '中部', 'ROAD', '[[150,40],[150,150]]', 80, 8, TRUE, 4),
('vAm', '4#动力电芯车间西路 中段', '中部', 'ROAD', '[[150,150],[150,230]]', 60, 8, TRUE, 5),
('vAs', '4#动力电芯车间西路 南段', '中部', 'ROAD', '[[150,230],[150,340]]', 80, 8, TRUE, 6),
('vBn', '4#动力电芯车间东路 北段', '中部', 'ROAD', '[[250,40],[250,150]]', 80, 8, TRUE, 7),
('vBm', '4#动力电芯车间东路 中段', '中部', 'ROAD', '[[250,150],[250,230]]', 60, 8, TRUE, 8),
('vBs', '4#动力电芯车间东路 南段', '中部', 'ROAD', '[[250,230],[250,340]]', 80, 8, TRUE, 9),
('vBj', '4#动力电芯车间东路 下段', '中部', 'ROAD', '[[250,340],[250,400],[220,400],[220,480]]', 120, 8, TRUE, 10),
('vEn', '5#储能电芯车间东路 北段', '东侧', 'ROAD', '[[372,40],[372,230]]', 140, 8, TRUE, 11),
('vEm', '5#储能电芯车间东路 中段', '东侧', 'ROAD', '[[372,230],[372,340]]', 80, 8, TRUE, 12),
('vEs', '5#储能电芯车间东路 南段', '东侧', 'ROAD', '[[372,340],[372,480]]', 100, 8, TRUE, 13),
('hNw', '4#危废库北路 西段', '北侧', 'ROAD', '[[36,40],[150,40]]', 80, 7, FALSE, 14),
('hNm', '4#危废库北路 中段', '北侧', 'ROAD', '[[150,40],[250,40]]', 70, 7, FALSE, 15),
('hNe', '4#危废库北路 东段', '北侧', 'ROAD', '[[250,40],[372,40]]', 90, 7, FALSE, 16),
('h2w', '4#危废库南路 西段', '北侧', 'ROAD', '[[36,150],[150,150]]', 80, 7, TRUE, 17),
('h2e', '4#危废库南路 东段', '北侧', 'ROAD', '[[150,150],[250,150]]', 70, 7, TRUE, 18),
('h3w', '5#动力站房北路 西段', '中部', 'ROAD', '[[150,230],[250,230]]', 70, 7, TRUE, 19),
('h3e', '5#动力站房北路 东段', '中部', 'ROAD', '[[250,230],[372,230]]', 90, 7, TRUE, 20),
('h4w', '4#结构件库北路 西段', '中部', 'ROAD', '[[36,340],[150,340]]', 80, 7, TRUE, 21),
('h4m', '4#结构件库北路 中段', '中部', 'ROAD', '[[150,340],[250,340]]', 70, 7, TRUE, 22),
('h4e', '4#结构件库北路 东段', '中部', 'ROAD', '[[250,340],[372,340]]', 90, 7, TRUE, 23),
('hSw', '4#电芯成品库南路 西段', '南侧', 'ROAD', '[[36,480],[220,480]]', 130, 7, FALSE, 24),
('hSe', '4#电芯成品库南路 东段', '南侧', 'ROAD', '[[220,480],[372,480]]', 110, 7, FALSE, 25);

-- 平面图底图
INSERT INTO site_map (id, version, project_name, generator, map_updated_at, base_kind, base_view_box, base_content) VALUES
(1, '1.2.0', '水平交通临时占道综合管理系统', 'cad-to-svg', '${now}', 'svg', '0 0 400 520',
'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 520"><rect width="400" height="520" fill="#e7eef3"/><rect x="16" y="16" width="368" height="488" rx="16" fill="#fbfcfd"/><g fill="#f3f6f9" stroke="#d5dee8" stroke-width="1"><rect x="54" y="58" width="78" height="74" rx="8"/><rect x="168" y="58" width="64" height="74" rx="8"/><rect x="268" y="58" width="86" height="154" rx="8"/><rect x="54" y="168" width="78" height="154" rx="8"/><rect x="168" y="168" width="64" height="44" rx="8"/><rect x="168" y="248" width="64" height="74" rx="8"/><rect x="268" y="248" width="86" height="74" rx="8"/><path d="M54 358 H232 V382 H202 V462 H54 Z"/><path d="M268 358 H354 V462 H238 V418 H268 Z"/></g><g fill="#6d8296" font-family="Microsoft YaHei, PingFang SC, sans-serif" font-size="12" text-anchor="middle"><text x="93" y="100">危废库</text><text x="200" y="90">动力电芯</text><text x="200" y="106">车间</text><text x="311" y="132">储能电芯</text><text x="311" y="148">车间</text><text x="93" y="250">结构件库</text><text x="200" y="194">动力站房</text><text x="200" y="290">食堂</text><text x="311" y="290">办公楼</text><text x="128" y="424">电芯成品库</text><text x="300" y="444">电解液库</text></g></svg>');

-- 单号日流水：与演示单据的最大序号保持一致，避免新单重号
INSERT INTO business_sequence (biz_date, prefix, current_value) VALUES
('${yesterday}', 'ZD-${yesterdayCompact}-', 1),
('${today}', 'ZD-${todayCompact}-', 2),
('${tomorrow}', 'ZD-${tomorrowCompact}-', 9);
