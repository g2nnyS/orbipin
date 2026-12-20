#!/usr/bin/env python3
"""Check public routing, private caching and login rejection without real tokens."""
import json
import urllib.error
import urllib.request

BASE = "https://orbipin.oines.dev"


def check(path, status, data=None):
    req = urllib.request.Request(BASE + path, data=data, headers={
        "User-Agent": "OrbiPin-Release/1.0", "Content-Type": "application/json"
    })
    try:
        res = urllib.request.urlopen(req, timeout=12)
    except urllib.error.HTTPError as error:
        res = error
    with res:
        if res.status != status:
            raise RuntimeError(f"{path} returned {res.status} (expected {status})")
        if "no-store" not in res.headers.get("Cache-Control", "") or res.headers.get("CF-Cache-Status") == "HIT":
            raise RuntimeError(f"unexpected cache policy for {path}")
        print(res.status, path)
        return res.read()


if __name__ == "__main__":
    assert json.loads(check("/api/v1/health", 200))["ok"]
    assert BASE.encode() in check("/skill.md", 200)
    nonce = json.loads(check("/api/v1/auth/apple/challenge", 200, b""))["nonce"]
    assert len(nonce) >= 40
    check("/api/v1/auth/apple", 401, json.dumps({
        "nonce": nonce, "identityToken": "invalid", "authorizationCode": "invalid",
        "device": {"name": "smoke", "platform": "ios"}
    }).encode())
    check("/api/v1/device/state", 401)
    check("/api/v1/pair", 404, b"{}")
    check("/s/invalid/SKILL.md", 404)
