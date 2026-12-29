"""Installer integration checks on the disposable Windows runner; no app is launched."""
import argparse
import hashlib
import sqlite3
from contextlib import closing
import os
from pathlib import Path
import subprocess
import tempfile
import winreg
import json
import time
import urllib.request
from release_lib.windows_components import versions
from release_lib.components import artifact_name

ROOT = Path(__file__).resolve().parents[2]
KEY = r'Software\Microsoft\Windows\CurrentVersion\Uninstall\Curated.{}_is1'


def installed(component):
    try:
        with winreg.OpenKey(winreg.HKEY_CURRENT_USER, KEY.format(component.title())) as key:
            return (winreg.QueryValueEx(key, 'DisplayVersion')[0], Path(winreg.QueryValueEx(key, 'InstallLocation')[0]))
    except FileNotFoundError:
        return None


def server_login_command():
    """Read the Server login value on the disposable runner without creating a key."""
    try:
        with winreg.OpenKey(winreg.HKEY_CURRENT_USER, r'Software\Microsoft\Windows\CurrentVersion\Run') as key:
            return winreg.QueryValueEx(key, 'Curated')[0]
    except FileNotFoundError:
        return None


def run(file, *args, success=True):
    log = Path(tempfile.gettempdir()) / f'curated-smoke-{time.time_ns()}.log'
    result = subprocess.run([str(file), '/VERYSILENT', '/SUPPRESSMSGBOXES', '/SP-', '/NORESTART', '/NOLAUNCH=1', '/LOG=' + str(log), *args])
    if (result.returncode == 0) != success:
        if log.exists():
            print(log.read_text(encoding='utf-8-sig', errors='replace')[-12000:], flush=True)
        raise RuntimeError(f'{file.name}: unexpected exit {result.returncode}')


