import datetime
import json
from pathlib import Path
import tempfile
import unittest

import daily


class StatsTest(unittest.TestCase):
    def test_utc_retention_permissions_and_retry(self):
        with tempfile.TemporaryDirectory() as tmp:
            directory = Path(tmp)
            untouched = directory / "other.json"
            untouched.touch()
            day = datetime.date(2026, 7, 1)
            for _ in range(33):
                until = day + datetime.timedelta(days=1)
                window = {"from_utc": f"{day}T00:00:00Z", "until_utc": f"{until}T00:00:00Z"}
                daily.save(directory, json.dumps({"window": window}).encode())
                day = until
            reports = sorted(directory.glob("????-??-??.json"))
            self.assertEqual(len(reports), 30)
            self.assertEqual(reports[0].name, "2026-07-04.json")
            self.assertTrue(untouched.exists())
            last = reports[-1]
            previous = last.read_bytes()
            with self.assertRaises(ValueError):
                daily.save(directory, b"partial")
            self.assertEqual(last.read_bytes(), previous)
            daily.save(directory, previous)
            self.assertEqual(last.stat().st_mode & 0o777, 0o600)
            self.assertEqual(len(list(directory.iterdir())), 31)
