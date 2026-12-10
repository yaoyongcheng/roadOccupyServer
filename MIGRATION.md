# roadOccupyServer → Go 迁移说明

本文档说明 `D:\HBuilderProjects\roadOccupyServer`（Spring Boot 2.7 / JDK8 / MySQL）如何等价迁移为
`D:\HBuilderProjects\roadOccupyServer`（Go 1.27 / 纯标准库 + MySQL 驱动），以及切换、验证与回滚方式。

- 迁移原则：**不改接口、不改业务规则、不改库表**。前端 `tempRoadMgmt` 无需任何改动即可切换。
- 兼容目标：HTTP 路径、请求体、响应 JSON 结构、字段命名与可空性、错误码与提示文案、状态机流转、
  SQL 语义与事务边界、配置项名称与默认值、定时任务行为全部对齐。

---

## 1. 结论速览

| 维度 | 结果 |
| --- | --- |
| HTTP 路由 | 44 条（Java `@RequestMapping` 44 个），全部一一对应 |
| 统一响应外壳 | `{code,message,data,traceId,timestamp}` 一致；`data` 为空时省略（对应 `non_null`） |
| 错误码 | 13 个枚举值与文案逐字一致 |
| 只读接口对比 | 27 个请求逐字段一致（仅 `traceId`/`timestamp` 天然不同） |
| 写链路对比 | 66 步场景，落库结果逐表一致；响应仅剩 2 类已解释差异（见第 6 节） |
| 地图渲染 | SVG 字节相同（30876 B）、`viewBox`/`features`/`labels` 全等 |
| 认证 | Java 签发的 AccessToken 可直打 Go，反之亦然（HS256 同密钥同 claims） |
| 数据库 | 表结构、`flyway_schema_history`、全部业务数据逐行一致 |

---

## 2. 代码结构映射

| Java（`src/main/java/com/pcxx/roadoccupy`） | Go（`internal/…`） | 说明 |
| --- | --- | --- |
| `web/*Controller.java`（9 个） | `web/router.go` | 路由注册 + handler，按原 Controller 分组注释 |
| `service/*.java`（18 个） | `svc/*.go` | 业务服务一一对应 |
| `repository/*.java`（11 个） | `data/*.go` | 手写 SQL 取代 Spring Data JPA |
| `domain/entity`, `domain/enums` | `core/model.go` | 实体与枚举（含 `Label()` 中文标签） |
| `vo/*.java`（25 个） | `core/vo.go` | 出参结构，`omitempty` 对应 `non_null` |
| `dto/*.java`（14 个） | `svc/requests.go` | 入参结构 + 校验函数 |
| `common/ErrorCode.java` | `core/errors.go` | 错误码表 |
| `common/ApiResponse.java` | `web/response.go` | 响应外壳与写出 |
| `common/ApiException.java` | `core/errors.go`（`ApiError`） | 业务异常 |
| `common/GlobalExceptionHandler.java` | `web/response.go` + `web/middleware.go` | 异常到响应码的映射 |
| `common/PageResult.java` | `core/vo.go`（`PageResult[T]`） | 分页外壳 |
| `common/TraceIdFilter.java` | `web/middleware.go`（`withTrace`） | traceId 生成与回写 |
| `security/JwtTokenProvider.java` | `svc/auth.go` | HS256 签发/校验、刷新令牌 |
| `security/JwtAuthenticationFilter.java` | `web/middleware.go`（`withAuth`） | 令牌解析与失败分支 |
| `security/UserPrincipal.java` | `core/model.go`（`Principal`） | 当前用户 |
| `security/RestAuthenticationEntryPoint.java`<br>`security/RestAccessDeniedHandler.java` | `web/middleware.go` | 401 / 403 统一响应 |
| `support/FormatUtils.java`, `TimeUtils.java` | `core/format.go`, `core/types.go` | 里程、时段、日期时间格式化 |
| `support/ConflictGroup.java`, `ConflictSeverity.java` | `core/conflict.go` | 冲突分组 |
| `support/CredentialCipher.java` | `svc/cipher.go` | AES-128-GCM |
| `support/MetaData.java` | `svc/requests.go` + `router.go`(`${meta}`) | 字典项 |
| `support/JsonCodec.java` | `svc/mapper.go`（`ReadChanges`） | 变更 JSON 编解码 |
| `config/*.java` | `config/config.go` | 配置读取与启动期校验 |
| `RoadOccupyApplication.java` | `cmd/server/main.go` | 装配、定时任务、优雅停机 |

