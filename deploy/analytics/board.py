"""Grafana dashboard model using built-in panels and explicit, non-generated frames."""

import datetime as dt
import json

from collect import DAY, FIELDS, utc

UID = "orbipin-overview"
SOURCE = {"type": "grafana-testdata-datasource", "uid": "orbipin-aggregate"}
GREEN, BLUE, AMBER, RED = "#38CA92", "#66A3FF", "#F4B35E", "#FC7780"


def metrics(raw):
    # Reassert the allowlist locally. Never treat remote strings as dashboard
    # configuration, panel titles, URLs, SQL or Grafana template variables.
    result = {}
    for path, names in FIELDS.items():
        for field in names.split():
            n = raw[path + "." + field]
            if type(n) is not int or not 0 <= n < 2**53:
                raise ValueError("invalid aggregate")
            name = path.split(".")[-1] + "." + field
            result[name] = n

    def ratio(part, total):
        if part > total:
            raise ValueError("inconsistent counts")
        return part / total if total else None

    result["activation.ratio"] = ratio(
        result["activation.first_card_within_24h"], result["activation.observed_for_24h"]
    )
    result["jobs.ratio"] = ratio(result["jobs.done"], result["jobs.done"] + result["jobs.failed"])
    result["apns_attempts.ratio"] = ratio(
        result["apns_attempts.accepted"], result["apns_attempts.accepted"] + result["apns_attempts.failed"]
    )
    return result


def frame(values):
    fields = [
        {"name": k, "config": {}, "values": v, "type": "time" if k == "Time" else "number"}
        for k, v in values.items()
    ]
    return {
        "refId": "A",
        "datasource": SOURCE,
        "scenarioId": "raw_frame",
        "rawFrameContent": json.dumps(
            [{"fields": fields, "length": len(fields[0]["values"])}], ensure_ascii=False, allow_nan=False
        ),
    }


