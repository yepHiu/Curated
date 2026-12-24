import csv
from pathlib import Path
import tempfile
import unittest

from scripts.prd.render_requirements_html import FIELD_NAMES, main, render_html


def write_fixture_csv(path: Path, rows: list[dict[str, str]]) -> None:
    with path.open("w", encoding="utf-8", newline="") as handle:
        writer = csv.DictWriter(handle, fieldnames=FIELD_NAMES)
        writer.writeheader()
        for row in rows:
            writer.writerow(row)


class RenderRequirementsHtmlTests(unittest.TestCase):
    def test_escapes_script_closing_tags_and_html_payload(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            csv_path = Path(tmp) / "requirements.csv"
            write_fixture_csv(
                csv_path,
                [
                    {
                        "id": "REQ-0001",
                        "title": "Test </script><img src=x onerror=alert(1)>",
                        "type": "feature",
                        "area": "demo",
                        "priority": "P1",
                        "status": "in_progress",
                        "progress": "50",
                        "source": "test",
                        "problem": "Problem text",
                        "proposal": "Proposal text",
                        "acceptance_criteria": "One; Two",
                        "dependencies": "",
                        "owner": "maintainer",
                        "target_version": "next",
                        "implementation_refs": "src/example.ts",
                        "test_refs": "pnpm test",
                        "detail_doc": "docs/prd/README.md",
                        "updated_at": "2026-12-24",
                        "notes": "safe",
                    }
                ],
            )
            html = render_html(csv_path)
            self.assertNotIn("</script><img", html)
            self.assertIn("<\\/script><img", html)
            self.assertIn('"progress":50', html)

    def test_check_flag_detects_in_sync_and_stale_output(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            csv_path = Path(tmp) / "requirements.csv"
            out_path = Path(tmp) / "requirements.html"
            write_fixture_csv(
                csv_path,
                [
                    {
                        "id": "REQ-0001",
                        "title": "Initial title",
                        "type": "ops",
                        "area": "process",
                        "priority": "P1",
                        "status": "verified",
                        "progress": "100",
                        "updated_at": "2026-12-24",
                    }
                ],
            )
            self.assertEqual(main(["--input", str(csv_path), "--output", str(out_path)]), 0)
            self.assertEqual(main(["--input", str(csv_path), "--output", str(out_path), "--check"]), 0)

            write_fixture_csv(
                csv_path,
                [
                    {
                        "id": "REQ-0001",
                        "title": "Updated title",
                        "type": "ops",
                        "area": "process",
                        "priority": "P1",
                        "status": "verified",
                        "progress": "100",
                        "updated_at": "2026-12-25",
                    }
                ],
            )
            self.assertEqual(main(["--input", str(csv_path), "--output", str(out_path), "--check"]), 1)

    def test_repository_csv_renders_cleanly(self) -> None:
        repo_csv = Path(__file__).resolve().parents[3] / "docs" / "prd" / "requirements.csv"
        html = render_html(repo_csv)
        self.assertIn("REQ-0001", html)
        self.assertIn("REQ-0080", html)


if __name__ == "__main__":
    unittest.main()
