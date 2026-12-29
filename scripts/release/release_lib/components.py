"""Split release identities. Planning is read-only; legacy packagers stay isolated."""
from pathlib import Path
import re

from .versioning import format_version, read_version_state


COMPONENTS = ("desktop", "server")


def artifact_name(component: str, version: str, platform: str, arch: str, format: str) -> str:
    if component not in COMPONENTS or not re.fullmatch(r"(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)", version):
        raise ValueError("Expected a release component and numeric SemVer.")
    supported_formats = {"windows": ("exe", "zip"), "macos": ("dmg", "zip", "pkg"), "linux": ("tar.gz",)}
    if platform not in supported_formats or format not in supported_formats[platform]:
        raise ValueError("Unsupported platform / format combination.")
    if arch not in ("x64", "arm64") and not (platform == "macos" and arch == "universal"):
        raise ValueError("Unsupported platform / architecture combination.")
    if platform == "macos" and ((format in ("dmg", "zip")) != (component == "desktop")):
        raise ValueError("macOS Desktop uses DMG/ZIP; Server reserves PKG.")
    setup = "-Setup" if format in ("exe", "pkg") else ""
    return f"Curated-{component.title()}{setup}-{version}-{platform}-{arch}.{format}"


def component_plan(repo_root: Path, component: str, platform: str, arch: str, format: str) -> dict:
    """Preview an independent package without allocating a new version."""
    if component not in COMPONENTS:
        raise ValueError("Unknown component.")
    source = repo_root / ("backend/internal/version/server.json" if component == "server" else "scripts/release/versions/desktop.json")
    version = format_version(read_version_state(source)["current"])
    return {
        "schema": 1, "component": component, "variant": "standalone",
        "version": version, "platform": platform, "arch": arch, "format": format,
        "fileName": artifact_name(component, version, platform, arch, format),
        "tag": f"{component}-v{version}", "status": "planned",
    }
