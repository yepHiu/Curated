"""Exercise the actual Actions shell fragment with a failing test producer."""
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import textwrap
import unittest


ROOT = Path(__file__).resolve().parents[3]


@unittest.skipUnless(shutil.which('bash') and sys.platform != 'win32', 'Ubuntu CI shell')
class GoGateTests(unittest.TestCase):
    def test_test_failure_reaches_runner_and_diagnostics(self):
        workflow = (ROOT / '.github/workflows/ci.yml').read_text()
        step = workflow.split('id: go-tests', 1)[1].split('\n      - name:', 1)[0]
        command = textwrap.dedent(step.split('run: |\n', 1)[1])
        with tempfile.TemporaryDirectory() as temp:
            # Run with the runner's implicit bash -e, without assuming pipefail.
            result = subprocess.run(['bash', '-e', '-c', '''
                RUNNER_TEMP=$1
                go() { echo '--- FAIL: TestSentinel (0.00s)' >&2; return 1; }
            ''' + command, 'ci', temp], capture_output=True, text=True)
            self.assertEqual(result.returncode, 1, result.stderr)
            log = Path(temp) / 'go-tests.log'
            self.assertIn('TestSentinel', log.read_text())
            report = subprocess.check_output([sys.executable, ROOT / 'scripts/build/report-test-failure.py', log], text=True)
            self.assertIn('::error', report)
            self.assertIn('TestSentinel', report)
