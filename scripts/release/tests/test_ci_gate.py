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


@unittest.skipUnless(shutil.which('bash') and shutil.which('sha256sum') and sys.platform != 'win32', 'Ubuntu CI shell')
class PreviousServerTests(unittest.TestCase):
    def test_only_verified_baseline_can_skip_checkout_and_compilation(self):
        import os
        workflow = (ROOT / '.github/workflows/linux-server.yml').read_text()
        step = workflow.split('id: previous\n', 1)[1].split('\n      - uses:', 1)[0]
        check = textwrap.dedent(step.split('run: |\n', 1)[1])
        commit = 'a' * 40
        check = check.replace('${{ steps.baseline.outputs.commit }}', commit)
        metadata = ['GOOS=linux', 'GOARCH=amd64', 'CGO_ENABLED=0', '-tags=release,headless',
                    'vcs.revision=' + commit, 'vcs.modified=false']
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            fixture = root / 'baseline'
            go = root / 'go'
            go.write_text('#!/bin/sh\ncat "$RUNNER_TEMP/info"\n')
            go.chmod(0o755)
            env = dict(os.environ, RUNNER_TEMP=temp, PATH=temp + ':' + os.environ['PATH'],
                       GITHUB_OUTPUT=str(root / 'output'), GITHUB_STEP_SUMMARY=str(root / 'summary'))
            for case in ('miss', 'valid', 'damaged', 'wrong-commit', 'wrong-arch', 'dirty'):
                with self.subTest(case=case):
                    fixture.mkdir(exist_ok=True)
                    binary = fixture / 'previous'
                    binary.write_bytes(b'fixture')
                    binary.chmod(0o755)
                    (fixture / 'previous.sha256').write_bytes(subprocess.check_output(['sha256sum', 'previous'], cwd=fixture))
                    info = '\tpath\tcurated-backend/cmd/curated\n' + ''.join('\tbuild\t' + v + '\n' for v in metadata)
                    if case == 'damaged':
                        binary.write_bytes(b'damaged')
                    if case == 'wrong-commit':
                        info = info.replace(commit, 'b' * 40)
                    if case == 'wrong-arch':
                        info = info.replace('amd64', 'arm64')
                    if case == 'dirty':
                        info = info.replace('modified=false', 'modified=true')
                    (root / 'info').write_text(info)
                    hit = '' if case == 'miss' else 'true'
                    command = check.replace('${{ steps.previous-cache.outputs.cache-hit }}', hit)
                    subprocess.run(['bash', '-e', '-c', command], cwd=ROOT, env=env, check=True)
                    self.assertEqual((root / 'output').read_text().splitlines()[-1],
                                     'reuse=true' if case == 'valid' else 'reuse=false')
                    self.assertEqual(fixture.exists(), case == 'valid')
