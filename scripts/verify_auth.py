#!/usr/bin/env python
# -*- coding: utf-8 -*-
"""
鉴权专项验证：确认除登录/登出/刷新与运维端点外，所有接口都强制校验令牌，
且令牌缺失、过期、伪造时分别返回 401 UNAUTHORIZED / TOKEN_EXPIRED / TOKEN_INVALID。

用法：
    python scripts/verify_auth.py http://localhost:8080

注意：只发鉴权探测请求（401 在进入 controller 前就被拦下，不会写库）；
      末尾会用账号 1 做一次登录 + 登出，只影响该账号的刷新令牌。
"""
import base64
import hashlib
import hmac
import json
import sys
import time
import urllib.error
import urllib.request

BASE = sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8080"
BASE = BASE.rstrip("/")

# 与 application.yml 中 app.jwt.secret 的开发默认值一致
DEV_SECRET = "pcxx-road-occupy-dev-secret-key-please-change-in-production"
WRONG_SECRET = "wrong-secret-for-forged-token-0123456789"

PASS, FAIL = [], []


def b64(raw):
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode()


def make_jwt(secret, exp_offset, subject="2"):
    now = int(time.time())
    header = {"alg": "HS256", "typ": "JWT"}
    payload = {
        "sub": subject,
        "iss": "road-occupy",
        "account": "2",
        "role": "MANAGER",
        "name": "鲍铸",
        "iat": now + exp_offset - 2592000,
        "exp": now + exp_offset,
    }
    h = b64(json.dumps(header, separators=(",", ":")).encode())
    p = b64(json.dumps(payload, separators=(",", ":"), ensure_ascii=False).encode())
    sig = b64(hmac.new(secret.encode(), "{}.{}".format(h, p).encode(), hashlib.sha256).digest())
    return "{}.{}.{}".format(h, p, sig)


def request(method, path, token=None, body=None, raw_header=None):
    url = BASE + path
    data = None
    headers = {"Accept": "application/json"}
    if body is not None:
        data = json.dumps(body, ensure_ascii=False).encode()
        headers["Content-Type"] = "application/json"
    if raw_header is not None:
        headers["Authorization"] = raw_header
    elif token:
        headers["Authorization"] = "Bearer " + token
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=20) as resp:
            return resp.status, parse(resp.read())
    except urllib.error.HTTPError as exc:
        return exc.code, parse(exc.read())


def parse(raw):
    text = raw.decode("utf-8", "replace")
    try:
        return json.loads(text)
    except ValueError:
        return {"_raw": text}


def check(name, cond, detail=""):
    (PASS if cond else FAIL).append(name)
    print(("  [PASS] " if cond else "  [FAIL] ") + name + ("  " + detail if detail else ""))


# 需要令牌的业务端点（来自 docs/03-接口文档.md 全量清单）
PROTECTED = [
    ("GET", "/api/applications"),
    ("GET", "/api/applications/1001"),
    ("GET", "/api/applications/1001/conflicts"),
    ("GET", "/api/auth/me"),
    ("GET", "/api/complaints?page=0&size=10"),
    ("GET", "/api/complaints/1"),
    ("GET", "/api/conflicts"),
    ("GET", "/api/conflicts/vBn"),
    ("GET", "/api/map/site"),
    ("GET", "/api/map/overview?date=2026-12-05"),
    ("GET", "/api/meetings/2026-12-05"),
    ("POST", "/api/meetings/2026-12-05/confirm"),
    ("GET", "/api/meta"),
    ("GET", "/api/profile"),
    ("GET", "/api/workbench/summary"),
    ("POST", "/api/applications"),
    ("POST", "/api/applications/manager-create"),
    ("POST", "/api/applications/1001/submit"),
    ("POST", "/api/applications/1001/withdraw"),
    ("POST", "/api/applications/1001/approve"),
    ("POST", "/api/applications/1001/reject"),
    ("POST", "/api/applications/1001/approve-with-edit"),
    ("POST", "/api/applications/1001/cancel"),
    ("POST", "/api/applications/1001/complaints"),
    ("POST", "/api/conflicts/resolve"),
    ("POST", "/api/complaints/1/reply"),
    ("PUT", "/api/applications/1001"),
    ("PUT", "/api/applications/1001/manager-edit"),
    ("PUT", "/api/profile"),
]

# 明确免鉴权的端点
OPEN_PATHS = [
    ("GET", "/api/health", 200),
    ("GET", "/api/ready", 200),
    ("GET", "/actuator/health", 200),
    ("POST", "/api/auth/logout", 200),
]


