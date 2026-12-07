# 水平交通临时占道综合管理系统 · 后端

施工现场场内道路临时占道申报、审批、冲突协调与占道总图的后端服务。基于设计稿原型逆向实现，**只做后端**，不含前端页面。

> **公开仓库 · 演示数据声明**
> 本仓库为公开仓库，仅用于技术演示与学习交流。库中的人员姓名、手机号、单据、道路占用记录等业务数据**均为虚构的演示数据**，单位名称仅作场景示意；不包含任何真实项目数据、真实人员信息或生产环境凭据。演示账号密码（`1`）与 `application.yml` 中的 JWT 默认密钥、数据库默认口令均为本地开发占位值，生产部署必须通过环境变量覆盖。

> **独立工程**：本目录（`D:\HBuilderProjects\roadOccupyServer`）是可单独编译、单独部署的 Maven 工程，与前端工程（`D:\HBuilderProjects\tempRoadMgmt`，Vue 3）**完全分离**，两者只通过 HTTP 接口与 CORS 配置关联，互不侵入。

- 技术栈：Spring Boot 2.7.18 / Java 8 / Spring Data JPA / Spring Security + JWT / Flyway / MySQL 8.0 / springdoc-openapi
- 数据库迁移：Flyway 版本化脚本（建表 + 字典 + 演示数据全自动）
- 在线接口文档：<http://localhost:8080/swagger-ui.html>

---

## 1. 功能范围

| 模块 | 能力 |
| --- | --- |
| 认证 | 账号密码登录、JWT 访问令牌（**30 天**）、刷新令牌轮换（30 天）、登出吊销；除登录/登出/刷新外所有业务接口强制校验令牌 |
| 占道申请 | 新建 / 存草稿 / 提交 / 修改 / 撤回 / 重提、列表筛选与分页、详情、冲突命中 |
| 审批（管理端） | 通过 / 驳回 / 修改后通过（留调整说明）/ 编辑不改状态 / 取消占道 / 现场补录 |
| 冲突 | 同日 + 路段交集 + 重叠 ≥30 分钟判定，分「严重 / 一般」，按路段分组 |
| 协调会 | 次日冲突视图、保留原单、一键确认生成次日占道总图（含强制确认） |
| 总图 | 平面图要素（25 条道路 + 底图 SVG）、按日期时段着色（全幅 / 半幅 / 冲突 / 空闲） |
| 投诉 | 劳务提交（含照片）、列表与详情、管理员回复（仅一次） |
| 其它 | 个人资料、字典常量、健康检查、统一响应与错误码、traceId 日志 |

业务规则、页面清单、字段与状态机详见 [`docs/01-需求分析.md`](docs/01-需求分析.md)。

---

## 2. 目录结构

```
roadOccupyServer/                 # 后端工程根目录（独立于前端）
├── pom.xml
├── README.md
├── .github/workflows/ci.yml    # GitHub Actions：每次提交自动 mvn -B verify
├── scripts/verify_api.py       # 全量接口验证脚本（60 项断言，需指向独立库实例）
├── docs/
│   ├── 01-需求分析.md          # 页面 / 流程 / 字段 / 规则
│   ├── 02-数据模型.md          # ER、表结构、索引、状态机、初始化数据
│   └── 03-接口文档.md          # 全部接口：路径、参数、响应、异常
└── src/main/
    ├── java/com/pcxx/roadoccupy/
    │   ├── RoadOccupyApplication.java
    │   ├── common/             # ApiResponse、PageResult、ErrorCode、全局异常、traceId
    │   ├── config/             # 安全、CORS、Flyway 占位符、OpenAPI、业务配置
    │   ├── security/           # JWT 签发/解析/过滤器、401/403 处理器
    │   ├── domain/
    │   │   ├── entity/         # 12 张表对应实体
    │   │   └── enums/          # 角色、状态、占道类型等
    │   ├── repository/         # Spring Data JPA 仓库
    │   ├── dto/                # 请求体
    │   ├── vo/                 # 响应视图
    │   ├── service/            # 业务：申请、审批、冲突、协调会、总图、投诉、认证
    │   ├── support/            # 时间/里程/字典/JSON 工具
    │   └── web/                # 9 个 Controller
    └── resources/
        ├── application.yml         # 数据源与业务配置（默认连 MySQL）
        ├── logback-spring.xml      # JSON 日志（含 traceId）
        └── db/migration/
            ├── V1__schema.sql      # 12 张表 + 索引 + 外键
            ├── V2__seed_base.sql   # 8 账号 / 25 道路 / 底图 / 单号流水
            └── V3__seed_demo.sql   # 12 张演示单据 + 2 条投诉
```

