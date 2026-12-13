"""Check byte provenance of standalone Web font/image assets and notices.

This catches accidental substitutions or omitted notices. It cannot establish
ownership of source art, review embedded code or approve a release.
"""
import argparse
from hashlib import sha256
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def digest(path):
    return sha256(path.read_bytes()).digest()


def check(dist):
    fonts = ROOT / 'src/assets/fonts'
    packages = ROOT / 'node_modules/@fontsource-variable'
    notices = [fonts / 'HarmonyOS_Sans_SC_LICENSE.txt', ROOT / 'LICENSE',
               ROOT / 'src/assets/licenses/OpenCode_LICENSE.txt', ROOT / 'src/assets/licenses/ThirdParty_NOTICES.txt']
    license_files = {'HarmonyOS Sans SC': notices[0]}
    versions = {}
    families = {'HarmonyOS Sans SC': [fonts / f'HarmonyOS_Sans_SC_{weight}.ttf' for weight in ('Regular', 'Medium', 'Bold')]}
    for family in ('noto-sans', 'noto-sans-jp', 'outfit'):
        package = packages / family
        metadata = json.loads((package / 'package.json').read_text(encoding='utf-8'))
        if metadata['license'] != 'OFL-1.1':
            raise ValueError(f'Font license changed for {family}')
        versions[family] = metadata['version']
        license_files[family] = package / 'LICENSE'
        notices.append(license_files[family])
        families[family] = list((package / 'files').glob('*.woff2'))
    images = [ROOT / 'src/icon/curated-mark.png', ROOT / 'src/icon/curated-wordmark.png',
              ROOT / 'public/Curated-icon.png', ROOT / 'public/Curated-desktop-icon.png',
              ROOT / 'public/Curated-desktop-icon-macos.png']
    built = {file: digest(file) for file in dist.rglob('*') if file.is_file()}
    checksums = set(built.values())
    for source in [*notices, *families['HarmonyOS Sans SC']]:
        if digest(source) not in checksums:
            raise ValueError(f'Missing or changed {source.name}')
    known = {digest(source): (source, 'Curated') for source in images}
    for source in images:
        if digest(source) not in checksums:
            raise ValueError(f'Missing or changed brand asset {source.name}')
    for name, files in families.items():
        originals = {digest(source): (source, name) for source in sorted(files)}
        if not checksums.intersection(originals):
            raise ValueError(f'Missing font family {name}')
        known.update(originals)
    media = {'.ttf', '.otf', '.woff2', '.woff', '.png', '.jpg', '.jpeg', '.webp', '.svg', '.gif', '.avif', '.mp4', '.webm'}
    assets = [path for path in built if path.suffix.lower() in media]
    # Explicit inline media bypasses the standalone digest comparison. A hit
    # needs review even if it comes from an upstream library.
    inline = re.compile(rb'data:(?:image|font|audio|video)/[a-z0-9.+-]+[;,]', re.I)
    for path in built:
        if path.suffix.lower() in {'.html', '.js', '.mjs', '.css'} and inline.search(path.read_bytes()):
            raise ValueError(f'Unreviewed inline Web media in {path.relative_to(dist)}')
    inventory = []
    for path in sorted(assets):
        if built[path] not in known:
            raise ValueError(f'Unreviewed Web asset {path.relative_to(dist)}')
        source, family = known[built[path]]
        entry = dict(file=path.relative_to(dist).as_posix(), sha256=built[path].hex(),
                     source=source.relative_to(ROOT).as_posix(), family=family)
        if family in license_files:
            entry['licenseFile'] = license_files[family].relative_to(ROOT).as_posix()
            entry['license'] = 'OFL-1.1' if family in versions else 'HarmonyOS Sans Fonts License Agreement'
            if family in versions:
                entry['version'] = versions[family]
        else:
            entry['review'] = 'Brand ownership and redistribution permission pending'
        inventory.append(entry)
    print(f'PASS: {len(assets)} standalone media files match local sources, {len(notices)} notices present')

    outputs = {}
    for path, sha in built.items():
        outputs.setdefault(sha, []).append(path.relative_to(dist).as_posix())
    return dict(scope='Standalone Web media and notices only. No release approval.', assets=inventory,
                notices=[dict(source=file.relative_to(ROOT).as_posix(), sha256=digest(file).hex(),
                              files=sorted(outputs[digest(file)])) for file in notices])


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--report', type=Path, help='Write a JSON inventory outside the Web distribution')
    args = parser.parse_args()
    result = check(ROOT / 'dist')
    if args.report:
        args.report.parent.mkdir(parents=True, exist_ok=True)
        args.report.write_text(json.dumps(result, indent=2) + '\n', encoding='utf-8')
