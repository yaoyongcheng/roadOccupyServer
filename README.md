# 水平交通临时占道综合管理系统 · 后端（Go）

施工现场场内道路临时占道申报、审批、冲突协调与占道总图的后端服务。**只做后端**，不含前端页面。

> **公开仓库 · 演示数据声明**
> 本仓库为公开仓库，仅用于技术演示与学习交流。库中的人员姓名、手机号、单据、道路占用记录等业务数据**均为虚构的演示数据**，单位名称仅作场景示意；不包含任何真实项目数据、真实人员信息或生产环境凭据。演示账号密码（`1`）与 JWT 默认密钥、数据库默认口令均为本地开发占位值，生产部署必须通过环境变量覆盖。

> **独立工程**：本目录（`D:\HBuilderProjects\roadOccupyServer`）是可单独编译、单独部署的 Go 工程，与前端工程（`D:\HBuilderProjects\tempRoadMgmt`，Vue 3）**完全分离**，两者只通过 HTTP 接口与 CORS 配置关联，互不侵入。

- 技术栈：**Go 1.27**（标准库 `net/http`）+ MySQL 8.0，依赖仅 `go-sql-driver/mysql`、`golang.org/x/crypto`（BCrypt）
- 数据访问：手写 SQL + 显式事务（`Store.Read / Write / InTx`），不使用 ORM
- 接口文档：<http://localhost:8080/swagger-ui.html>（Swagger UI 与 `/v3/api-docs` 已内置，离线可用）
- **本工程由 Spring Boot 版等价迁移而来**，接口、响应格式、错误码、状态机、库表结构与原实现逐字对齐；
  迁移细节、行为对照与验证方式见 [`MIGRATION.md`](MIGRATION.md)。

---

## 1. 功能范围

| 模块 | 能力 |
| --- | --- |
| 认证 | 账号密码登录、JWT 访问令牌（**30 天**）、刷新令牌轮换（30 天）、登出吊销；除登录/登出/刷新外所有业务接口强制校验令牌 |
| 占道申请 | 新建 / 存草稿 / 提交 / 修改 / 撤回 / 已驳回一键新建、列表筛选与分页、详情、冲突命中 |
| 审批（管理端） | 通过 / 驳回 / 编辑不改状态 / 取消占道 / 一键审批（只终审预审批）/ 现场补录 |
| 冲突 | 同日 + 路段交集 + 重叠 ≥30 分钟判定，分「严重 / 一般」，按路段分组 |
| 冲突处理 | 同日路段冲突分组（严重 / 一般）、「保留原单」批量处置 |
| 总图 | 平面图要素（25 条道路 + 底图 SVG）、按日期时段着色（全幅 / 半幅 / 冲突 / 空闲） |
| 投诉 | 劳务提交（含照片）、列表与详情、管理员回复（仅一次） |
| 其它 | 个人资料、字典常量、健康检查、统一响应与错误码、traceId 日志 |

业务规则、页面清单、字段与状态机详见 [`docs/01-需求分析.md`](docs/01-需求分析.md)。

---

## 2. 目录结构

```
roadOccupyServer/                 # 后端工程根目录（独立于前端）
├── go.mod / go.sum               # 模块 roadoccupy.local/server
├── README.md
├── MIGRATION.md                  # 迁移说明：结构映射 / 行为对照 / 验证方式 / 切换回滚
├── cmd/server/main.go            # 入口：装配 + 定时任务 + 优雅停机
├── internal/
│   ├── config/                   # 环境变量式配置（与原 yml 同名同默认值）
│   ├── core/                     # 领域层：实体、枚举、出参 VO、错误码、格式化、冲突
│   ├── data/                     # 持久层：手写 SQL、事务封装、逐表 DAO
│   ├── svc/                      # 业务层：申请/审批/冲突/投诉/地图/快照/凭据/认证
│   └── web/                      # 接入层：路由、中间件、响应、actuator、Swagger
├── db/
│   ├── migration/                # 建表与种子脚本（原 Flyway 脚本，供首次部署手工执行）
│   └── application.yml.legacy    # 原 Spring 配置，仅作配置项对照参考
├── scripts/
│   ├── verify_api.py             # 全量接口验证脚本（60 项断言）
│   └── verify_auth.py            # 认证链路验证脚本
└── docs/
    ├── 01-需求分析.md            # 页面 / 流程 / 字段 / 规则
    ├── 02-数据模型.md            # ER、表结构、索引、状态机、初始化数据
    └── 03-接口文档.md            # 全部接口：路径、参数、响应、异常
```

