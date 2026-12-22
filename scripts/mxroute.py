"""Minimal MXRoute API client. Spec: https://api.mxroute.com/openapi.yaml"""
import json, urllib.error, urllib.request
from common import DOMAIN, ENV, UP, secret
# The key can reach every domain of the account: writes are limited to these.
WRITABLE = {d.strip() for d in ENV["MX_DOMAINS"].split(",") if d.strip()}

def call(method, path, body=None):
    if method != "GET":
        p = path.split("/")
        if len(p) < 4 or p[1] != "domains" or p[2] not in WRITABLE or p[3] not in ("email-accounts", "forwarders"):
            raise PermissionError(f"write refused: {method} {path}")
    r = urllib.request.Request("https://api.mxroute.com" + path, method=method,
        data=None if body is None else json.dumps(body).encode(),
        headers={"X-Server": UP, "X-Username": ENV["MX_USERNAME"], "X-API-Key": secret("mxroute-api-key"),
                 "Content-Type": "application/json", "User-Agent": "MXMail/0.1"})
    try:
        with urllib.request.urlopen(r, timeout=20) as f: status, raw = f.status, f.read()
    except urllib.error.HTTPError as e: status, raw = e.code, e.read()
    try: return status, json.loads(raw) if raw else None
    except ValueError: return status, raw[:300].decode(errors="replace")

if __name__ == "__main__":
    for p in ("/domains", f"/domains/{DOMAIN}/email-accounts", f"/domains/{DOMAIN}/forwarders",
              f"/domains/{DOMAIN}/dns", "/quota", "/quota/email"):
        s, d = call("GET", p); print("GET", p, s, json.dumps(d, ensure_ascii=False)[:1500])