def main():
    expired = make_jwt(DEV_SECRET, -3600)
    forged = make_jwt(WRONG_SECRET, 86400)

    print("== 1. 无令牌访问 %d 个业务接口，应全部 401 UNAUTHORIZED" % len(PROTECTED))
    for method, path in PROTECTED:
        status, payload = request(method, path)
        ok = status == 401 and payload.get("code") == "UNAUTHORIZED"
        check("%s %s" % (method, path), ok, "http=%s code=%s" % (status, payload.get("code")))

    print("== 2. 过期令牌（exp 在 1 小时前），应全部 401 TOKEN_EXPIRED")
    for method, path in PROTECTED:
        status, payload = request(method, path, token=expired)
        ok = status == 401 and payload.get("code") == "TOKEN_EXPIRED"
        check("%s %s" % (method, path), ok, "http=%s code=%s" % (status, payload.get("code")))

    print("== 3. 伪造签名令牌，应全部 401 TOKEN_INVALID")
    for method, path in PROTECTED:
        status, payload = request(method, path, token=forged)
        ok = status == 401 and payload.get("code") == "TOKEN_INVALID"
        check("%s %s" % (method, path), ok, "http=%s code=%s" % (status, payload.get("code")))

    print("== 4. 格式错误的 Authorization 头")
    for header in ("Bearer ", "Basic abc", "Bearer not-a-jwt"):
        status, payload = request("GET", "/api/workbench/summary", raw_header=header)
        ok = status == 401 and payload.get("code") in ("UNAUTHORIZED", "TOKEN_INVALID")
        check("Authorization: %r" % header, ok, "http=%s code=%s" % (status, payload.get("code")))

    print("== 5. 提示文案应要求重新登录")
    _, payload = request("GET", "/api/workbench/summary")
    check("缺令牌文案含「请登录」", "请登录" in (payload.get("message") or ""), repr(payload.get("message")))
    _, payload = request("GET", "/api/workbench/summary", token=expired)
    check("过期文案含「重新登录」", "重新登录" in (payload.get("message") or ""), repr(payload.get("message")))
    _, payload = request("GET", "/api/workbench/summary", token=forged)
    check("无效文案含「重新登录」", "重新登录" in (payload.get("message") or ""), repr(payload.get("message")))

    print("== 6. 免鉴权端点不受影响")
    for method, path, expect in OPEN_PATHS:
        status, payload = request(method, path)
        check("%s %s（无需令牌）" % (method, path), status == expect,
              "http=%s code=%s" % (status, payload.get("code")))

    print("== 7. 登录后令牌可用，且有效期为 30 天")
    status, payload = request("POST", "/api/auth/login",
                              body={"account": "1", "password": "1"})
    login_ok = status == 200 and payload.get("code") == "OK"
    check("登录成功", login_ok, "http=%s code=%s" % (status, payload.get("code")))
    if not login_ok:
        print("登录失败，后续用例跳过")
        return summary()
    data = payload["data"]
    token = data["accessToken"]
    check("expiresIn == 2592000 秒（30 天）", data.get("expiresIn") == 2592000, str(data.get("expiresIn")))

    claims = json.loads(base64.urlsafe_b64decode(token.split(".")[1] + "==").decode())
    ttl = claims["exp"] - claims["iat"]
    check("JWT 内 exp-iat == 2592000 秒", ttl == 2592000, str(ttl))

    for method, path in [("GET", "/api/auth/me"), ("GET", "/api/meta"),
                         ("GET", "/api/applications")]:
        status, payload = request(method, path, token=token)
        check("有效令牌 %s %s" % (method, path), status == 200 and payload.get("code") == "OK",
              "http=%s code=%s" % (status, payload.get("code")))

    # 管理端接口需 MANAGER 账号的令牌（劳务访问本应 403）
    status, payload = request("POST", "/api/auth/login", body={"account": "2", "password": "1"})
    manager_token = payload.get("data", {}).get("accessToken") if status == 200 else None
    check("管理员登录成功", bool(manager_token), "http=%s" % status)
    if manager_token:
        for path in ("/api/workbench/summary", "/api/conflicts"):
            status, payload = request("GET", path, token=manager_token)
            check("有效令牌 GET %s" % path, status == 200 and payload.get("code") == "OK",
                  "http=%s code=%s" % (status, payload.get("code")))
        status, payload = request("GET", "/api/workbench/summary", token=token)
        check("劳务令牌访问管理端接口仍 403（角色鉴权未被放宽）",
              status == 403 and payload.get("code") == "FORBIDDEN",
              "http=%s code=%s" % (status, payload.get("code")))

    print("== 8. 登出流程")
    status, payload = request("POST", "/api/auth/logout")
    check("无令牌登出幂等成功", status == 200 and payload.get("code") == "OK",
          "http=%s code=%s" % (status, payload.get("code")))
    status, payload = request("POST", "/api/auth/logout", token="not-a-valid-token")
    check("无效令牌登出仍成功", status == 200 and payload.get("code") == "OK",
          "http=%s code=%s" % (status, payload.get("code")))
    status, payload = request("POST", "/api/auth/logout", token=token)
    check("带令牌登出成功", status == 200 and payload.get("code") == "OK",
          "http=%s code=%s" % (status, payload.get("code")))
    status, payload = request("POST", "/api/auth/refresh",
                              body={"refreshToken": data["refreshToken"]})
    check("登出后刷新令牌失效", status == 401 and payload.get("code") == "UNAUTHORIZED",
          "http=%s code=%s" % (status, payload.get("code")))

    return summary()


def summary():
    print("\n===== 汇总：%d 通过，%d 失败 =====" % (len(PASS), len(FAIL)))
    if FAIL:
        for name in FAIL:
            print("  FAILED: " + name)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
