"""Exercise the actual Actions shell fragment with a failing test producer."""
import gzip
import os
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


@unittest.skipUnless(shutil.which('bash') and sys.platform != 'win32', 'Ubuntu CI shell')
class DockerGateTests(unittest.TestCase):
    def step(self, marker):
        workflow = (ROOT / '.github/workflows/linux-server.yml').read_text()
        step = workflow.split(marker, 1)[1].split('\n      - ', 1)[0]
        return textwrap.dedent(step.split('run: |\n', 1)[1])

    def test_weekly_cache_is_per_arch_and_only_master_pushes_write(self):
        command = 'date() { echo 2026-51; }\n' + self.step('id: layers')
        for arch in ('amd64', 'arm64'):
            for event, ref in [('push', 'heads/master'), ('push', 'tags/release-20261221'),
                               ('pull_request', 'pull/1/merge'), ('workflow_dispatch', 'heads/master')]:
                with self.subTest(arch=arch, event=event, ref=ref), tempfile.TemporaryDirectory() as temp:
                    output = Path(temp) / 'output'
                    env = dict(os.environ, ARCH=arch, GITHUB_EVENT_NAME=event, GITHUB_REF='refs/' + ref,
                               GITHUB_OUTPUT=str(output), GITHUB_STEP_SUMMARY=str(Path(temp) / 'summary'))
                    subprocess.run(['bash', '-e', '-c', command], env=env, check=True)
                    scope = f'type=gha,scope=curated-linux-{arch}-2026-51'
                    expected = ['from=' + scope]
                    if event == 'push' and ref == 'heads/master':
                        expected.append('to=' + scope + ',mode=min,ignore-error=true')
                    self.assertEqual(output.read_text().splitlines(), expected)

    @unittest.skipUnless(shutil.which('sha256sum'), 'Linux checksum tool')
    def test_export_rejects_partial_stream_and_checksums_success(self):
        command = self.step('name: Export tested Docker image and checksums')
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / 'compose.yaml').write_text('test')
            (root / 'compose.intel.yaml').write_text('intel')
            env = dict(os.environ, OUT=temp, ARCH='amd64', VERSION='test', GITHUB_STEP_SUMMARY=str(root / 'summary'))
            for status in (7, 0):
                script = f'docker() {{ echo image; return {status}; }}\n' + command
                result = subprocess.run(['bash', '-eo', 'pipefail', '-c', script], env=env)
                self.assertEqual(result.returncode, status)
                self.assertEqual((root / 'DOCKER-SHA256SUMS.txt').exists(), status == 0)
            self.assertEqual(gzip.decompress((root / 'Curated-Docker-test-amd64.tar.gz').read_bytes()), b'image\n')
            self.assertIn('compose.intel.yaml', (root / 'DOCKER-SHA256SUMS.txt').read_text())
            subprocess.run(['sha256sum', '-c', 'DOCKER-SHA256SUMS.txt'], cwd=root, check=True)
