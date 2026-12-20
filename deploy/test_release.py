import unittest

import release


class ReleaseReadinessTest(unittest.TestCase):
    def test_ready_accepts_healthy_and_queue_only_backlog(self):
        self.assertTrue(release.ready(200, b'{"ok":true,"failed":[]}'))
        self.assertTrue(release.ready(503, b'{"ok":false,"failed":["queue"]}'))

    def test_ready_rejects_broken_dependencies(self):
        self.assertFalse(release.ready(503, b'{"ok":false,"failed":["sandbox"]}'))
        self.assertFalse(release.ready(503, b'{"ok":false,"failed":["database"]}'))
        self.assertFalse(release.ready(503, b'{"ok":false,"failed":["scheduler"]}'))
        self.assertFalse(release.ready(503, b'{"ok":false,"failed":["queue","sandbox"]}'))
        self.assertFalse(release.ready(500, b'not-json'))


if __name__ == "__main__":
    unittest.main()