---

## 3. 环境要求

| 项 | 版本 | 说明 |
| --- | --- | --- |
| Go | **1.22+**（本机验证用 1.27.4） | 无需 CGO，单文件可执行 |
| MySQL | 8.0 | 需 `utf8mb4`；5.7 亦可（注意 `utf8mb4_general_ci`） |
| 端口 | 8080 | 可用 `SERVER_PORT` 覆盖 |
| 操作系统 | Windows / Linux / macOS | 仅 `actuator/health` 的磁盘指标按平台分别实现 |

本机 Go 是便携版，命令前需设置环境（若你的 `go` 已在 PATH 中可省略）：

```bash
export PATH=/d/Tools/go1.27.4/go/bin:$PATH
export GOPATH=/d/Tools/go-work
export GOMODCACHE=/d/Tools/go-work/pkg/mod
export GOPROXY=https://goproxy.cn,direct
export GOSUMDB=off
```

---

## 4. 快速开始

### 4.1 建库与初始化表结构

```sql
CREATE DATABASE IF NOT EXISTS road_occupy
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_general_ci;
```

Go 版**不内置迁移框架**，首次部署需按顺序执行 `db/migration/` 下的脚本：

```bash
MYSQL=/d/mysql/mysql-8.0.28-winx64/bin/mysql.exe
for f in db/migration/V*.sql; do
  "$MYSQL" -uroot -proot --default-character-set=utf8mb4 road_occupy < "$f"
done
```

> 脚本里的 `${today}` `${tomorrow}` `${yesterday}` 等日期占位符原本由 Spring 启动期替换；
> 手工执行时按需替换为实际日期（演示数据才会落到「昨天/今天/明天」）。
> **已有数据库无需重新执行**：表结构与 `flyway_schema_history` 保持不变，直接启动即可。

### 4.2 配置数据库连接

默认值：`localhost:3306/road_occupy`，账号 `root/root`。用环境变量覆盖（推荐）：

```bash
export DB_HOST=localhost
export DB_PORT=3306
export DB_NAME=road_occupy
export DB_USERNAME=root
export DB_PASSWORD=你的密码
```

### 4.3 启动

```bash
cd D:/HBuilderProjects/roadOccupyServer
go run ./cmd/server            # 开发
# 或
go build -o bin/road-occupy-go.exe ./cmd/server && ./bin/road-occupy-go.exe
```

看到以下日志即成功：

```
水平交通临时占道服务已启动，端口 8080（数据库 localhost:3306/road_occupy）
```

验证：

```bash
curl http://localhost:8080/api/health
curl http://localhost:8080/api/ready          # 含数据库连通性
curl http://localhost:8080/actuator/health    # 运维探针
```

### 4.4 演示账号

| 账号 | 密码 | 姓名 | 角色 | 单位 |
| --- | --- | --- | --- | --- |
| `1` | `1` | 张伟 | 劳务分包人员 `LABOR` | 中建三局劳务 |
| `2` | `1` | 鲍铸 | 项目管理人员 `MANAGER` | 场保部 |

其余 `liqiang` / `wanglei` / `zhaomin` / `zhouning` / `suntao` / `chengang` 密码同为 `1`，是演示单据里其他单位的联系人账号。

```bash
curl -s -X POST http://localhost:8080/api/auth/login \
  -H "Content-Type: application/json" \
  -d '{"account":"2","password":"1","role":"MANAGER"}'
```

---

## 5. 配置项

全部通过**环境变量**配置，未设置时取与原 `application.yml` 相同的默认值。
完整对照表见 [`MIGRATION.md` 第 4 节](MIGRATION.md)，常用项：