---

## 3. 环境要求

| 项 | 版本 | 说明 |
| --- | --- | --- |
| JDK | **1.8**（8） | 项目编译目标 1.8；本机可用 `D:\jdk8` |
| Maven | 3.6+ | 本机 `D:\maven-repo` 为本地仓库 |
| MySQL | 8.0 | 需 `utf8mb4`；5.7 亦可（注意 `utf8mb4_general_ci`） |
| 端口 | 8080 | 可用 `SERVER_PORT` 覆盖 |

### ⚠️ 本机特别注意

这台机器 `JAVA_HOME` 为空、PATH 中的 `java` 是 JRE，直接 `mvn` 会报
`No compiler is provided in this environment`。**所有 Maven 命令都必须显式指定 JDK**：

```bash
JAVA_HOME='D:\jdk8' mvn -v          # 应输出 Java version: 1.8.x
```

下文命令均按此写法；若你的机器 `JAVA_HOME` 已正确指向 JDK8，去掉前缀即可。

---

## 4. 快速开始（MySQL）

### 4.1 建库

```sql
CREATE DATABASE IF NOT EXISTS road_occupy
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_general_ci;
```

```bash
mysql -uroot -p -e "CREATE DATABASE IF NOT EXISTS road_occupy DEFAULT CHARACTER SET utf8mb4 DEFAULT COLLATE utf8mb4_general_ci;"
```

> **不需要手工建表、不需要导入 SQL 文件**。首次启动时 Flyway 自动执行 `V1`→`V3`，建表并灌入演示数据。

### 4.2 配置数据库连接

默认值：`localhost:3306/road_occupy`，账号 `root/root`。改 `src/main/resources/application.yml`，或用环境变量覆盖（推荐）：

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
JAVA_HOME='D:\jdk8' mvn spring-boot:run
```

看到以下日志即成功：

```
Flyway ... Successfully applied 3 migrations
Tomcat started on port(s): 8080 (http)
Started RoadOccupyApplication in x.xxx seconds
```

验证：

```bash
curl http://localhost:8080/api/health
curl http://localhost:8080/api/ready          # 含数据库连通性
```

### 4.4 打包运行

```bash
JAVA_HOME='D:\jdk8' mvn -B clean package -DskipTests
"D:/jdk8/bin/java.exe" -jar target/road-occupy-server.jar
```

指定 profile / 端口：

```bash
"D:/jdk8/bin/java.exe" -jar target/road-occupy-server.jar \
  --spring.profiles.active=mysql --server.port=9090
```

### 4.5 演示账号

| 账号 | 密码 | 姓名 | 角色 | 单位 |
| --- | --- | --- | --- | --- |
| `1` | `1` | 张伟 | 劳务分包人员 `LABOR` | 中建三局劳务 |
| `2` | `1` | 鲍铸 | 项目管理人员 `MANAGER` | 场保部 |

其余 `liqiang` / `wanglei` / `zhaomin` / `zhouning` / `suntao` / `chengang` 密码同为 `1`，是演示单据里其他单位的联系人账号。

```bash
curl -s -X POST http://localhost:8080/api/auth/login \
  -H "Content-Type: application/json" \
  -d '{"account":"2","password":"1"}'