def main():
    """在隔离的 Windows Runner 上执行旧版升级、全新安装、降级拦截与卸载验证。"""
    parser = argparse.ArgumentParser()
    parser.add_argument('--component', required=True, choices=('server', 'desktop', 'both', 'full'))
    args = parser.parse_args()
    current = versions(ROOT)
    selected = ('server', 'desktop') if args.component in ('full', 'both') else (args.component,)
    for component in selected:
        if installed(component):
            raise RuntimeError('Smoke checks require a clean runner, refusing to alter an existing installation')
    check_login = 'server' in selected and args.component != 'full'
    if check_login and server_login_command() is not None:
        raise RuntimeError('Smoke checks require a clean Server login entry')
    packages = ROOT / 'release/windows-components'
    setup = lambda c: packages / artifact_name(c, current[c], 'windows', 'x64', 'exe')
    with tempfile.TemporaryDirectory(prefix='curated-installer-smoke-') as temporary:
        # Hosted Windows TEMP can contain RUNNER~1. Match the canonical directory
        # used by installer preflight, as the isolated installer fixtures do.
        base = Path(temporary).resolve()
        # Separate data marker proves program uninstall does not remove user data.
        data = base / 'library'
        data.mkdir()
        marker = data / 'keep.txt'
        marker.write_text('existing library')
        os.environ['CURATED_DATA_DIR'] = str(data)
        try:
            # Install the real previously published components first, then upgrade.
            baseline = json.loads((ROOT / 'scripts/release/upgrade-baseline.json').read_text())
            old_locations = {}
            baseline_versions = {}
            config = base / 'server.json'
            config.write_text(json.dumps({'httpAddr': '127.0.0.1:18881', 'databasePath': str(data / 'curated.db'),
                'cacheDir': str(data / 'cache'), 'logDir': str(data / 'logs'), 'libraryPaths': []}))
            for c in selected:
                artifact = next(
                    a for a in baseline['artifacts']
                    if a['component'] == c and a.get('platform', 'windows') == 'windows'
                )
                previous = base / artifact['fileName']
                urllib.request.urlretrieve(artifact['url'], previous)
                assert hashlib.sha256(previous.read_bytes()).hexdigest() == artifact['sha256']
                run(previous)
                old_locations[c] = installed(c)[1]
                baseline_versions[c] = artifact['version']
                assert installed(c)[0] == artifact['version']
            if 'server' in selected:
                prior = subprocess.Popen([str(old_locations['server'] / 'curated.exe'), '-mode', 'http', '-config', str(config)], cwd=old_locations['server'])
                try:
                    for attempt in range(60):
                        try:
                            with urllib.request.urlopen('http://127.0.0.1:18881/api/health', timeout=2) as response:
                                assert json.load(response)['version'] == baseline_versions['server']
                            break
                        except Exception:
                            if prior.poll() is not None or attempt == 59: raise
                            time.sleep(0.5)
                finally:
                    prior.terminate(); prior.wait(timeout=20)
                with closing(sqlite3.connect(data / 'curated.db')) as db:
                    db.execute('CREATE TABLE upgrade_smoke_marker (value TEXT NOT NULL)')
                    db.execute("INSERT INTO upgrade_smoke_marker VALUES ('original library')")
                    db.commit()
            running = []
            try:
                if 'server' in selected:
                    running.append(subprocess.Popen([str(old_locations['server'] / 'curated.exe'), '-mode', 'tray', '-autostart', '-config', str(config)], cwd=old_locations['server']))
                    for attempt in range(60):
                        try:
                            with urllib.request.urlopen('http://127.0.0.1:18881/api/health', timeout=2) as response:
                                assert json.load(response)['version'] == baseline_versions['server']
                            break
                        except Exception:
                            if running[0].poll() is not None or attempt == 59: raise
                            time.sleep(0.5)
                for target in (selected if args.component == 'both' else (args.component,)):
                    run(setup(target), '/LANG=chinesesimp', '/CLOSECURATED=1')
                for process in running:
                    assert process.wait(timeout=30) == 0, 'Old component did not exit gracefully'
            finally:
                for process in running:
                    if process.poll() is None:
                        process.terminate()
                        process.wait(timeout=20)
            for c in selected:
                assert installed(c) == (current[c], old_locations[c]), (c, installed(c))
            if 'server' in selected:
                with closing(sqlite3.connect(data / 'curated.db')) as db:
                    assert db.execute('SELECT value FROM upgrade_smoke_marker').fetchone() == ('original library',)
                    assert db.execute('PRAGMA integrity_check').fetchone() == ('ok',)
            for c in selected:
                run(installed(c)[1] / 'unins000.exe')
            if args.component == 'full':
                # Failure after Server succeeds must retain Server and report nonzero.
                desktop_key = KEY.format('desktop'.title())
                with winreg.CreateKey(winreg.HKEY_CURRENT_USER, desktop_key) as key:
                    winreg.SetValueEx(key, 'DisplayVersion', 0, winreg.REG_SZ, 'invalid')
                try:
                    run(setup('full'), success=False)
                    assert installed('server') is not None
                finally:
                    winreg.DeleteKey(winreg.HKEY_CURRENT_USER, desktop_key)
                run(setup('full'))  # retry composes the same Server identity
            else:
                for target in selected:
                    tasks = ['/TASKS=autostart'] if target == 'server' else []
                    run(setup(target), '/DIR=' + str(base / target), *tasks)
                if check_login:
                    server_exe = installed('server')[1] / 'curated.exe'
                    login = f'"{server_exe}" -mode tray -autostart'
                    assert server_login_command() == login
                    settings = data / 'config/library-config.cfg'
                    assert json.loads(settings.read_text(encoding='utf-8'))['launchAtLogin'] is True
            before = {c: installed(c) for c in selected}
            for c, info in before.items():
                assert info and info[0] == current[c], (c, info)
                from release_lib.windows_components import validate_payload
                validate_payload(info[1], c)
            # Start the real Server with a throwaway database and verify Desktop independence.
            server = None
            try:
                if 'server' in selected:
                    config = base / 'server.json'
                    config.write_text(json.dumps({'httpAddr': '127.0.0.1:18881', 'databasePath': str(data / 'curated.db'),
                        'cacheDir': str(data / 'cache'), 'logDir': str(data / 'logs'), 'libraryPaths': []}))
                    server = subprocess.Popen([str(before['server'][1] / 'curated.exe'), '-mode', 'http', '-config', str(config)], cwd=before['server'][1])
                    def health():
                        with urllib.request.urlopen('http://127.0.0.1:18881/api/health', timeout=2) as response:
                            return json.load(response)
                    for attempt in range(60):
                        try:
                            payload = health()
                            assert payload['version'] == current['server']
                            break
                        except Exception:
                            if server.poll() is not None or attempt == 59:
                                raise
                            time.sleep(0.5)
                    with urllib.request.urlopen('http://127.0.0.1:18881/', timeout=5) as response:
                        assert b'<html' in response.read().lower()
                    os.environ['CURATED_SMOKE_SERVER'] = 'http://127.0.0.1:18881'
                if 'desktop' in selected:
                    subprocess.run(['node', str(ROOT / 'scripts/release/desktop_smoke.cjs'), str(before['desktop'][1] / 'Curated Desktop.exe')], check=True, timeout=90)
                    subprocess.run(['node', str(ROOT / 'scripts/release/native_player_smoke.cjs'), str(before['desktop'][1] / 'Curated Desktop.exe')], check=True, timeout=150)
                if server is not None:
                    assert server.poll() is None, 'Desktop exit stopped independent Server'
                    assert health()['version'] == current['server']
                    with closing(sqlite3.connect(data / 'curated.db')) as db:
                        assert db.execute('SELECT value FROM upgrade_smoke_marker').fetchone() == ('original library',)
                        assert db.execute('PRAGMA integrity_check').fetchone() == ('ok',)
            finally:
                if server is not None:
                    server.terminate()
                    server.wait(timeout=20)
                os.environ.pop('CURATED_SMOKE_SERVER', None)
            if args.component == 'full':
                run(setup('full'))
                assert before == {c: installed(c) for c in selected}
            for c in selected:
                # Standalone upgrade/reinstall preserves the exact Full install location.
                run(setup(c))
                assert installed(c) == before[c]
                if check_login and c == 'server':
                    assert server_login_command() == login
                with winreg.OpenKey(winreg.HKEY_CURRENT_USER, KEY.format(c.title()), 0, winreg.KEY_SET_VALUE) as key:
                    winreg.SetValueEx(key, 'DisplayVersion', 0, winreg.REG_SZ, '99.0.0')
                run(setup(c), success=False)
                if args.component == 'full':
                    run(setup('full'))
                    assert installed(c)[0] == '99.0.0'
                with winreg.OpenKey(winreg.HKEY_CURRENT_USER, KEY.format(c.title()), 0, winreg.KEY_SET_VALUE) as key:
                    winreg.SetValueEx(key, 'DisplayVersion', 0, winreg.REG_SZ, current[c])
            for c in selected:
                location = installed(c)[1]
                run(location / 'unins000.exe')
                assert installed(c) is None
                if check_login and c == 'server':
                    assert server_login_command() is None
                assert marker.read_text() == 'existing library'
                for remaining in selected[selected.index(c)+1:]:
                    assert installed(remaining) is not None
        finally:
            for c in selected:
                info = installed(c)
                if info:
                    run(info[1] / 'unins000.exe')
    print('Independent install, reuse, downgrade, partial failure and uninstall checks passed')

if __name__ == '__main__':
    main()