Go 侧共 30 个源文件、约 10.6k 行（Java 侧 125 个文件）。

---

## 3. 接口清单（44 条，与 Java 完全一致）

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/auth/login` | 公开 | 账号密码登录，返回 access/refresh 令牌 |
| POST | `/api/auth/refresh` | 公开 | 刷新令牌换新（旧的立即吊销） |
| POST | `/api/auth/logout` | 公开 | 吊销刷新令牌（幂等） |
| GET | `/api/auth/me` | 登录 | 当前用户 |
| GET | `/api/health` | 登录 | 存活探针 |
| GET | `/api/ready` | 登录 | 就绪探针（含 DB Ping） |
| GET | `/api/profile` | 登录 | 个人中心 |
| PUT | `/api/profile` | 登录 | 修改姓名/单位/电话 |
| GET | `/api/meta` | 登录 | 用途、车型、安全措施、驳回预设等字典 |
| GET | `/api/applications` | 登录 | 列表（statuses/keyword/occupyType/date/dateScope/page/size/sort） |
| POST | `/api/applications` | 劳务 | 新建申请（可带 submit） |
| POST | `/api/applications/manager-create` | 管理员 | 地图现场补录（直接已通过） |
| GET | `/api/applications/{id}` | 本人或管理员 | 详情 |
| PUT | `/api/applications/{id}` | 劳务 | 改草稿 / 改后重提 |
| POST | `/api/applications/{id}/submit` | 劳务 | 提交 |
| POST | `/api/applications/{id}/withdraw` | 劳务 | 撤回 |
| GET | `/api/applications/{id}/conflicts` | 本人或管理员 | 本单冲突 |
| POST | `/api/applications/{id}/approve` | 管理员 | 通过 |
| POST | `/api/applications/{id}/reject` | 管理员 | 驳回（意见必填） |
| POST | `/api/applications/{id}/approve-with-edit` | 管理员 | 修改后通过（调整说明必填） |
| PUT | `/api/applications/{id}/manager-edit` | 管理员 | 编辑单据不改状态 |
| POST | `/api/applications/{id}/cancel` | 管理员 | 取消占道 |
| GET | `/api/complaints` | 登录 | 投诉列表（劳务仅本人） |
| GET | `/api/complaints/{id}` | 本人或管理员 | 投诉详情 |
| POST | `/api/applications/{id}/complaints` | 劳务 | 发起投诉（≤3 张照片） |
| POST | `/api/complaints/{id}/reply` | 管理员 | 回复投诉 |
| GET | `/api/workbench/summary` | 管理员 | 待审/冲突/今日明日通过 |
| GET | `/api/conflicts` | 登录 | 冲突分组 |
| GET | `/api/conflicts/{featureId}` | 登录 | 单路段冲突 |
| POST | `/api/conflicts/resolve` | 管理员 | 协调会保留原单 |
| GET | `/api/meetings/{date}` | 登录 | 协调会视图 |
| POST | `/api/meetings/{date}/confirm` | 管理员 | 协调会确认（可 force） |
| GET | `/api/map/site` | 登录 | 地图底图（矢量 + 标签） |
| GET | `/api/map/overview` | 登录 | 占道总图（按日期时段着色） |
| GET | `/api/map/picture` | 登录 | 源系统预览图（二进制，`max-age=3600`） |
| GET | `/api/map/snapshot` | 登录 | 快照状态 |
| GET | `/api/map/snapshot/history` | 登录 | 快照历史 |
| POST | `/api/map/snapshot/sync` | 管理员 | 同步源系统地图 |
| GET | `/api/integrations/credentials/{systemCode}` | 管理员 | 凭据状态（脱敏） |
| PUT | `/api/integrations/credentials/{systemCode}` | 管理员 | 保存凭据 |
| GET | `/api/integrations/credentials/{systemCode}/secret` | 管理员 | 查看明文凭据 |
| GET | `/actuator/health` | 公开 / 带令牌 | Spring Actuator 健康检查 |
| GET | `/actuator/info` | 公开 | `{}` |
| GET | `/v3/api-docs` | 公开 | OpenAPI（构建期从 Java 侧固化） |
| GET | `/v3/api-docs/swagger-config` | 公开 | Swagger UI 配置 |
| GET | `/swagger-ui.html`、`/swagger-ui/**` | 公开 | Swagger UI 静态资源（内置） |

> `/actuator/metrics`、`/actuator` 在 Java 侧被安全配置拦截（401），Go 侧行为一致。

---

## 4. 配置项对照

Go 侧只认环境变量，名字、默认值、校验规则与 `application.yml` 完全一致；未设置时取同样的默认值。

| yml 项 | 环境变量 | 默认值 |
| --- | --- | --- |
| `server.port` | `SERVER_PORT` | `8080` |
| `spring.datasource.url` 主机 | `DB_HOST` | `localhost` |
| 端口 | `DB_PORT` | `3306` |
| 库名 | `DB_NAME` | `road_occupy` |
| 用户名 | `DB_USERNAME` | `root` |
| 密码 | `DB_PASSWORD` | `root` |
| `app.jwt.secret` | `JWT_SECRET` | `pcxx-road-occupy-dev-secret-key-please-change-in-production`（启动期校验 ≥32 字节） |
| `app.jwt.access-token-days` | `JWT_ACCESS_DAYS` | `30` |
| `app.jwt.refresh-token-days` | `JWT_REFRESH_DAYS` | `30` |
| `app.jwt.issuer` | — | `road-occupy`（常量） |
| `app.occupy.deadline` | — | `15:30`（常量） |
| `app.occupy.apply-days-ahead` | `OCCUPY_APPLY_DAYS_AHEAD` | `1` |
| `app.occupy.max-segments` | — | `3` |
| `app.occupy.max-submit-segments` | — | `1` |
| `app.occupy.min-segment-meters` | — | `10` |
| `app.occupy.conflict-overlap-minutes` | `OCCUPY_CONFLICT_OVERLAP_MINUTES` | `30` |
| `app.occupy.max-photos` | — | `3` |
| `app.occupy.expire-scan-millis` | — | `60000` |
| `app.occupy.expire-scan-initial-delay` | — | `15000` |
| `app.cors.allowed-origins` | `CORS_ALLOWED_ORIGINS`（逗号分隔） | `http://localhost:5173,http://127.0.0.1:5173,http://localhost:4173,http://127.0.0.1:4173` |
| `app.cors.max-age-seconds` | — | `3600` |
| `app.integration.enc-key` | `INTEGRATION_ENC_KEY` | `pcxx-road-occupy-integration-dev-key-please-change`（启动期校验非空） |
| `app.integration.map-system-code` | `INTEGRATION_MAP_SYSTEM_CODE` | `CHUNENG_MAP` |
| `app.integration.map-api-base` | `INTEGRATION_MAP_API_BASE` | `http://115.159.67.12:8088` |
| `app.integration.map-auth-base` | `INTEGRATION_MAP_AUTH_BASE` | `http://115.159.67.12:8081` |
| `app.integration.map-project-id` | `INTEGRATION_MAP_PROJECT_ID` | `P000000086` |
| `app.integration.map-version-id` | `INTEGRATION_MAP_VERSION_ID` | `166` |
| `app.integration.map-cache-seconds` | `INTEGRATION_MAP_CACHE_SECONDS` | `600` |
| `app.integration.map-failure-cooldown-seconds` | `INTEGRATION_MAP_FAILURE_COOLDOWN` | `60` |

连接串固定附加 `parseTime=true&loc=Local`（等价 `serverTimezone=Asia/Shanghai`）。
连接池默认 10 个连接、2 个空闲（对应 Hikari `maximum-pool-size=10` / `minimum-idle=2`）。

---

## 5. 关键行为对齐点

### 5.1 统一响应外壳与可空性
- 成功：`{"code":"OK","message":"ok","data":…,"traceId":…,"timestamp":…}`
- 失败：`code/message/data`（`data` 仅在需要透出 details 时出现，例如冲突详情、校验明细）
- `data` 为 `null` 的字段一律省略 —— 对应 Spring 的 `default-property-inclusion: non_null`，Go 侧用 `omitempty` 逐字段标注。
- 响应体**不追加换行**（Jackson 行为），已按字节对齐。
- 未知路径返回 Spring 默认错误页结构：`{timestamp,status,error,path}`。

### 5.2 时间格式
- `LocalDate` → `2026-12-07`
- `LocalDateTime` → `2026-12-07T18:08:34.863`，末尾的 0 省略（`.28` 而非 `.280`），无小数时不含小数点；Go 侧统一裁到毫秒再格式化。
- JSON 入参同样接受上述格式；`FlexInt` 容忍字符串/数字两种形态（对应 Jackson 宽松绑定）。

### 5.3 错误码与文案（13 个，逐字一致）
`OK / INVALID_PARAM / VALIDATION_ERROR / UNAUTHORIZED / TOKEN_EXPIRED / TOKEN_INVALID / BAD_CREDENTIALS / FORBIDDEN / NOT_FOUND / STATE_CONFLICT / COMPLAINT_ALREADY_REPLIED / CONFLICT_EXISTS / INTERNAL_ERROR`

HTTP 状态码映射与 Java `HttpStatus` 一致；业务异常优先于框架异常，校验失败带 `FIELD` 级明细。

### 5.4 状态机
`DRAFT → PENDING → SITE_PENDING → APPROVED / REJECTED`，`PENDING|SITE_PENDING|APPROVED → REJECTED`（取消占道，动作记 `CANCEL`）。共五种状态，无 `EXPIRED`。
- 仅 `DRAFT/REJECTED` 可提交、可编辑；仅 `PENDING` 可撤回；仅 `PENDING` 可审批。
- 每次流转写 `application_history`，`changes` 为 11 个字段的中文差异文案（JSON 数组）。
- 不再有到期定时任务：占道时段结束不改变状态，`APPROVED` 是终态（V9 已把历史 `EXPIRED` 并回 `APPROVED`）。

### 5.5 冲突引擎
判定条件：**同申请日期 + 同路段（featureId）+ 时段重叠 ≥ 30 分钟 + 双方均为 `PENDING/APPROVED`**。
- 严重度：双方均为 `FULL` → `SEVERE`（严重），其余 → `GENERAL`（一般）。
- 排序：严重优先，其次按重叠分钟数倒序。
- 协调会分组按路段分桶，组内按提交时间升序；组内首单保留、其余驳回。
- 列表/工作台的冲突数按「日期池」批量计算，避免 N+1（与 Java `loadPools` 同策略）。

### 5.6 编号生成
`ZD-yyyyMMdd-###`，按 `business_sequence`（`for update` 行锁）自增，每天从 001 开始。

### 5.7 认证与令牌
- AccessToken：HS256 自实现，claims `sub/iss/account/role/name/iat/exp`，有效期 30 天。
- RefreshToken：36 字节随机数 base64url，**库中只存 SHA-256 摘要**，刷新即轮换并吊销旧令牌。
- 登录密码用 BCrypt 校验（`golang.org/x/crypto/bcrypt`，可直接校验 Spring `BCryptPasswordEncoder` 生成的 hash）。
- 失败分支与文案：缺令牌 `UNAUTHORIZED`、过期 `TOKEN_EXPIRED`、非法 `TOKEN_INVALID`，账号停用按 `TOKEN_INVALID` 处理。
- 令牌双向互通已验证（Java↔Go 交叉请求 200）。

### 5.8 外部凭据
AES-128-GCM 加解密，密钥支持 `base64:` 前缀原始 16 字节，否则按 SHA-256 取前 16 字节派生。
出参对明文做掩码（`****`），仅 `/secret` 接口在管理员身份下返回明文。

### 5.9 地图投影
GCJ-02 → 米制 → 逆时针旋转 26°（与前端 `tempRoadMgmt` 约定一致）→ 视口宽 400。
`/api/map/site` 的 `svg` 与 Java 侧**逐字节相同**（30876 B），`viewBox 0 0 400 308`、`features 46`、`labels 26`。
数据来源优先级：库内快照 → 源系统实时 → 本地 `road`/`site_map` 兜底；外部超时不阻塞页面（失败冷却 60s）。

### 5.10 事务与并发
- 每个写操作一个事务；子表（segments/vehicles/safety）整表替换，`history` 仅追加。
- 编号申请走行锁，避免并发重号。
- 只读查询不加锁；连接池上限与 Hikari 一致。

---

## 6. 已知差异（均已评估，不影响业务）

| # | 差异 | 原因 | 影响 |
| --- | --- | --- | --- |
| 1 | 变更类接口（撤回/通过/驳回/修改后通过/取消）的响应里，Java 的 `history` 比 Go **多一条末尾重复项** | Java 在 `@Transactional` 内先 `save` 再重新 `findById` 拼装 VO，JPA 一级缓存把刚新增的 `ApplicationHistory` 又并入集合，属响应层副作用 | **落库数据完全一致**（两库 `application_history` 均 59 行、动作序列相同）。Go 返回的是库中真实集合，更准确 |
| 2 | 子表代理主键 `id` 的自增值可能相差 1~2 | 更新单据时「整表替换」的插入次数略有差异（Java/JPA 与手写 SQL 的批量策略不同），自增序列被多消耗了几个值 | 主键仅库内使用，**不出现在任何接口**；业务字段逐行一致 |
| 3 | 时间戳小数位可能为 1~3 位 | Java `LocalDateTime.now()` 为毫秒精度，Go 取纳秒后统一裁到毫秒并去尾零 | 格式规则一致，值本身每次运行都不同 |

---

## 7. 构建与运行

```bash
# 环境（本机验证用的便携 Go 1.27.4）
export PATH=/d/Tools/go1.27.4/go/bin:$PATH
export GOPATH=/d/Tools/go-work
export GOMODCACHE=/d/Tools/go-work/pkg/mod
export GOPROXY=https://goproxy.cn,direct
export GOSUMDB=off

cd /d/HBuilderProjects/roadOccupyServer
go build ./...                       # 编译检查
go vet ./...                         # 静态检查
go build -o bin/road-occupy-go.exe ./cmd/server

# 生产启动（示例：与 Java 完全相同的环境变量）
SERVER_PORT=8080 DB_NAME=road_occupy DB_USERNAME=root DB_PASSWORD=root \
JWT_SECRET='<≥32 字节的密钥>' INTEGRATION_ENC_KEY='<密钥>' \
./bin/road-occupy-go.exe
```

依赖仅 2 个：`github.com/go-sql-driver/mysql@v1.8.1`、`golang.org/x/crypto@v0.31.0`。

---

## 8. 验证方式

验证分四层，全部可在本机复现。

### 第 0 层：库克隆（不动生产库）
```bash
MYSQL=/d/mysql/mysql-8.0.28-winx64/bin/mysql.exe
# 导出生产库
$MYSQL -uroot -proot --default-character-set=utf8mb4 -e "..." > /d/Tools/road_occupy_dump.sql
# 克隆两份，供 Go / Java 各连一份，互不干扰
for db in verify_go verify_java; do
  $MYSQL -uroot -proot --default-character-set=utf8mb4 -e \
    "DROP DATABASE IF EXISTS $db; CREATE DATABASE $db DEFAULT CHARACTER SET utf8mb4;"
  $MYSQL -uroot -proot --default-character-set=utf8mb4 $db < /d/Tools/road_occupy_dump.sql
done
```

### 第 1 层：只读接口逐字段比对
Go 连 `verify_go`（或直连生产库只读）、Java 连同一库，对 27 个请求做结构级 diff，
屏蔽 `traceId`/`timestamp` 后应零差异。

```bash
cd /d/HBuilderProjects/tempRoadMgmt/.tmp
node compare.mjs            # 管理员 / 劳务双视角 + 8 个详情 + 地图
```

### 第 2 层：写链路 66 步场景
两个克隆库分别指向 Go 与 Java，跑同一套写操作（登录分支、鉴权分支、校验分支、权限分支、
草稿→提交→撤回→再提交→审批→驳回→重提→修改后通过→管理员编辑→取消、补录、协调会、投诉、
刷新/登出、个人中心、404），逐步比对响应。

```bash
cd /d/HBuilderProjects/tempRoadMgmt/.tmp
node scenario.mjs http://127.0.0.1:8082 scenario-go.json     # Go + verify_go
node scenario.mjs http://127.0.0.1:8083 scenario-java.json   # Java + verify_java
node diff-scenario.mjs
```

### 第 3 层：落库数据逐表比对
归一化时间戳与子表自增 id 后逐行 diff，应全部一致。

```bash
TABLES="occupy_application occupy_segment occupy_vehicle occupy_safety \
        application_history complaint complaint_photo business_sequence sys_user \
        external_credential road site_map map_snapshot map_snapshot_feature map_snapshot_picture"
# 各表 SELECT * ORDER BY id 导出后，用正则把日期时间替换为 <T> 再 diff
```

### 第 4 层：令牌互通与运维端点
```bash
# Java 签发 → 打 Go；Go 签发 → 打 Java，均应 200
JT=$(curl -s -X POST http://127.0.0.1:8083/api/auth/login -H 'Content-Type: application/json' \
     -d '{"account":"2","password":"1","role":"MANAGER"}' | jq -r .data.accessToken)
curl -s http://127.0.0.1:8082/api/auth/me -H "Authorization: Bearer $JT"

# 健康检查 / 文档
curl -s http://127.0.0.1:8080/actuator/health   # java
curl -s http://127.0.0.1:8081/actuator/health   # go（应逐字节相同）
curl -s http://127.0.0.1:8081/v3/api-docs | head -c 200
```

### 本次实测结果
- 只读 27 项：全部仅剩 `traceId`/`timestamp` 差异。
- 写链路 66 步：59 步完全一致；7 步差异 = 5 步「Java 历史多一条尾部重复」+ 2 步「令牌/时间天然不同」。
- 数据表 15 张：归一化后全部一致（`application_history` 均 59 行）。
- 地图：`svg` 相同、`0 0 400 308`、`features 46/46`、`labels 26/26`。
- 令牌互通：双向 200。

---

## 9. 切换与回滚

### 切换（灰度）
1. 保持 Java 服务在 8080，Go 服务用 **8081** 连同一个生产库启动（只读接口可先对比）。
2. 前端把代理指向 8081，或把 Nginx upstream 切到 8081，观察 `X-Request-Id` 日志与业务功能。
3. 确认无异常后，停 Java，把 Go 改回 `SERVER_PORT=8080`（或直接改 Nginx upstream）。

> 注意：两套服务**不要长期同时连生产库**——定时任务（占道自动完成）会重复执行（幂等，但会多写一次 `updated_at`）。

### 回滚
停 Go、起 Java（`java -jar target/run-server.jar`）即可，库表与数据未做任何变更，
`flyway_schema_history` 未被修改，Java 侧 Flyway 校验会直接通过。

### 环境变量清单（切换时需带过去）
`DB_HOST` `DB_PORT` `DB_NAME` `DB_USERNAME` `DB_PASSWORD` `JWT_SECRET` `JWT_ACCESS_DAYS`
`JWT_REFRESH_DAYS` `INTEGRATION_ENC_KEY` `INTEGRATION_MAP_*` `CORS_ALLOWED_ORIGINS`

---

## 10. 交付清单

```
D:\HBuilderProjects\roadOccupyServer\
├── go.mod / go.sum                 # 模块 roadoccupy.local/server
├── README.md                       # 使用说明（构建、配置、接口速查）
├── MIGRATION.md                    # 本文档
├── cmd/server/main.go              # 入口：装配 + 定时任务 + 优雅停机
├── internal/
│   ├── config/config.go            # 环境变量式配置（与 yml 同名同默认值）
│   ├── core/                       # 领域层：模型、出参、错误码、格式化、冲突、时间
│   ├── data/                       # 持久层：手写 SQL、事务封装、逐表 DAO
│   ├── svc/                        # 业务层：申请/审批/投诉/协调会/地图/快照/凭据/认证
│   └── web/                        # 接入层：路由、中间件、响应、actuator、Swagger
├── db/
│   ├── migration/                  # 建表与种子脚本（原 Flyway V1~V6，保留供首次部署）
│   └── application.yml.legacy      # 原 Spring 配置，仅作配置项对照
├── docs/                           # 需求 / 数据模型 / 接口文档（原样保留）
├── scripts/                        # verify_api.py / verify_auth.py（HTTP 层断言，仍可用）
└── bin/road-occupy-go.exe          # 构建产物（不入库）
```

> Java 版源码不再保留在工作区，但完整保存在 git 分支 `legacy-java`（提交 `af640c6`），
> 需要对照时 `git show af640c6:src/main/java/...` 或 `git checkout legacy-java` 即可。

验证脚本与产物位于 `D:\HBuilderProjects\tempRoadMgmt\.tmp\`：
`compare.mjs`（只读对比）、`scenario.mjs`（写链路场景）、`diff-scenario.mjs`（步骤差异）、
`scenario-go.json` / `scenario-java.json`（最近一次双跑结果）。
