"""Install the pinned development CLI under the ignored .workspace directory."""
import argparse
from pathlib import Path
from release_lib.opencode import ASSETS, stage_opencode

if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('target', choices=ASSETS)
    args = parser.parse_args()
    root = Path(__file__).resolve().parents[2]
    print(stage_opencode(root, root / '.workspace/opencode' / args.target, args.target))
