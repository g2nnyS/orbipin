#!/usr/bin/python3 -I
"""Stream a fixed release to a forced SSH command. No client-selected paths."""
import fcntl
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.request

FILES = ("orbipin", "orbipin-sandboxd", "rootfs/runner", "config.json")
BASE = Path("/opt/orbipin")
CURRENT = BASE / "current"
RELEASES = BASE / "releases"


def send(folder):
    for name in FILES:
        data = (folder / name).read_bytes()
        sys.stdout.buffer.write(len(data).to_bytes(4, "big"))
        sys.stdout.buffer.write(hashlib.sha256(data).digest())
        sys.stdout.buffer.write(data)


def receive(folder):
    stream = sys.stdin.buffer
    (folder / "rootfs").mkdir()
    for name in FILES:
        size = int.from_bytes(stream.read(4), "big")
        expected = stream.read(32)
        if not 0 < size <= (65536 if name == "config.json" else 64 << 20):
            raise ValueError("invalid release size")
        data = stream.read(size)
        if len(data) != size or hashlib.sha256(data).digest() != expected:
            raise ValueError("incomplete release")
        target = folder / name
        target.write_bytes(data)
        target.chmod(0o644 if name == "config.json" else 0o755)
    folder.chmod(0o755)


def systemctl(*args):
    subprocess.run(["/usr/bin/systemctl", *args], check=True, timeout=40)


def switch(folder):
    tmp = BASE / ".new"
    tmp.unlink(missing_ok=True)
    tmp.symlink_to(folder)
    tmp.replace(CURRENT)
    systemctl("restart", "orbipin-sandbox.service")
    systemctl("restart", "orbipin.service")
    for _ in range(25):
        time.sleep(1)
        try:
            with urllib.request.urlopen("http://127.0.0.1:8787/api/v1/health", timeout=2) as r:
                if r.status == 200 and b'"ok":true' in r.read(1024):
                    return
        except OSError:
            continue
    raise RuntimeError("release did not start")


def install():
    os.umask(0o022)
    with (BASE / ".deploy.lock").open("w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        previous = CURRENT.resolve() if CURRENT.is_symlink() else None
        release = Path(tempfile.mkdtemp(prefix="api-", dir=RELEASES))
        try:
            receive(release)
        except Exception:
            shutil.rmtree(release)
            raise
        try:
            switch(release)
        except Exception:
            if previous and (previous / "orbipin").is_file():
                switch(previous)
            raise
        for old in RELEASES.glob("api-*"):
            if old not in (previous, release) and old.is_dir() and not old.is_symlink():
                shutil.rmtree(old)
        print("OrbiPin healthy")


if __name__ == "__main__":
    if sys.argv[1:] == ["install"] and os.geteuid() == 0:
        install()
    elif len(sys.argv) == 3 and sys.argv[1] == "send":
        send(Path(sys.argv[2]))
    else:
        raise SystemExit("usage: release.py send <release-dir> | ssh <deploy-host>")
