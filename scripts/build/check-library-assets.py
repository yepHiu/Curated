"""Check byte provenance of standalone Web font/image assets and notices.

This catches accidental substitutions or omitted notices. It cannot establish
ownership of source art, review embedded code or approve a release.
"""
from hashlib import sha256
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def digest(path):
    return sha256(path.read_bytes()).digest()


def check(dist):
    fonts = ROOT / 'src/assets/fonts'
    packages = ROOT / 'node_modules/@fontsource-variable'
    notices = [fonts / 'HarmonyOS_Sans_SC_LICENSE.txt', ROOT / 'LICENSE',
               ROOT / 'src/assets/licenses/OpenCode_LICENSE.txt', ROOT / 'src/assets/licenses/ThirdParty_NOTICES.txt']
    families = {'HarmonyOS Sans SC': [fonts / f'HarmonyOS_Sans_SC_{weight}.ttf' for weight in ('Regular', 'Medium', 'Bold')]}
    for family in ('noto-sans', 'noto-sans-jp', 'outfit'):
        package = packages / family
        notices.append(package / 'LICENSE')
        families[family] = list((package / 'files').glob('*.woff2'))
    images = [ROOT / 'src/icon/curated-mark.png', ROOT / 'src/icon/curated-wordmark.png',
              ROOT / 'public/Curated-icon.png', ROOT / 'public/Curated-desktop-icon.png',
              ROOT / 'public/Curated-desktop-icon-macos.png']
    built = {file: digest(file) for file in dist.rglob('*') if file.is_file()}
    checksums = set(built.values())
    for source in [*notices, *families['HarmonyOS Sans SC']]:
        if digest(source) not in checksums:
            raise ValueError(f'Missing or changed {source.name}')
    known = {digest(source) for source in images}
    for name, files in families.items():
        originals = {digest(source) for source in files}
        if not originals.intersection(checksums):
            raise ValueError(f'Missing font family {name}')
        known.update(originals)
    media = {'.ttf', '.otf', '.woff2', '.woff', '.png', '.jpg', '.jpeg', '.webp', '.svg', '.gif', '.avif', '.mp4', '.webm'}
    assets = [path for path in built if path.suffix.lower() in media]
    for path in assets:
        if built[path] not in known:
            raise ValueError(f'Unreviewed Web asset {path.relative_to(dist)}')
    print(f'PASS: {len(assets)} standalone media files match local sources, {len(notices)} notices present')


if __name__ == '__main__':
    check(ROOT / 'dist')
