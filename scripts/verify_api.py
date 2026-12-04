#!/usr/bin/env python
# -*- coding: utf-8 -*-
"""
接口全量验证脚本（覆盖 docs/03-接口文档.md 中全部端点）

用法：
    python scripts/verify_api.py                      # 默认 http://localhost:8081
    python scripts/verify_api.py http://localhost:8080

说明：
    - 会真实写入数据（新建单据、审批、投诉、协调会确认等），请指向独立库实例。
    - 劳务端只允许申请「次日」，且当天 15:30 后不能再提交，超时后部分用例会失败。
    - 退出码 0 表示全部通过，1 表示存在失败项。
"""
import datetime
import json
import sys
import urllib.error
import urllib.parse
import urllib.request

try:
    sys.stdout.reconfigure(encoding="utf-8")
except Exception:
    pass

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8081"
TODAY = datetime.date.today()
TOMORROW = TODAY + datetime.timedelta(days=1)
TODAY_S = TODAY.isoformat()
TOMORROW_S = TOMORROW.isoformat()

RESULTS = []
META = {}


def call(name, method, path, token=None, body=None, expect=200, code="OK"):
    """发起请求并记录结果；expect / code 可传列表表示多个可接受值。"""
    expect_statuses = list(expect) if isinstance(expect, (list, tuple, set)) else [expect]
    if code is None:
        expect_codes = None
    elif isinstance(code, (list, tuple, set)):
        expect_codes = list(code)
    else:
        expect_codes = [code]

    headers = {"Accept": "application/json"}
    data = None
    if body is not None:
        data = json.dumps(body, ensure_ascii=False).encode("utf-8")
        headers["Content-Type"] = "application/json; charset=utf-8"
    if token:
        headers["Authorization"] = "Bearer " + token

    req = urllib.request.Request(BASE + path, data=data, headers=headers, method=method)
    status, payload, raw, err = None, None, "", None
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            status = resp.status
            raw = resp.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as exc:
        status = exc.code
        raw = exc.read().decode("utf-8", "replace")
    except Exception as exc:  # 连接失败等
        err = "%s: %s" % (type(exc).__name__, exc)

    if raw:
        try:
            payload = json.loads(raw)
        except ValueError:
            payload = None

    actual_code = payload.get("code") if isinstance(payload, dict) else None
    ok = (
        err is None
        and status in expect_statuses
        and (expect_codes is None or actual_code in expect_codes)
    )
    RESULTS.append(
        {
            "name": name,
            "method": method,
            "path": path.split("?")[0],
            "status": status,
            "code": actual_code,
            "expect_status": "/".join(str(s) for s in expect_statuses),
            "expect_code": "-" if expect_codes is None else "/".join(expect_codes),
            "ok": ok,
            "err": err,
        }
    )
    print("[%s] %-6s %-46s http=%s code=%s  %s"
          % ("PASS" if ok else "FAIL", method, path.split("?")[0], status, actual_code, name))
    return payload


def data_of(payload):
    return payload.get("data") if isinstance(payload, dict) else None


def app_body(feature="vBn", start="13:00", end="14:00", day=TOMORROW_S,
             start_m=0, end_m=40, occupy="FULL", submit=True,
             reason="接口验证-钢结构吊装", purpose=None,
             unit="中建三局劳务", contact="张伟", phone="13812348001"):
    purposes = META.get("purposes") or ["钢结构吊装"]
    vehicles = META.get("vehicleTypes") or ["汽车吊"]
    safety = META.get("safetyMeasures") or ["路锥"]
    return {
        "applicantUnit": unit,
        "contact": contact,
        "phone": phone,
        "reason": reason,
        "purpose": purpose or purposes[0],
        "applyDate": day,
        "startTime": start,
        "endTime": end,
        "defaultOccupy": occupy,
        "segments": [
            {"featureId": feature, "rangeMode": "CUSTOM", "startM": start_m,
             "endM": end_m, "occupyType": occupy}
        ],
        "vehicles": [{"type": vehicles[0], "count": 1, "note": ""}],
        "safety": safety[:2] if len(safety) >= 2 else list(safety),
        "remark": "",
        "submit": submit,
    }


