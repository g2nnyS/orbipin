"""Offline checks. Never fetch data or launch services from unit tests."""

import datetime as dt
import json
import tempfile
import unittest
from pathlib import Path

from board import dashboard
from collect import DAY, FIELDS, collect

MIDNIGHT = dt.datetime(2026, 12, 20, tzinfo=dt.timezone.utc)


def empty(until):
    data = {"as_of_utc": until.isoformat()}
    for path, fields in FIELDS.items():
        obj = data
        for key in path.split("."):
            obj = obj.setdefault(key, {})
        obj.update(dict.fromkeys(fields.split(), 0))
    data["window"].update(from_utc=(until - DAY).isoformat(), until_utc=until.isoformat())
    return data


def frame(board, title):
    (panel,) = [p for p in board["panels"] if p["title"].startswith(title)]
    (target,) = panel["targets"]
    assert target["scenarioId"] == "raw_frame"
    (doc,) = json.loads(target["rawFrameContent"])
    return {f["name"]: f["values"] for f in doc["fields"]}


class DashboardTests(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name)
        self.now = empty(MIDNIGHT + dt.timedelta(hours=7))

    def save(self, doc):
        path = self.root / (doc["window"]["from_utc"][:10] + ".json")
        path.write_text(json.dumps(doc))
        return path

    def test_privacy_boundary(self):
        self.now["accounts"]["unknown"] = "private-value"
        self.now["window"]["jobs"]["error"] = "private-value"
        report = collect(self.root, self.now)
        self.assertNotIn("private-value", json.dumps(report))
        self.now["accounts"]["signed_in"] = "private-value"
        with self.assertRaises(ValueError):
            collect(self.root, self.now)
        report["now"]["accounts.signed_in"] = True
        with self.assertRaises(ValueError):
            dashboard(report)

    def test_skip_is_neither_success_nor_failure(self):
        self.now["window"]["jobs"].update(done=0, failed=1, skipped=8)
        self.now["window"]["apns_attempts"].update(accepted=1, failed=3, skipped=8)
        board = dashboard(collect(self.root, self.now))
        self.assertEqual(frame(board, "首日激活")["激活率"], [None])
        self.assertEqual(frame(board, "任务成功率")["成功率"], [0])
        self.assertEqual(frame(board, "APNs 接受率")["接受率"], [0.25])
        self.assertEqual(frame(board, "队列现状")["待运行"], [0])
        self.assertFalse(board["editable"])

    def test_daily_gaps_and_cutoff(self):
        for days in (0, 2, 29, 30):
            doc = empty(MIDNIGHT - days * DAY)
            doc["window"]["first_card_accounts"] = days
            doc["window"]["jobs"]["failed"] = 1
            self.save(doc)
        board = dashboard(collect(self.root, self.now))
        f = frame(board, "首次登录与发布")
        self.assertEqual(len(f["Time"]), 30)
        self.assertEqual(f["首次发布卡片"], [29] + [None] * 26 + [2, None, 0])
        self.assertEqual(frame(board, "成功率与推送接受率")["任务成功率"][-2:], [None, 0])
        self.assertEqual(frame(board, "成功率与推送接受率")["APNs 接受率"], [None] * 30)

    def test_invalid_report_is_not_zero(self):
        path = self.save(empty(MIDNIGHT))
        path.write_text(json.dumps(empty(MIDNIGHT - DAY)))
        with self.assertRaises(ValueError):
            collect(self.root, self.now)
        path.unlink()
        path.symlink_to(Path(__file__))
        with self.assertRaises(ValueError):
            collect(self.root, self.now)
