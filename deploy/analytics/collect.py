"""Run over SSH. Only bounded numeric aggregates and UTC boundaries leave the host."""

import datetime as dt
import json
import subprocess
import sys
from pathlib import Path

FIELDS = {
    "accounts": "signed_in issued_agent authenticated_agent authenticated_agent_and_card active_card device_request_24h",
    "activation": "observed_for_24h first_card_within_24h",
    "queue": "jobs_due oldest_job_due_seconds expired_leases pushes_due",
    "window": "new_accounts first_card_accounts successful_job_accounts successful_action_accounts live_activity_registered_accounts",
    "window.jobs": "done failed skipped",
    "window.apns_attempts": "accepted failed skipped",
}
DAY = dt.timedelta(days=1)


def utc(value):
    instant = dt.datetime.fromisoformat(value.replace("Z", "+00:00"))
    if instant.utcoffset() != dt.timedelta(0):
        raise ValueError("expected UTC")
    return instant


def numbers(report):
    row = {}
    for path, fields in FIELDS.items():
        section = report
        for key in path.split("."):
            section = section[key]
        for key in fields.split():
            n = section[key]
            if type(n) is not int or not 0 <= n < 2**53:
                raise ValueError("expected a count")
            row[path + "." + key] = n
    return row


def collect(directory, latest):
    now = utc(latest["as_of_utc"])
    if utc(latest["window"]["until_utc"]) != now or utc(latest["window"]["from_utc"]) != now - DAY:
        raise ValueError("expected a rolling day")
    history = []
    for age in range(30, 0, -1):
        day = now.replace(hour=0, minute=0, second=0, microsecond=0) - age * DAY
        path = directory / (day.date().isoformat() + ".json")
        if not path.exists():
            continue
        if path.is_symlink() or not path.is_file() or path.stat().st_size > 65536:
            raise ValueError("invalid daily report")
        doc = json.loads(path.read_bytes())
        if utc(doc["window"]["from_utc"]) != day or utc(doc["window"]["until_utc"]) != day + DAY:
            raise ValueError("unexpected reporting window")
        history.append([day.date().isoformat(), numbers(doc)])
    return {"as_of": now.isoformat(), "now": numbers(latest), "days": history}


if __name__ == "__main__":
    try:
        result = subprocess.run(
            ["/usr/sbin/runuser", "-u", "orbipin", "--", "/usr/local/bin/orbipin-stats"],
            check=True,
            timeout=55,
            capture_output=True,
        )
        print(json.dumps(collect(Path("/var/lib/orbipin-stats"), json.loads(result.stdout))))
    except (ValueError, KeyError, TypeError, AttributeError, OSError, subprocess.SubprocessError):
        sys.exit("无法读取 OrbiPin 汇总。请检查统计命令、日报格式和权限。")
