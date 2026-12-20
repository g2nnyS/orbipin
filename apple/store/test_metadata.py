"""Offline checks for candidate storefront text and review instructions."""

import json
import re
import unittest
from pathlib import Path

STORE = Path(__file__).resolve().parent
SHARED = STORE.parent / "OrbiPinShared"
RESOURCES = SHARED / "Resources"
LOCALES = {"en-US": "en", "zh-Hans": "zh-Hans"}


def strings(locale, table):
    source = (RESOURCES / f"{locale}.lproj" / f"{table}.strings").read_text(encoding="utf-8")
    return dict(re.findall(r'^"([^"]+)"\s*=\s*"([^"]*)";', source, re.MULTILINE))


class StoreDraftTests(unittest.TestCase):
    def test_localized_fields(self):
        examples = json.loads((RESOURCES / "StarterCards.json").read_text(encoding="utf-8"))
        for locale, resources in LOCALES.items():
            with self.subTest(locale=locale):
                draft = json.loads((STORE / locale / "metadata.json").read_text(encoding="utf-8"))
                self.assertEqual(draft["name"], "OrbiPin")
                for field, limit in (("name", 30), ("subtitle", 30),
                                     ("promotionalText", 170), ("description", 4000)):
                    value = draft[field]
                    self.assertTrue(value and value == value.strip(), field)
                    self.assertLessEqual(len(value), limit, field)
                    self.assertNotRegex(value, r"<[^>]+>|\b(?:TODO|TBD)\b")
                self.assertEqual(draft["supportURL"], "https://orbipin.oines.dev/support")
                self.assertEqual(draft["privacyPolicyURL"], "https://orbipin.oines.dev/privacy")
                terms = draft["keywords"].split(",")
                self.assertLessEqual(len(draft["keywords"].encode("utf-8")), 100)
                self.assertEqual(len(set(k.casefold() for k in terms)), len(terms))
                for term in terms:
                    self.assertEqual(term, term.strip())
                    self.assertGreater(len(term), 2)
                    self.assertNotIn("orbipin", term.casefold())
                starters = strings(resources, "Starters")
                controls = strings(resources, "Localizable")
                for label in (starters["browse"], starters["title"], controls["agents.add"],
                              strings(resources, "Automations")["list.title"]):
                    self.assertIn(label, draft["description"])
                self.assertNotRegex(draft["description"], r"Removed [Cc]ards|已移除卡片|设置 → 自动化")
                cards = examples[resources.split("-")[0]]
                self.assertEqual(len(cards), 3)
                for item in cards:
                    self.assertIn(item["surface"]["cardTitle"], draft["description"])

    def test_review_instructions(self):
        notes = (STORE / "review-notes.txt").read_text(encoding="utf-8")
        self.assertLessEqual(len(notes.encode("utf-8")), 4000)
        self.assertNotRegex(notes, r"https?://\S+/s/|Bearer\s+\S+|\b(?:TODO|TBD)\b")
        labels = strings("en", "Starters")
        for key in ("browse", "title", "add", "start"):
            self.assertIn(labels[key], notes)
        controls = strings("en", "Localizable")
        for key in ("device.settings", "manage.agents", "agents.add", "agents.generate",
                    "agents.revoke", "create.prepare", "account.delete"):
            self.assertIn(controls[key], notes)
        programs = strings("en", "Automations")
        for key in ("list.title", "history.title", "enabled", "delete"):
            self.assertIn(programs[key], notes)
        self.assertNotRegex(notes, r"Settings → Automations|version history|rollback|Removed [Cc]ards")

    def test_offline_entry_points(self):
        for view in ("AccountView", "ProgramLibrary"):
            with self.subTest(view=view):
                source = (SHARED / "Sources" / f"{view}.swift").read_text(encoding="utf-8")
                self.assertIn("StarterGallery(", source)
                if view == "AccountView":
                    self.assertIn("StarterGallery(session: nil", source)


if __name__ == "__main__":
    unittest.main()