def main():
    print("=" * 96)
    print("目标环境: %s   今天=%s  次日=%s" % (BASE, TODAY_S, TOMORROW_S))
    print("=" * 96)

    # ---------- 9. 健康检查（免鉴权） ----------
    call("存活探针", "GET", "/api/health", code="OK")
    ready = call("就绪探针(含数据库)", "GET", "/api/ready", code="OK")
    assert isinstance(data_of(ready), dict) and data_of(ready).get("database") == "UP", "数据库未就绪"
    call("Actuator 健康检查", "GET", "/actuator/health", code=None)

    # ---------- 2. 认证 ----------
    call("未带令牌访问受保护接口", "GET", "/api/applications",
         expect=401, code="UNAUTHORIZED")
    call("密码错误", "POST", "/api/auth/login",
         body={"account": "1", "password": "wrong"}, expect=401, code="BAD_CREDENTIALS")
    call("角色不匹配", "POST", "/api/auth/login",
         body={"account": "1", "password": "1", "role": "MANAGER"},
         expect=403, code="FORBIDDEN")

    labor = data_of(call("登录-劳务(账号1)", "POST", "/api/auth/login",
                         body={"account": "1", "password": "1"}))
    manager = data_of(call("登录-管理员(账号2)", "POST", "/api/auth/login",
                           body={"account": "2", "password": "1", "role": "MANAGER"}))
    l_token, m_token = labor["accessToken"], manager["accessToken"]

    call("当前用户", "GET", "/api/auth/me", token=l_token)

    # 刷新令牌轮换：旧令牌复用应被拒绝
    refreshed = data_of(call("刷新令牌", "POST", "/api/auth/refresh",
                             body={"refreshToken": labor["refreshToken"]}))
    l_token = refreshed["accessToken"]
    l_refresh = refreshed["refreshToken"]
    call("旧刷新令牌复用应失败(轮换)", "POST", "/api/auth/refresh",
         body={"refreshToken": labor["refreshToken"]}, expect=401, code="UNAUTHORIZED")

    # ---------- 8. 基础字典 ----------
    meta = data_of(call("字典与规则常量", "GET", "/api/meta", token=l_token)) or {}
    META.update(meta)
    print("       └ 用途/车辆/措施字典各 %d/%d/%d 项"
          % (len(meta.get("purposes") or []), len(meta.get("vehicleTypes") or []),
             len(meta.get("safetyMeasures") or [])))

    # ---------- 6. 平面图 / 占道总图 ----------
    site = call("场内平面图", "GET", "/api/map/site", token=l_token)
    features = data_of(site).get("features") or []
    print("       └ 平面图要素 %d 条" % len(features))
    call("占道总图(默认全天)", "GET", "/api/map/overview?date=" + TOMORROW_S, token=m_token)
    call("占道总图(指定时段)", "GET",
         "/api/map/overview?date=%s&startTime=08:00&endTime=18:00&showConflict=true" % TOMORROW_S,
         token=m_token)
    call("占道总图(时段非法应 400)", "GET",
         "/api/map/overview?date=%s&startTime=18:00&endTime=08:00" % TOMORROW_S,
         token=m_token, expect=400, code="INVALID_PARAM")

    # ---------- 3. 占道申请 ----------
    call("申请列表(劳务,次日待审批)", "GET",
         "/api/applications?dateScope=TOMORROW&status=PENDING,APPROVED&page=0&size=10&sort=SUBMIT_ASC",
         token=l_token)
    call("申请列表(管理员,关键字+日期)", "GET",
         "/api/applications?keyword=" + urllib.parse.quote("占道")
         + "&date=" + TOMORROW_S + "&page=0&size=5",
         token=m_token)

    a1 = data_of(call("新建申请-存草稿", "POST", "/api/applications",
                      token=l_token, body=app_body(submit=False)))
    a1_id = a1["id"]
    print("       └ 草稿 id=%s code=%s status=%s" % (a1_id, a1.get("code"), a1.get("status")))
    call("申请详情", "GET", "/api/applications/%s" % a1_id, token=l_token)
    call("修改草稿", "PUT", "/api/applications/%s" % a1_id, token=l_token,
         body=app_body(start="13:00", end="14:30", submit=False))
    call("提交草稿", "POST", "/api/applications/%s/submit" % a1_id, token=l_token)
    call("本单冲突命中", "GET", "/api/applications/%s/conflicts" % a1_id, token=l_token)

    a2 = data_of(call("新建申请-直接提交(用于审批)", "POST", "/api/applications",
                      token=l_token,
                      body=app_body(feature="vBn", start="09:00", end="10:30")))
    a2_id = a2["id"]
    call("撤回申请", "POST", "/api/applications/%s/withdraw" % a2_id, token=l_token)
    call("重新提交", "POST", "/api/applications/%s/submit" % a2_id, token=l_token)
    call("审批通过", "POST", "/api/applications/%s/approve" % a2_id, token=m_token,
         body={"opinion": "接口验证-同意"})
    call("重复审批应 409", "POST", "/api/applications/%s/approve" % a2_id, token=m_token,
         body={"opinion": "重复"}, expect=409, code="STATE_CONFLICT")

    a3 = data_of(call("新建申请-用于驳回", "POST", "/api/applications", token=l_token,
                      body=app_body(feature="vBn", start="15:00", end="16:00")))
    a3_id = a3["id"]
    call("驳回", "POST", "/api/applications/%s/reject" % a3_id, token=m_token,
         body={"opinion": "接口验证-路段已被占用"})
    call("驳回后修改并重提", "PUT", "/api/applications/%s" % a3_id, token=l_token,
         body=app_body(feature="vBn", start="16:30", end="17:30", submit=True))
    call("驳回时意见为空应 400", "POST", "/api/applications/%s/reject" % a3_id, token=m_token,
         body={"opinion": ""}, expect=[400, 409], code=["VALIDATION_ERROR", "STATE_CONFLICT"])

    a4 = data_of(call("新建申请-用于修改后通过", "POST", "/api/applications", token=l_token,
                      body=app_body(feature="vBn", start="18:00", end="19:00")))
    a4_id = a4["id"]
    edit_body = app_body(feature="vBn", start="18:00", end="18:40", submit=True)
    edit_body["adjustNote"] = "接口验证-结束时间提前到 18:40"
    call("修改后通过", "POST", "/api/applications/%s/approve-with-edit" % a4_id,
         token=m_token, body=edit_body)

    a5 = data_of(call("新建申请-用于管理员编辑", "POST", "/api/applications", token=l_token,
                      body=app_body(feature="vBn", start="20:00", end="21:00")))
    a5_id = a5["id"]
    call("编辑单据(不改状态)", "PUT", "/api/applications/%s/manager-edit" % a5_id,
         token=m_token, body=app_body(feature="vBn", start="20:00", end="20:40"))

    a6 = data_of(call("新建申请-用于取消占道", "POST", "/api/applications", token=l_token,
                      body=app_body(feature="vBn", start="21:00", end="22:00")))
    a6_id = a6["id"]
    call("取消占道", "POST", "/api/applications/%s/cancel" % a6_id, token=m_token)

    call("管理员现场补录(直接已通过)", "POST", "/api/applications/manager-create",
         token=m_token, body=app_body(feature="vBn", start="06:00", end="07:00", day=TODAY_S))
    call("劳务调用管理员补录应 403", "POST", "/api/applications/manager-create",
         token=l_token, body=app_body(day=TODAY_S), expect=403, code="FORBIDDEN")
    call("不存在单据详情应 404", "GET", "/api/applications/999999", token=m_token,
         expect=404, code="NOT_FOUND")
    call("不存在单据审批应 404", "POST", "/api/applications/999999/approve", token=m_token,
         expect=404, code="NOT_FOUND")

    # ---------- 5. 投诉 ----------
    complaint = data_of(call("提交投诉", "POST", "/api/applications/%s/complaints" % a2_id,
                             token=l_token,
                             body={"reason": "接口验证-现场未设置警示标志",
                                   "photos": ["https://example.com/a.jpg"]}))
    c_id = complaint["id"]
    call("投诉列表(管理端)", "GET", "/api/complaints?page=0&size=10", token=m_token)
    call("投诉列表(按状态过滤)", "GET", "/api/complaints?status=SUBMITTED", token=m_token)
    call("投诉详情", "GET", "/api/complaints/%s" % c_id, token=l_token)
    call("回复投诉", "POST", "/api/complaints/%s/reply" % c_id, token=m_token,
         body={"opinion": "接口验证-已要求整改"})
    call("重复回复应 409", "POST", "/api/complaints/%s/reply" % c_id, token=m_token,
         body={"opinion": "重复回复"}, expect=409, code="COMPLAINT_ALREADY_REPLIED")

    # ---------- 4. 工作台 / 冲突 / 协调会 ----------
    call("工作台指标", "GET", "/api/workbench/summary", token=m_token)
    call("劳务访问工作台应 403", "GET", "/api/workbench/summary", token=l_token,
         expect=403, code="FORBIDDEN")

    groups = data_of(call("冲突分组(次日)", "GET", "/api/conflicts", token=m_token)) or []
    print("       └ 冲突分组 %d 组" % len(groups))
    if groups:
        g = groups[0]
        call("单路段冲突分组", "GET",
             "/api/conflicts/%s?date=%s" % (g["featureId"], TOMORROW_S), token=m_token)
        ids = [x["id"] for x in g.get("applications", [])]
        if ids:
            call("协调会保留原单", "POST", "/api/conflicts/resolve", token=m_token,
                 body={"applicationIds": ids})
    else:
        call("单路段冲突分组(无冲突时应 404)", "GET",
             "/api/conflicts/vAm?date=%s" % TOMORROW_S, token=m_token,
             expect=404, code="NOT_FOUND")

    call("协调会视图", "GET", "/api/meetings/%s" % TOMORROW_S, token=m_token)
    call("协调会确认(未强制，有冲突应 409)", "POST",
         "/api/meetings/%s/confirm" % TOMORROW_S, token=m_token, body={},
         expect=[200, 409], code=["OK", "CONFLICT_EXISTS"])
    call("协调会确认并生成总图(force)", "POST",
         "/api/meetings/%s/confirm" % TOMORROW_S, token=m_token, body={"force": True})

    # ---------- 7. 个人中心 ----------
    call("查看个人资料", "GET", "/api/profile", token=l_token)
    call("修改个人资料", "PUT", "/api/profile", token=l_token,
         body={"name": "张伟", "unit": "中建三局劳务", "phone": "13812348001"})

    # ---------- 2.3 登出 ----------
    call("登出(吊销刷新令牌)", "POST", "/api/auth/logout", token=l_token)
    call("登出后刷新令牌应失败", "POST", "/api/auth/refresh",
         body={"refreshToken": l_refresh}, expect=401, code="UNAUTHORIZED")

    # ---------- 汇总 ----------
    total = len(RESULTS)
    failed = [r for r in RESULTS if not r["ok"]]
    print("=" * 96)
    print("接口验证汇总：共 %d 项，通过 %d，失败 %d" % (total, total - len(failed), len(failed)))
    if failed:
        print("-" * 96)
        for r in failed:
            print("FAIL  %s %s  → 实际 http=%s code=%s（期望 http=%s code=%s）%s"
                  % (r["method"], r["path"], r["status"], r["code"],
                     r["expect_status"], r["expect_code"],
                     "  [%s]" % r["err"] if r["err"] else ""))
    print("=" * 96)
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
