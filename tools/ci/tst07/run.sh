#!/usr/bin/env bash
# TST-07 (A1053): run.sh <base-sha, or empty> <pack file> <pack file> ...   from the repository root.
# 1. Binds the packs to one tenant through the core's own resolver (main.go), from a throwaway module, so nothing is written into the tree.
# 2. On a pull request that leaves services/core alone: builds the core of the base and of this change and compares them byte for byte.
set -euo pipefail

base="$1"
shift
repo="$(pwd)"
work="$(mktemp -d)"
packs=()
for p in "$@"; do packs+=("$repo/$p"); done

cp tools/ci/tst07/main.go "$work/"
(cd "$work" && go mod init tst07 >/dev/null 2>&1 && go work init . "$repo/services/core" && go run . "${packs[@]}")

if [ -z "$base" ]; then
  echo "tst07: no base commit (a push to main), so there is no base binary to compare"
  exit 0
fi
if ! git diff --quiet "$base" HEAD -- services/core; then
  echo "tst07: this change edits services/core, so its binary is not compared with the base's"
  exit 0
fi
git worktree add -q --detach "$work/base" "$base"
(cd "$work/base/services/core" && GOWORK=off CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$work/base.bin" ./cmd/core)
(cd "$repo/services/core" && GOWORK=off CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$work/head.bin" ./cmd/core)
cmp "$work/base.bin" "$work/head.bin"
sha256sum "$work/base.bin" "$work/head.bin"
echo "tst07: the core binary of the base and of this change are byte-identical"
git worktree remove --force "$work/base"
