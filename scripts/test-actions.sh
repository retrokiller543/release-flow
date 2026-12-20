#!/usr/bin/env bash
# Run the composite actions' bash steps (check, release-pr, publish, changed) against temporary git
# repositories, with release-plz, gh and a logging git on PATH, and assert on their outputs, the
# stubs' logged commands and what ends up on the origin. Needs git, go, jq, python3 with PyYAML.
#
# usage: scripts/test-actions.sh [check|release-pr|publish|publish-package|changed]...   (default: all)
set -euo pipefail

HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(dirname "$HERE")
TEST_TMP=${RUNNER_TEMP:-$ROOT/.tmp}/test-actions
REAL_GIT=$(command -v git)
export REAL_GIT

rm -rf "$TEST_TMP"
mkdir -p "$TEST_TMP"
RF_BIN=$TEST_TMP/release-flow-bin
go build -C "$ROOT" -o "$RF_BIN" .
export RF_BIN RF_REAL=$RF_BIN

# shellcheck source=test-actions/lib.sh
source "$HERE/test-actions/lib.sh"

groups=("$@")
if [ ${#groups[@]} -eq 0 ]; then groups=(check release-pr publish publish-package changed); fi
# shellcheck source=test-actions/check.sh
source "$HERE/test-actions/check.sh"
# shellcheck source=test-actions/release-pr.sh
source "$HERE/test-actions/release-pr.sh"
# shellcheck source=test-actions/publish.sh
source "$HERE/test-actions/publish.sh"
# shellcheck source=test-actions/publish-package.sh
source "$HERE/test-actions/publish-package.sh"
# shellcheck source=test-actions/changed.sh
source "$HERE/test-actions/changed.sh"

start=$SECONDS
for group in "${groups[@]}"; do
  echo "== $group"
  "tests_${group//-/_}"
done

# shellcheck disable=SC2154
echo "$checks checks, $failures failed, $((SECONDS - start))s"
[ "$failures" -eq 0 ]