| 配置 | 环境变量 | 默认 | 说明 |
| --- | --- | --- | --- |
| 端口 | `SERVER_PORT` | `8080` | |
| 数据源 | `DB_HOST` / `DB_PORT` / `DB_NAME` / `DB_USERNAME` / `DB_PASSWORD` | `localhost` / `3306` / `road_occupy` / `root` / `root` | |
| JWT 密钥 | `JWT_SECRET` | 开发默认值 | **生产必须覆盖，≥32 字节**（启动期校验） |
| 访问令牌有效期 | `JWT_ACCESS_DAYS` | `30` | 天 |
| 刷新令牌有效期 | `JWT_REFRESH_DAYS` | `30` | 天 |
| 次日申请截止 | — | `15:30` | 常量（截止规则已取消，仅保留展示） |
| 可申请天数 | `OCCUPY_APPLY_DAYS_AHEAD` | `1` | 劳务端只可申请次日 |
| 草稿最多路段 | — | `3` | |
| 提交最多路段 | — | `1` | |
| 最小占道长度 | — | `10` | 米 |
| 冲突最小重叠 | `OCCUPY_CONFLICT_OVERLAP_MINUTES` | `30` | 分钟 |
| 投诉照片上限 | — | `3` | |
| 到期扫描 | — | `60000` ms / 首轮延迟 `15000` ms | |
| CORS 白名单 | `CORS_ALLOWED_ORIGINS` | `localhost:5173`、`127.0.0.1:5173`、`localhost:4173`、`127.0.0.1:4173` | 逗号分隔 |
| 外部凭据密钥 | `INTEGRATION_ENC_KEY` | 开发默认值 | AES-128-GCM，**生产必须覆盖**；支持 `base64:` 前缀的 16 字节原始密钥（启动期校验非空） |
| 地图源标识 | `INTEGRATION_MAP_SYSTEM_CODE` | `CHUNENG_MAP` | |
| 地图数据接口 | `INTEGRATION_MAP_API_BASE` | `http://115.159.67.12:8088` | |
| 地图鉴权接口 | `INTEGRATION_MAP_AUTH_BASE` | `http://115.159.67.12:8081` | |
| 目标项目 / 版本 | `INTEGRATION_MAP_PROJECT_ID` / `INTEGRATION_MAP_VERSION_ID` | `P000000086` / `166` | 武汉楚能二期 / v6 |
| 地图缓存 | `INTEGRATION_MAP_CACHE_SECONDS` | `600` | 秒 |
| 失败冷却 | `INTEGRATION_MAP_FAILURE_COOLDOWN` | `60` | 秒，期间用本地兜底 |
| 编辑器站点 | `MAP_EDITOR_BASE_URL` | `http://115.159.67.12:8080` | 管理台「地图管理」内嵌的地图编辑器前端 |
| 编辑器鉴权服务 | `MAP_EDITOR_AUTH_BASE_URL` | `http://115.159.67.12:8081` | 免登录换取编辑器令牌用 |
| 编辑器集成账号 | `MAP_EDITOR_ACCOUNT` / `MAP_EDITOR_PASSWORD` | `super_admin` / 开发默认值 | **只保存在服务端**，生产请通过环境变量覆盖 |
| 编辑器落地菜单 | `MAP_EDITOR_ENTRY_PATH` | `/map-locator` | 免登录后直达「地图及定位管理 / 地图列表」 |

生产环境至少覆盖：

```bash
export JWT_SECRET='<32字节以上的随机字符串>'
export DB_PASSWORD='<强密码>'
export INTEGRATION_ENC_KEY='<外部凭据加密密钥>'
```

### 外部系统凭据（武汉楚能二期地图源）

- 凭据只以密文存 `external_credential` 表（`v1:Base64(IV‖密文‖Tag)`，AES-128-GCM，随机 IV），库里查不到明文。
- 写入：`PUT /api/integrations/credentials/CHUNENG_MAP`（仅 `MANAGER`），请求体含明文，服务端落库前即加密，响应只回账号掩码。
- 读取：`GET /api/integrations/credentials/CHUNENG_MAP` 回状态与掩码；需要明文时显式 `GET /api/integrations/credentials/CHUNENG_MAP/secret`。
- 地图接口按缓存周期解密调用源系统，用完即弃，不缓存明文、不写日志。
- 密钥变更会导致已有密文无法解密，此时重新 `PUT` 一次凭据即可。

### 地图编辑器免登录集成（管理台「地图管理」）