def dashboard(report):
    now, current = utc(report["as_of"]), metrics(report["now"])
    today = now.replace(hour=0, minute=0, second=0, microsecond=0)
    history = {}
    for date, row in report["days"]:
        day = dt.datetime.combine(dt.date.fromisoformat(date), dt.time(), tzinfo=dt.timezone.utc)
        if day in history or not today - 30 * DAY <= day < today:
            raise ValueError("invalid date")
        history[day] = metrics(row)
    # A missed collection must leave a gap. Keep single-day samples visible.
    days = [today - i * DAY for i in range(30, 0, -1)]
    panels = []
    board = {
        "uid": UID,
        "title": "OrbiPin · 产品概览",
        "schemaVersion": 41,
        "editable": False,
        "timezone": "utc",
        "timepicker": {"hidden": True},
        "refresh": "",
        "time": {"from": days[0].isoformat(), "to": today.isoformat()},
        "panels": panels,
    }

    def panel(kind, title, pos, **extra):
        panels.append(
            {
                "id": len(panels) + 1,
                "type": kind,
                "title": title,
                "gridPos": dict(zip(("x", "y", "w", "h"), pos)),
                **extra,
            }
        )

    def row(title, y):
        panel("row", title, (0, y, 24, 1), collapsed=False, panels=[])

    def show(kind, title, pos, measures, description="", unit="locale", maximum=None):
        values = {}
        trend = kind == "timeseries"
        if trend:
            values["Time"] = [int((day + DAY / 2).timestamp() * 1000) for day in days]
        overrides = []
        for label, name, color in measures:
            values[label] = [history.get(day, {}).get(name) for day in days] if trend else [current[name]]
            overrides.append(
                {
                    "matcher": {"id": "byName", "options": label},
                    "properties": [{"id": "color", "value": {"mode": "fixed", "fixedColor": color}}],
                }
            )
        defaults = {
            "unit": unit,
            "noValue": "无样本",
            "min": 0,
            "decimals": 2 if unit == "percentunit" else 0,
        }
        if maximum is not None:
            defaults["max"] = maximum
        if trend:
            defaults["custom"] = {
                "drawStyle": "line",
                "lineWidth": 2,
                "showPoints": "always",
                "pointSize": 5,
                "spanNulls": False,
                "fillOpacity": 7,
                "axisSoftMin": 0,
            }
            opts = {
                "legend": {"displayMode": "list", "placement": "bottom", "showLegend": True},
                "tooltip": {"mode": "multi"},
            }
        else:
            opts = {
                "reduceOptions": {"values": False, "calcs": ["last"], "fields": ""},
                "orientation": "horizontal",
            }
            if kind == "stat":
                opts.update(
                    graphMode="none",
                    wideLayout=False,
                    orientation="vertical",
                    textMode="value" if len(measures) == 1 else "value_and_name",
                    justifyMode="center",
                    colorMode="value",
                )
                if len(measures) > 1:
                    opts["text"] = {"titleSize": 15, "valueSize": 32}
            else:
                opts.update(
                    text={"titleSize": 15, "valueSize": 27},
                    displayMode="basic",
                    showUnfilled=True,
                    namePlacement="left",
                    valueMode="color",
                )
        panel(
            kind,
            title,
            pos,
            description=description,
            datasource=SOURCE,
            targets=[frame(values)],
            fieldConfig={"defaults": defaults, "overrides": overrides},
            options=opts,
        )

    row("OrbiPin   ·   " + now.strftime("%Y-%m-%d   %H:%M UTC") + "   ·   账号与服务概览", 0)
    eligible, created = current["activation.observed_for_24h"], current["activation.first_card_within_24h"]
    show(
        "stat",
        f"首日激活   ·   {created} / {eligible}" if eligible else "首日激活",
        (0, 1, 6, 4),
        [("激活率", "activation.ratio", GREEN)],
        "累计首次登录满 24 小时的账号中，在首日发布过卡片的比例。",
        "percentunit",
    )
    show(
        "stat",
        "当前有活跃卡片的账号",
        (6, 1, 6, 4),
        [("账号", "accounts.active_card", BLUE)],
        "有未过期、未暂停、未移除的活跃展示记录，不能据此推断用户浏览次数。",
    )
    show(
        "stat",
        "任务成功率 · 24h",
        (12, 1, 6, 4),
        [("成功率", "jobs.ratio", GREEN)],
        "完成数 ÷（完成数 + 失败数），重试后成功只算一次。",
        "percentunit",
    )
    show(
        "stat",
        "APNs 接受率 · 24h",
        (18, 1, 6, 4),
        [("接受率", "apns_attempts.ratio", BLUE)],
        "Apple 接受的推送请求占所有已发送请求的比例。每次重试单独计数，设备送达需在 Apple 后台确认。",
        "percentunit",
    )

    show(
        "bargauge",
        "接入进度   ·   累计账号",
        (0, 5, 12, 7),
        [
            ("Apple 登录", "accounts.signed_in", BLUE),
            ("签发接入指令", "accounts.issued_agent", BLUE),
            ("已用接入指令", "accounts.authenticated_agent", GREEN),
            ("接入且有卡片", "accounts.authenticated_agent_and_card", GREEN),
        ],
        "每阶段按账号去重。读取私密链接可能来自预取。最后一项同时满足接入指令已使用和发布过卡片，未限定顺序。",
        maximum=max(1, current["accounts.signed_in"]),
    )
    show(
        "bargauge",
        "功能使用   ·   近 24 小时账号",
        (12, 5, 12, 7),
        [
            ("设备发起请求", "accounts.device_request_24h", BLUE),
            ("任务执行成功", "window.successful_job_accounts", GREEN),
            ("按钮任务完成", "window.successful_action_accounts", GREEN),
            ("登记实时活动", "window.live_activity_registered_accounts", BLUE),
        ],
        "各项按账号去重，包含后台请求，不能推断日活或实际曝光。",
        maximum=max(1, current["accounts.signed_in"]),
    )

    show(
        "stat",
        "任务结果 · 24h",
        (0, 12, 8, 4),
        [("完成", "jobs.done", GREEN), ("失败", "jobs.failed", RED), ("跳过", "jobs.skipped", AMBER)],
    )
    show(
        "stat",
        "推送请求 · 24h",
        (8, 12, 8, 4),
        [
            ("接受", "apns_attempts.accepted", GREEN),
            ("失败", "apns_attempts.failed", RED),
            ("跳过", "apns_attempts.skipped", AMBER),
        ],
    )
    show(
        "stat",
        "队列现状",
        (16, 12, 8, 4),
        [
            ("待运行", "queue.jobs_due", BLUE),
            ("执行超时", "queue.expired_leases", RED),
            ("待推送", "queue.pushes_due", AMBER),
        ],
        "当前已到期的任务、执行超时的任务和已到期的推送请求。",
    )
    show("stat", "首次登录 · 24h", (0, 16, 8, 4), [("账号", "window.new_accounts", BLUE)])
    show("stat", "首次发布卡片 · 24h", (8, 16, 8, 4), [("账号", "window.first_card_accounts", GREEN)])
    show(
        "stat",
        "最久等待时间",
        (16, 16, 8, 4),
        [("等待秒数", "queue.oldest_job_due_seconds", AMBER)],
        unit="s",
    )
    row(f"过去 30 个完整 UTC 日   ·   已收集 {len(history)} 天", 20)
    show(
        "timeseries",
        "首次登录与发布   ·   账号",
        (0, 21, 12, 8),
        [("首次登录", "window.new_accounts", BLUE), ("首次发布卡片", "window.first_card_accounts", GREEN)],
    )
    show(
        "timeseries",
        "功能使用   ·   账号",
        (12, 21, 12, 8),
        [
            ("任务完成", "window.successful_job_accounts", BLUE),
            ("按钮任务完成", "window.successful_action_accounts", GREEN),
            ("登记实时活动", "window.live_activity_registered_accounts", AMBER),
        ],
    )
    show(
        "timeseries",
        "成功率与推送接受率",
        (0, 29, 12, 8),
        [("任务成功率", "jobs.ratio", GREEN), ("APNs 接受率", "apns_attempts.ratio", BLUE)],
        "分母为零时不绘制百分比。",
        unit="percentunit",
        maximum=1,
    )
    show(
        "timeseries",
        "失败次数",
        (12, 29, 12, 8),
        [("任务失败", "jobs.failed", RED), ("推送请求失败", "apns_attempts.failed", AMBER)],
    )
    return board
