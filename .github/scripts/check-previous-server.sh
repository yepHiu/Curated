#!/usr/bin/env bash
# Check the restored fixture before using it to create the upgrade database.
set -euo pipefail
cd "$1"
[[ -f previous && -x previous && ! -L previous ]] || exit 1
actual=$(sha256sum previous)
test "$actual" = "$(cat previous.sha256)"
info=$(go version -m previous)
grep -Fxq $'\tpath\tcurated-backend/cmd/curated' <<< "$info"
for setting in GOOS=linux GOARCH=amd64 CGO_ENABLED=0 -tags=release,headless "vcs.revision=$2" vcs.modified=false; do
  grep -Fxq $'\tbuild\t'"$setting" <<< "$info"
done