- 管理台「地图管理」页提供「打开地图编辑器」入口，新标签页打开桥接页 `#/admin/editor-sso`。
- 桥接页调用 `GET /api/admin/map-editor/launch`（仅超级管理员）：后端用集成账号经 RSA 加密登录编辑器并返回编辑器本地会话；浏览器拿到的只有编辑器临时令牌，账号密码不出后端。
- 编辑器前端把登录态存在自身域名 localStorage，因此由本服务在**同源** `/map-editor/*` 反向代理编辑器静态站点（并重写产物内的资源路径、Vite 预加载前缀与 history 路由 base），桥接页写入会话后跳到 `/map-editor/map-locator` 即直达「地图及定位管理 / 地图列表」。
- 编辑器自身的业务接口（`115.159.67.12:8081~8090`）仍由浏览器直连，服务端已按请求来源回显 CORS。
- **生产部署注意**：前端静态站点若由 nginx 等网关提供，需要把 `/map-editor/` 一并转发到本后端（与 `/api/` 同级），否则同源会话无法成立；前端 Service Worker 已排除 `/map-editor` 导航回退。

---

## 6. 数据库

表结构与原实现完全一致（12 张表 + 地图快照扩展），脚本保留在 `db/migration/`：

| 脚本 | 内容 |
| --- | --- |
| `V1__schema.sql` | `sys_user`、`road`、`site_map`、`business_sequence`、`occupy_application`、`occupy_segment`、`occupy_vehicle`、`occupy_safety`、`application_history`、`complaint`、`complaint_photo`、`auth_refresh_token` |
| `V2__seed_base.sql` | 8 个账号（BCrypt，密码 `1`）、25 条道路、平面图底图 SVG、单号流水 |
| `V3__seed_demo.sql` | 12 张演示单据（昨日 / 今日 / 明日，含严重冲突、一般冲突、草稿、管理员补录）+ 路段/车辆/安全措施/处理记录 + 2 条投诉 |
| `V4__widen_photo_url.sql` | 投诉照片 URL 字段加宽 |
| `V5__external_credential.sql` | 外部系统凭据表 |
| `V6__map_snapshot.sql` | 地图快照（快照 / 要素 / 预览图） |
| `V7__cross_day_and_vehicle_stops.sql` | 跨日时段（结束日期）+ 车辆下沉到路段 |
| `V8__two_level_approval.sql` | 片区经理 + 场保部两级审批 |
| `V9__five_status_only.sql` | 状态收敛为五种：历史 `EXPIRED` 并回 `APPROVED` |
| `V10__unit_four_char_alias.sql` | 申请单位四字别名回填到 `unit_short`（保留 `applicant_unit` 全称） |
| `V11__sys_user_unit_short.sql` | `sys_user` 增加单位四字别名 `unit_short` 并回填（别名权威来源，申请单保存时同步写入） |

**重置数据**：

```bash
mysql -uroot -p -e "DROP DATABASE road_occupy; CREATE DATABASE road_occupy DEFAULT CHARACTER SET utf8mb4 DEFAULT COLLATE utf8mb4_general_ci;"
# 重新按顺序执行 db/migration/V*.sql
```

---

## 7. 接口速查

