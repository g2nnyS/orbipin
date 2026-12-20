"""Exercise release safeguards without an Apple account or signing identity."""

import unittest
from unittest.mock import patch

import release


class AppStore:
    def __init__(self, selected=None, release_type="MANUAL"):
        self.selected = selected
        self.release_type = release_type
        self.mutations = []
        self.queries = {}

    def __call__(self, method, path, filters=None, data=None):
        if method == "GET":
            self.queries[path] = filters
            return {
                "apps": [{"id": "app"}],
                "apps/app/appStoreVersions": [{"id": "ios", "attributes": {"releaseType": self.release_type}}],
                "builds": [{"id": "tested"}],
                "appStoreVersions/ios/relationships/build": self.selected,
            }[path]
        self.mutations.append((method, path, data))
        if path == "reviewSubmissions":
            return {"id": "new-review"}


class ReleaseTests(unittest.TestCase):
    def test_requires_manual_main_dispatch_before_reading_secrets(self):
        for ref, event in [("refs/heads/main", "pull_request"), ("refs/heads/dev", "workflow_dispatch")]:
            env = {"GITHUB_ACTIONS": "true", "GITHUB_REF": ref, "GITHUB_EVENT_NAME": event}
            with patch.dict("os.environ", env, clear=True):
                with self.assertRaisesRegex(SystemExit, "manual dispatch"):
                    release.main("testflight")

    def test_rejects_ambiguous_identifiers_before_any_upload(self):
        release.validate("1.2.3", "123")
        for version, build in [("latest", "1"), ("1.2", "1\n"), ("1.0", "0"), ("2.1", "1*")]:
            with self.assertRaises(SystemExit):
                release.validate(version, build)

    def test_selects_only_the_requested_nonexpired_ios_build(self):
        api = AppStore()
        release.submit(api, "2.1", "42")
        self.assertEqual(api.queries["apps"], {"bundleId": "com.orbipin.app"})
        self.assertEqual(api.queries["apps/app/appStoreVersions"], {"platform": "IOS", "versionString": "2.1"})
        self.assertEqual(api.queries["builds"], {
            "app": "app", "version": "42", "processingState": "VALID", "expired": "false",
            "preReleaseVersion.version": "2.1", "preReleaseVersion.platform": "IOS",
        })
        self.assertEqual(api.mutations[0], ("PATCH", "appStoreVersions/ios/relationships/build",
                                           {"type": "builds", "id": "tested"}))
        self.assertEqual(api.mutations[2][2]["relationships"]["appStoreVersion"]["data"]["id"], "ios")
        self.assertEqual(api.mutations[2][2]["relationships"]["reviewSubmission"]["data"]["id"], "new-review")
        self.assertEqual(api.mutations[3][1], "reviewSubmissions/new-review")
        self.assertEqual(api.mutations[3][2]["attributes"], {"submitted": True})

    def test_rejects_different_build_or_automatic_publication(self):
        for api in [AppStore(selected={"id": "other"}), AppStore(release_type="AFTER_APPROVAL")]:
            with self.assertRaises(SystemExit):
                release.submit(api, "2.1", "42")
            self.assertEqual(api.mutations, [])

    def test_cannot_accidentally_submit_an_unrelated_draft(self):
        api = AppStore(selected={"id": "tested"})
        release.submit(api, "2.1", "42")
        self.assertEqual([path for _, path, _ in api.mutations], [
            "reviewSubmissions", "reviewSubmissionItems", "reviewSubmissions/new-review"
        ])


if __name__ == "__main__":
    unittest.main()