```

---

## 5. 配置项

`application.yml` 关键项（均可用环境变量覆盖）：

| 配置 | 默认 | 说明 |
| --- | --- | --- |
| `server.port` | `8080` | `SERVER_PORT` |
| `spring.datasource.url` | `jdbc:mysql://localhost:3306/road_occupy?...` | 由 `DB_HOST/DB_PORT/DB_NAME` 拼接 |
| `spring.datasource.username` / `password` | `root` / `root` | `DB_USERNAME` / `DB_PASSWORD` |
| `spring.jpa.hibernate.ddl-auto` | `none` | 表结构只由 Flyway 管 |
| `spring.flyway.enabled` | `true` | 关闭后不会自动建表 |
| `app.jwt.secret` | 开发默认值 | **生产必须用 `JWT_SECRET` 覆盖，≥32 字节** |
| `app.jwt.access-token-days` | `30` | 访问令牌有效期（天），`JWT_ACCESS_DAYS` 覆盖 |
| `app.jwt.refresh-token-days` | `30` | 刷新令牌有效期（天），`JWT_REFRESH_DAYS` 覆盖 |
| `app.occupy.deadline` | `"15:30"` | 次日申请当日截止时间 |
| `app.occupy.apply-days-ahead` | `1` | 劳务端只可申请次日 |
| `app.occupy.max-segments` | `3` | 单张草稿最多路段数 |
| `app.occupy.max-submit-segments` | `1` | 提交时最多路段数 |
| `app.occupy.min-segment-meters` | `10` | 占道最小长度 |
| `app.occupy.conflict-overlap-minutes` | `30` | 判定冲突的最小重叠分钟 |
| `app.occupy.max-photos` | `3` | 投诉照片上限 |
| `app.occupy.expire-scan-millis` | `60000` | 到期扫描间隔（15s 后首次执行） |
| `app.cors.allowed-origins` | `localhost:5173`、`localhost:4173` | 前端开发服务器来源 |
| `app.integration.enc-key` | 开发默认值 | 外部凭据 AES-128-GCM 密钥，**生产必须用 `INTEGRATION_ENC_KEY` 覆盖**；支持 `base64:` 前缀的 16 字节原始密钥 |
| `app.integration.map-system-code` | `CHUNENG_MAP` | 地图源在凭据表中的系统标识 |
| `app.integration.map-api-base` | `http://115.159.67.12:8088` | 源系统地图数据接口 |
| `app.integration.map-auth-base` | `http://115.159.67.12:8081` | 源系统登录鉴权接口 |
| `app.integration.map-project-id` | `P000000086` | 武汉楚能二期项目 |
| `app.integration.map-version-id` | `166` | 地图版本 v6 |
| `app.integration.map-cache-seconds` | `600` | 地图数据缓存秒数 |
| `app.integration.map-failure-cooldown-seconds` | `60` | 拉取失败后的冷却秒数，期间用本地兜底 |

生产环境至少覆盖：

```bash
export JWT_SECRET='<32字节以上的随机字符串>'
export DB_PASSWORD='<强密码>'
export SPRING_PROFILES_ACTIVE=mysql
export INTEGRATION_ENC_KEY='<外部凭据加密密钥>'
```

### 外部系统凭据（武汉楚能二期地图源）

- 凭据只以密文存 `external_credential` 表（`v1:Base64(IV‖密文‖Tag)`，AES-128-GCM，随机 IV），库里查不到明文。
- 写入：`PUT /api/integrations/credentials/CHUNENG_MAP`（仅 `MANAGER`），请求体含明文，服务端落库前即加密，响应只回账号掩码。
- 读取：`GET /api/integrations/credentials/CHUNENG_MAP` 回状态与掩码；需要明文时显式 `?reveal=true`，服务端写审计日志（记录操作人/系统/场景，不记录凭据）。
- 地图接口按缓存周期解密调用源系统，用完即弃，不缓存明文、不写日志。
- 密钥变更会导致已有密文无法解密，此时重新 `PUT` 一次凭据即可。

---

## 6. 数据库脚本

| 脚本 | 内容 |
| --- | --- |
| `V1__schema.sql` | 12 张表：`sys_user`、`road`、`site_map`、`business_sequence`、`occupy_application`、`occupy_segment`、`occupy_vehicle`、`occupy_safety`、`application_history`、`complaint`、`complaint_photo`、`auth_refresh_token`，含主键、唯一索引、普通索引、外键 |
| `V2__seed_base.sql` | 8 个账号（BCrypt，密码 `1`）、25 条道路（与原型 `site-map.json` 完全一致）、平面图底图 SVG、单号流水 |
| `V3__seed_demo.sql` | 12 张演示单据（昨日 / 今日 / 明日，含严重冲突、一般冲突、草稿、管理员补录）+ 路段/车辆/安全措施/处理记录 + 2 条投诉 |

**日期占位符**：演示数据不写死日期，Flyway 执行前由 `DatabaseMigrationConfig` 替换 `${today}` `${tomorrow}` `${yesterday}` `${*Compact}` `${now}`，因此任何一天启动都能看到"昨天/今天/明天"的数据。

**重置数据**：

```bash
mysql -uroot -p -e "DROP DATABASE road_occupy; CREATE DATABASE road_occupy DEFAULT CHARACTER SET utf8mb4 DEFAULT COLLATE utf8mb4_general_ci;"
# 重启应用，Flyway 重新执行 V1~V3
```

**新增变更**：加 `V4__xxx.sql`，不要修改已执行过的脚本（`validate-on-migrate=true` 会校验 checksum）。

---

## 7. 接口速查