完整参数、响应示例与异常码见 [`docs/03-接口文档.md`](docs/03-接口文档.md)，或直接打开 Swagger UI。

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/auth/login` | 公开 | 登录 |
| POST | `/api/auth/refresh` | 公开 | 刷新令牌（轮换） |
| POST | `/api/auth/logout` | 公开 | 吊销刷新令牌 |
| GET | `/api/auth/me` | 登录 | 当前用户 |
| GET | `/api/applications` | 登录 | 列表（劳务仅本人） |
| POST | `/api/applications` | LABOR | 新建（存草稿 / 提交） |
| POST | `/api/applications/manager-create` | MANAGER | 现场补录 |
| GET | `/api/applications/{id}` | 登录 | 详情 |
| PUT | `/api/applications/{id}` | LABOR | 改草稿（驳回单只读） |
| POST | `/api/applications/{id}/submit` | LABOR | 提交草稿 |
| POST | `/api/applications/{id}/withdraw` | LABOR | 撤回 |
| GET | `/api/applications/{id}/conflicts` | 登录 | 本单冲突命中 |
| POST | `/api/applications/{id}/complaints` | LABOR | 提交投诉 |
| POST | `/api/applications/{id}/approve` | MANAGER | 通过 |
| POST | `/api/applications/{id}/reject` | MANAGER | 驳回 |
| PUT | `/api/applications/{id}/manager-edit` | MANAGER | 编辑不改状态 |
| POST | `/api/applications/{id}/cancel` | MANAGER | 取消占道 |
| POST | `/api/applications/approve-batch` | MANAGER | 一键审批（只终审 SITE_PENDING） |
| GET | `/api/workbench/summary` | MANAGER | 工作台指标 |
| GET | `/api/conflicts` | 登录 | 冲突分组（默认明日） |
| GET | `/api/conflicts/{featureId}` | 登录 | 单路段冲突组 |
| POST | `/api/conflicts/resolve` | MANAGER | 保留原单，其余驳回 |
| GET | `/api/complaints` | 登录 | 投诉列表 |
| GET | `/api/complaints/{id}` | 登录 | 投诉详情 |
| POST | `/api/complaints/{id}/reply` | MANAGER | 回复投诉 |
| GET | `/api/map/site` | 登录 | 平面图要素 + 底图 |
| GET | `/api/map/overview` | 登录 | 占道总图 |
| GET | `/api/map/snapshot`、`/history`、`/picture` | 登录 | 地图快照状态 / 历史 / 预览图 |
| POST | `/api/map/snapshot/sync` | MANAGER | 同步源系统地图 |
| GET/PUT | `/api/profile` | 登录 | 个人资料 |
| GET | `/api/meta` | 登录 | 字典与规则常量 |
| GET | `/api/health`、`/api/ready` | 登录 | 健康检查 |
| GET | `/actuator/health`、`/actuator/info` | 公开 | 运维探针（health 带令牌时展开 components） |
| GET | `/v3/api-docs`、`/swagger-ui.html` | 公开 | OpenAPI 与在线文档 |

### 一次性冒烟脚本

```bash
BASE=http://localhost:8080
jq_get() { python -c "import sys,json;d=json.load(sys.stdin);print(eval('d'+sys.argv[1]))" "$1"; }

# 登录
T=$(curl -s -X POST $BASE/api/auth/login -H "Content-Type: application/json" \
     -d '{"account":"1","password":"1","role":"LABOR"}' | jq_get "['data']['accessToken']")
M=$(curl -s -X POST $BASE/api/auth/login -H "Content-Type: application/json" \
     -d '{"account":"2","password":"1","role":"MANAGER"}' | jq_get "['data']['accessToken']")

# 劳务：明日列表
curl -s -H "Authorization: Bearer $T" "$BASE/api/applications?dateScope=TOMORROW" | jq_get "['data']['total']"

# 管理端：工作台 + 冲突 + 总图
curl -s -H "Authorization: Bearer $M" $BASE/api/workbench/summary | jq_get "['data']"
curl -s -H "Authorization: Bearer $M" $BASE/api/conflicts | jq_get "['data'][0]['severityLabel']"
curl -s -H "Authorization: Bearer $M" "$BASE/api/map/overview?date=$(date -d tomorrow +%F)" \
  | jq_get "['data']['summary']"

# 总图一键审批（只终审预审批单据）
curl -s -X POST "$BASE/api/applications/approve-batch" \
  -H "Authorization: Bearer $M" -H "Content-Type: application/json" \
  -d '{"date":"'$(date -d tomorrow +%F)'","startTime":"18:00","endTime":"18:00","opinion":"同意"}'
