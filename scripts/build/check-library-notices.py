"""Inventory dependency notices for review. This does not grant permission to distribute."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess


ROOT = Path(__file__).resolve().parents[2]
TARGETS = {
    'default': ('', 'curated'),
    'disabled': ('no_scraper', 'curated'),
    'external': ('external_metadata', 'curated'),
    'adapter': ('', 'curated-metadata'),
}


def notices(folder):
    files = []
    for file in sorted(folder.iterdir()):
        if not file.name.upper().startswith(('LICENSE', 'LICENCE', 'COPYING', 'NOTICE', 'COPYRIGHT')):
            continue
        if file.is_file() and not file.is_symlink():
            files.append({'file': file.name, 'sha256': hashlib.sha256(file.read_bytes()).hexdigest()})
    return files


def go_modules():
    modules = {}
    template = '{{if and .Module (not .Module.Main)}}{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}{{end}}'
    for target, (tags, command) in TARGETS.items():
        output = subprocess.check_output(['go', 'list', '-deps', '-tags', tags, '-f', template, './cmd/' + command],
                                         cwd=ROOT / 'backend', text=True)
        for line in sorted(set(output.splitlines())):
            if not line:
                continue
            name, version, directory = line.split('|', 2)
            if not directory:
                raise RuntimeError(f'Module source unavailable for {name}')
            if line not in modules:
                modules[line] = dict(name=name, version=version, notices=notices(Path(directory)), targets=[])
            modules[line]['targets'].append(target)
    return [modules[key] for key in sorted(modules)]


def web_packages():
    groups = json.loads(subprocess.check_output(['pnpm', 'licenses', 'list', '--prod', '--json'], cwd=ROOT))
    rows = []
    for license_name, packages in groups.items():
        for package in packages:
            for path in package['paths']:
                folder = Path(path)
                manifest = json.loads((folder / 'package.json').read_text(encoding='utf-8'))
                rows.append(dict(name=manifest['name'], version=manifest['version'], declared=license_name,
                                 notices=notices(folder)))
    return sorted(rows, key=lambda row: (row['name'], row['version']))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--report', required=True, type=Path)
    args = parser.parse_args()
    modules, packages = go_modules(), web_packages()
    if not modules or not packages:
        raise RuntimeError('Missing dependency information')
    missing = [row['name'] + '@' + row['version'] for row in modules + packages if not row['notices']]
    report = dict(scope='Go modules by host build and installed pnpm production dependencies. Root notices only. Manual review required.',
                  platform=subprocess.check_output(['go', 'env', 'GOOS', 'GOARCH'], text=True).splitlines(),
                  project=notices(ROOT), go=modules, pnpm=packages, missingRootNotice=missing)
    args.report.parent.mkdir(parents=True, exist_ok=True)
    args.report.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(f'{len(modules)} Go modules, {len(packages)} pnpm installs, {len(missing)} without root notices')
    for name in missing:
        print('REVIEW', name)


if __name__ == '__main__':
    main()