完整参数、响应示例与异常码见 [`docs/03-接口文档.md`](docs/03-接口文档.md)，或直接打开 Swagger UI。

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/auth/login` | 公开 | 登录 |
| POST | `/api/auth/refresh` | 公开 | 刷新令牌（轮换） |
| POST | `/api/auth/logout` | 登录 | 吊销刷新令牌 |
| GET | `/api/auth/me` | 登录 | 当前用户 |
| GET | `/api/applications` | 登录 | 列表（劳务仅本人） |
| POST | `/api/applications` | LABOR | 新建（存草稿 / 提交） |
| POST | `/api/applications/manager-create` | MANAGER | 现场补录 |
| GET | `/api/applications/{id}` | 登录 | 详情 |
| PUT | `/api/applications/{id}` | LABOR | 改草稿 / 驳回后改并重提 |
| POST | `/api/applications/{id}/submit` | LABOR | 提交 / 重提 |
| POST | `/api/applications/{id}/withdraw` | LABOR | 撤回 |
| GET | `/api/applications/{id}/conflicts` | 登录 | 本单冲突命中 |
| POST | `/api/applications/{id}/complaints` | LABOR | 提交投诉 |
| POST | `/api/applications/{id}/approve` | MANAGER | 通过 |
| POST | `/api/applications/{id}/reject` | MANAGER | 驳回 |
| POST | `/api/applications/{id}/approve-with-edit` | MANAGER | 修改后通过 |
| PUT | `/api/applications/{id}/manager-edit` | MANAGER | 编辑不改状态 |
| POST | `/api/applications/{id}/cancel` | MANAGER | 取消占道 |
| GET | `/api/workbench/summary` | MANAGER | 工作台指标 |
| GET | `/api/conflicts` | MANAGER | 冲突分组（默认明日） |
| GET | `/api/conflicts/{featureId}` | MANAGER | 单路段冲突组 |
| POST | `/api/conflicts/resolve` | MANAGER | 保留原单，其余驳回 |
| GET | `/api/meetings/{date}` | MANAGER | 协调会视图 |
| POST | `/api/meetings/{date}/confirm` | MANAGER | 确认并生成次日总图 |
| GET | `/api/complaints` | 登录 | 投诉列表 |
| GET | `/api/complaints/{id}` | 登录 | 投诉详情 |
| POST | `/api/complaints/{id}/reply` | MANAGER | 回复投诉 |
| GET | `/api/map/site` | 登录 | 平面图要素 + 底图 |
| GET | `/api/map/overview` | 登录 | 占道总图 |
| GET/PUT | `/api/profile` | 登录 | 个人资料 |
| GET | `/api/meta` | 登录 | 字典与规则常量 |
| GET | `/api/health`、`/api/ready` | 公开 | 健康检查 |

### 一次性冒烟脚本

```bash
BASE=http://localhost:8080
jq_get() { python -c "import sys,json;d=json.load(sys.stdin);print(eval('d'+sys.argv[1]))" "$1"; }

# 登录
T=$(curl -s -X POST $BASE/api/auth/login -H "Content-Type: application/json" \
     -d '{"account":"1","password":"1"}' | jq_get "['data']['accessToken']")
M=$(curl -s -X POST $BASE/api/auth/login -H "Content-Type: application/json" \
     -d '{"account":"2","password":"1"}' | jq_get "['data']['accessToken']")

# 劳务：明日列表
curl -s -H "Authorization: Bearer $T" "$BASE/api/applications?dateScope=TOMORROW" | jq_get "['data']['total']"

# 管理端：工作台 + 冲突 + 总图
curl -s -H "Authorization: Bearer $M" $BASE/api/workbench/summary | jq_get "['data']"
curl -s -H "Authorization: Bearer $M" $BASE/api/conflicts | jq_get "['data'][0]['severityLabel']"
curl -s -H "Authorization: Bearer $M" "$BASE/api/map/overview?date=$(date -d tomorrow +%F)" \
  | jq_get "['data']['summary']"

# 协调会强制确认
curl -s -X POST "$BASE/api/meetings/$(date -d tomorrow +%F)/confirm" \
  -H "Authorization: Bearer $M" -H "Content-Type: application/json" -d '{"force":true}'