```

---

## 8. 关键业务规则（速记）

1. **劳务端只能申请次日**（当天 15:30 后的截止规则已于 2026-12-04 取消，仅保留配置项）。
2. 提交时**一次只能选一段路**（草稿最多 3 段），占道范围 **≥10m**，不得超出道路全长。
3. `allowHalf=false` 的 5 条道路（`hNw`/`hNm`/`hNe`/`hSw`/`hSe`）**只能全幅**。
4. **冲突**：同日 + 路段有交集 + 时间重叠 ≥30 分钟 + 双方 `PENDING/APPROVED`；双方均全幅为「严重」，否则「一般」。
5. 冲突**不阻断提交**，只在详情提示、管理端列表标红置顶，最终由场保部在审批时裁决（可用「保留原单」批量处置）。
6. 状态机（只有五种）：`DRAFT → PENDING → SITE_PENDING → APPROVED`；`PENDING → DRAFT`（撤回）、`→ REJECTED`（驳回）；`REJECTED` 为终态（再申请走「一键新建」生成新单）；`PENDING|SITE_PENDING|APPROVED → REJECTED`（取消，`action=CANCEL`）。列表「全部」= 五种状态之和。
7. 单号 `ZD-yyyyMMdd-001`，按日流水、行级锁取号，重复导入数据也不会重号。
8. 占道时段结束后单据仍为 `APPROVED`，不再派生「已完成」状态；是否过时由前端按 `apply_date + start_time/end_time` 判断。

---

## 9. 日志与排查

- 每个请求生成 `traceId`，返回体与响应头 `X-Request-Id` 都有，日志为纯文本行，可直接按 `traceId` 检索。
- 统一响应：`{code,message,data,traceId,timestamp}`；业务失败同时给对应 HTTP 状态（400/401/403/404/409/500）。
- 常见问题：

| 现象 | 原因与处理 |
| --- | --- |
| `dial tcp 127.0.0.1:3306: connect: connection refused` | MySQL 未启动，或 `DB_HOST/DB_PORT` 配错 |
| `Error 1045: Access denied` | `DB_USERNAME` / `DB_PASSWORD` 不对 |
| `Error 1049: Unknown database` | 库未创建，见 4.1 |
| 启动即退出并打印 `JWT_SECRET` 相关提示 | 密钥长度 <32 字节，换一个更长的 |
| 审批报 `STATE_CONFLICT 只有待审批的申请可以审批` | 单据不是 `PENDING`（草稿/已通过/已驳回都不能审批） |
| 提交次日申请报 `400 劳务端仅可申请次日` | `applyDate` 必须等于明天 |
| 中文乱码 | 库/表需 `utf8mb4`；客户端加 `--default-character-set=utf8mb4` |
| 单号重复 | 手工导入过数据但未同步 `business_sequence` |
| 端口占用 | 设置 `SERVER_PORT=9090` |
| 老版本浏览器拿不到地图 | `/api/map/site` 依赖源系统，超时后自动回退本地快照（冷却 60s） |

---

## 10. 与前端联调

前端工程在 `D:\HBuilderProjects\tempRoadMgmt`（Vue 3 + Vite），与本工程**没有任何代码级依赖**，联调只需两步：

1. 后端启动后确认 CORS 白名单包含前端开发地址（默认已含 `http://localhost:5173`、`http://127.0.0.1:5173`、`http://localhost:4173`、`http://127.0.0.1:4173`）。若前端跑在其他端口，设置 `CORS_ALLOWED_ORIGINS=http://host:port,...` 后重启。
2. 前端把 `src/api/*` 的基址指向 `http://localhost:8080`，登录后把 `accessToken` 放进 `Authorization: Bearer <token>`；收到 `401` 时用 `refreshToken` 调 `/api/auth/refresh` 换新令牌（注意**旧刷新令牌会立即失效**，需保存返回的新值）。

跨域细节：

- 允许的请求头按预检声明回显（与 Spring 行为一致）；暴露响应头 `X-Request-Id`（便于前端把 traceId 打进错误上报）。
- 不使用 Cookie，纯 Bearer 令牌，无需 CSRF token。

---

## 11. 验证

```bash
# 接口全量断言（60 项，需后端已启动）
python scripts/verify_api.py
python scripts/verify_auth.py
```

与原 Java 实现的一致性对比（只读接口、66 步写链路、逐表数据、地图 SVG、令牌互通）方法与结果见
[`MIGRATION.md` 第 8 节](MIGRATION.md)。

---

## 12. 文档索引

| 文档 | 内容 |
| --- | --- |
| [`docs/01-需求分析.md`](docs/01-需求分析.md) | 系统定位、角色权限矩阵、17 个页面对后端的要求、业务流程与规则、字段清单、非功能需求、范围取舍 |
| [`docs/02-数据模型.md`](docs/02-数据模型.md) | 概念模型与 ER 图、12 张表逐字段说明、索引与外键设计理由、枚举字典、状态机与不变量、初始化数据分布、运维要点 |
| [`docs/03-接口文档.md`](docs/03-接口文档.md) | 通用约定（响应壳、错误码、鉴权、分页）、31 个接口的路径/方法/参数/响应/异常、完整 curl 示例 |
| [`MIGRATION.md`](MIGRATION.md) | 与 Spring Boot 版的结构映射、44 条接口清单、配置对照、行为对齐点、已知差异、四层验证、切换与回滚 |
