import unittest
import json
from pathlib import Path

from scripts.release.release_lib.components import artifact_name, component_plan


class ComponentTests(unittest.TestCase):
    def test_names(self):
        """Keep standalone naming stable and reject the retired installer."""
        self.assertEqual(artifact_name("desktop", "0.1.0", "macos", "arm64", "dmg"), "Curated-Desktop-0.1.0-macos-arm64.dmg")
        with self.assertRaises(ValueError):
            artifact_name("full", "1.6.0", "windows", "x64", "exe")
        self.assertEqual(artifact_name("server", "1.6.0", "linux", "arm64", "tar.gz"), "Curated-Server-1.6.0-linux-arm64.tar.gz")

    def test_rejects_mislabelled_artifacts(self):
        for values in [("desktop", "0.1.0-beta", "macos", "arm64", "dmg"),
                       ("desktop", "0.1.0", "windows", "universal", "exe"),
                       ("server", "1.6.0", "macos", "arm64", "dmg"),
                       ("desktop", "0.1.0", "windows", "x64", "dmg")]:
            with self.subTest(values=values), self.assertRaises(ValueError):
                artifact_name(*values)

    def test_only_standalone_plans_read_versions_without_allocating(self):
        """Both component previews work without any historical Full version file."""
        root = Path(__file__).resolve().parents[3]
        sources = list((root / "scripts/release/versions").glob("*.json"))
        sources.append(root / "backend/internal/version/server.json")
        before = {p: p.read_bytes() for p in sources}
        with self.assertRaises(ValueError):
            component_plan(root, "full", "windows", "x64", "exe")
        for component, source in (("desktop", root / "scripts/release/versions/desktop.json"), ("server", root / "backend/internal/version/server.json")):
            plan = component_plan(root, component, "windows", "x64", "exe")
            self.assertEqual(plan["status"], "planned")
            self.assertEqual(plan["variant"], "standalone")
            state = json.loads(before[source])["current"]
            self.assertEqual(plan["version"], ".".join(str(state[key]) for key in ("major", "minor", "patch")))
        self.assertEqual(before, {p: p.read_bytes() for p in sources})