```

---

## 8. 关键业务规则（速记）

1. **劳务端只能申请次日**，当天 **15:30** 后不再受理新的次日提交（已保存的草稿仍可改）。
2. 提交时**一次只能选一段路**（草稿最多 3 段），占道范围 **≥10m**，不得超出道路全长。
3. `allowHalf=false` 的 5 条道路（`hNw`/`hNm`/`hNe`/`hSw`/`hSe`）**只能全幅**。
4. **冲突**：同日 + 路段有交集 + 时间重叠 ≥30 分钟 + 双方 `PENDING/APPROVED`；双方均全幅为「严重」，否则「一般」。
5. 冲突**不阻断提交**，只在详情提示、管理端列表标红置顶，最终由协调会裁决。
6. 状态机：`DRAFT → PENDING → APPROVED → EXPIRED`；`PENDING → DRAFT`（撤回）、`→ REJECTED`（驳回）；`REJECTED → PENDING`（重提）；`APPROVED → REJECTED`（取消，`action=CANCEL`）。
7. 单号 `ZD-yyyyMMdd-001`，按日流水、行级锁取号，重复导入数据也不会重号。
8. 已通过且时段结束的单据，由定时任务（60s）自动置为 `EXPIRED`。

---

## 9. 日志与排查

- 每个请求生成 `traceId`，返回体与响应头 `X-Request-Id` 都有，日志为 JSON（`logback-spring.xml`），可直接按 `traceId` 检索。
- 统一响应：`{code,message,data,traceId,timestamp}`；业务失败同时给对应 HTTP 状态（400/401/403/404/409/500）。
- 常见问题：

| 现象 | 原因与处理 |
| --- | --- |
| `No compiler is provided in this environment` | `JAVA_HOME` 未指向 JDK，命令前加 `JAVA_HOME='D:\jdk8'` |
| `Failed to bind properties under 'app.occupy.deadline'` | `deadline` 被写成非字符串（YAML 会把 `15:30` 解析成数字），保持引号 `"15:30"` |
| 启动后无日志直接退出 | 日志编码器与 JDK8 不兼容，本项目已固定 `logstash-logback-encoder:7.2`，勿随意升级 |
| 详情接口 500 `MultipleBagFetchException` | 不要对多个集合做 `join fetch`，已用 `default_batch_fetch_size=50` 替代 |
| 审批报 `STATE_CONFLICT 只有待审批的申请可以审批` | 单据不是 `PENDING`（草稿/已通过/已驳回都不能审批） |
| 提交次日申请报 `400 劳务端仅可申请次日` | `applyDate` 必须等于明天；提交时间已不限（15:30 截止规则于 2026-12-04 取消） |
| `409 CONFLICT_EXISTS` | 协调会仍有冲突，前端二次确认后带 `{"force":true}` 再调 |
| 中文乱码 | 库/表/连接串都要 `utf8mb4`，`serverTimezone=Asia/Shanghai` |
| 单号重复 | 手工导入过数据但未同步 `business_sequence`；服务会查 `max(code)` 兜底，仍冲突则校正该表 |
| 端口占用 | `--server.port=9090` 或设置 `SERVER_PORT` |

---

## 10. 与前端联调

前端工程在 `D:\HBuilderProjects\tempRoadMgmt`（Vue 3 + Vite），与本工程**没有任何代码级依赖**，联调只需两步：

1. 后端启动后确认 `app.cors.allowed-origins` 包含前端开发地址（默认已含 `http://localhost:5173`、`http://127.0.0.1:5173`、`http://localhost:4173`、`http://127.0.0.1:4173`）。若前端跑在其他端口，加环境变量或改 `application.yml` 后重启。
2. 前端把本地 mock 层（`src/api/*`）的基址指向 `http://localhost:8080`，登录后把 `accessToken` 放进 `Authorization: Bearer <token>`；收到 `401` 时用 `refreshToken` 调 `/api/auth/refresh` 换新令牌（注意**旧刷新令牌会立即失效**，需保存返回的新值）。

跨域细节：

- 允许的请求头：`Authorization`、`Content-Type`；暴露响应头：`X-Request-Id`（便于前端把 traceId 打进错误上报）。
- 不使用 Cookie，纯 Bearer 令牌，因此不需要 `allowCredentials=true`，也不涉及 CSRF token。

---

## 11. 文档索引

| 文档 | 内容 |
| --- | --- |
| [`docs/01-需求分析.md`](docs/01-需求分析.md) | 系统定位、角色权限矩阵、17 个页面对后端的要求、业务流程与规则、字段清单、非功能需求、范围取舍 |
| [`docs/02-数据模型.md`](docs/02-数据模型.md) | 概念模型与 ER 图、12 张表逐字段说明、索引与外键设计理由、枚举字典、状态机与不变量、初始化数据分布、运维要点 |
| [`docs/03-接口文档.md`](docs/03-接口文档.md) | 通用约定（响应壳、错误码、鉴权、分页）、31 个接口的路径/方法/参数/响应/异常、完整 curl 示例 |
