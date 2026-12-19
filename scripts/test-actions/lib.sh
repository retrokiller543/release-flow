# shellcheck shell=bash disable=SC2154
# Helpers for scripts/test-actions.sh: temp repositories with a bare origin, the stubbed tools, a
# runner for an action's steps, and assertions. Sourced, not run.

GH_TOKEN_VALUE=tok-gh-31337
CRATES_TOKEN_VALUE=tok-crates-27182
checks=0
failures=0

fail() {
  failures=$((failures + 1))
  echo "  FAIL [$scenario_name] $*" >&2
}

pass() { checks=$((checks + 1)); }

# eq <what> <expected> <actual>
eq() {
  if [ "$2" = "$3" ]; then pass; else fail "$1: expected '$2', got '$3'"; fi
}

# matches <what> <regex> <text>: the text has a line matching the regex.
matches() {
  if grep -Eq -- "$2" <<< "$3"; then pass; else fail "$1: no line matches '$2' in:"$'\n'"$3"; fi
}

# lacks <what> <regex> <text>
lacks() {
  if grep -Eq -- "$2" <<< "$3"; then fail "$1: a line matches '$2' in:"$'\n'"$3"; else pass; fi
}

# scenario <name>: a fresh directory $T, a bare origin and a seed repository to build history in.
# Everything git does here is isolated from the machine's configuration.
scenario() {
  scenario_name=$1
  T=$TEST_TMP/${1//[^A-Za-z0-9_-]/_}
  rm -rf "$T"
  mkdir -p "$T/runner" "$T/gh"
  export RUNNER_TEMP=$T/runner GH_STATE=$T/gh
  export GIT_CONFIG_GLOBAL=$T/gitconfig GIT_CONFIG_NOSYSTEM=1
  export GIT_AUTHOR_DATE="2026-12-19T12:00:00Z" GIT_COMMITTER_DATE="2026-12-19T12:00:00Z"
  unset RACE_FILE RACE_SCRIPT STUB_PR_VERSION STUB_UPDATE_TO NEW_PR
  git config --global user.name test
  git config --global user.email test@example.com
  git config --global init.defaultBranch master
  # The actions push to https://example.com/o/r.git: send that to the bare repository.
  git config --global url."file://$T/remote.git".insteadOf "https://example.com/o/r.git"
  git init -q --bare "$T/remote.git"
  git init -q "$T/seed"
  echo '[]' > "$GH_STATE/prs.json"
  : > "$GH_STATE/releases"
  cp "$RF_BIN" "$RUNNER_TEMP/release-flow"
  work=$T/work
  echo "- $scenario_name"
}

sg() { git -C "$T/seed" "$@"; }

# commit <message>: commit everything in the seed.
commit() {
  sg add -A
  sg commit -q -m "$1"
}

# crate <dir> <name> <version>: a package manifest in the seed.
crate() {
  mkdir -p "$T/seed/$1"
  printf '[package]\nname = "%s"\nversion = "%s"\nedition = "2021"\n' "$2" "$3" > "$T/seed/$1/Cargo.toml"
}

# workspace <member glob>: a virtual workspace manifest at the seed's root.
workspace() {
  printf '[workspace]\nmembers = ["%s"]\nresolver = "2"\n' "$1" > "$T/seed/Cargo.toml"
}

# changelog <file> <entry>: a hand-written changelog with one Unreleased entry.
changelog() {
  mkdir -p "$(dirname "$T/seed/$1")"
  printf '# Changelog\n\n## [Unreleased]\n\n### Added\n\n- %s\n' "$2" > "$T/seed/$1"
}

# setver <file> <version>: set the first version in a seed file.
setver() { sed -i "0,/^version = .*/s//version = \"$2\"/" "$T/seed/$1"; }

# publish_seed [<branch>]: push the seed's HEAD to origin's branch (master).
publish_seed() { sg push -q "$T/remote.git" "HEAD:refs/heads/${1:-master}"; }

# checkout_work <branch>: the runner's checkout, a full clone of origin on that branch.
checkout_work() {
  rm -rf "$work"
  git clone -q -b "$1" "$T/remote.git" "$work"
}

remote() { git --git-dir="$T/remote.git" "$@"; }

# race <count>: another commit lands on origin's master before each of the next <count> pushes.
race() {
  cat > "$T/race.sh" <<RACE
#!/usr/bin/env bash
set -e
d=\$(mktemp -d "$T/race.XXXXXX")
"$REAL_GIT" clone -q "$T/remote.git" "\$d"
echo "\$RANDOM" > "\$d/other-\$RANDOM"
"$REAL_GIT" -C "\$d" add -A
"$REAL_GIT" -C "\$d" commit -q -m concurrent
"$REAL_GIT" -C "\$d" push -q origin master
RACE
  chmod +x "$T/race.sh"
  echo "$1" > "$T/race"
  export RACE_SCRIPT=$T/race.sh RACE_FILE=$T/race
}

# act <action> <ref> [key=value...]: run the action's steps in $work on <ref>. $res holds the
# results; rc, outputs, log and stdout are read with the helpers below. The tokens never reach a
# stub's argv or the output, which is checked on every run.
act() {
  local action=$1 ref=$2
  shift 2
  res=$T/res
  rm -rf "$res"
  python3 -I "$HERE/test-actions/run-steps.py" "$ROOT/$action/action.yml" "$work" "$res" \
    ref="$ref" token="$GH_TOKEN_VALUE" crates-token="$CRATES_TOKEN_VALUE" "$@"
  lacks "github token in argv or output" "$GH_TOKEN_VALUE" "$(cat "$res/log" "$res/stdout")"
  lacks "crates token in argv or output" "$CRATES_TOKEN_VALUE" "$(cat "$res/log" "$res/stdout")"
}

rc_is() { eq "exit status" "$1" "$(cat "$res/rc")"; }
out_is() { eq "output $1" "$2" "$(sed -n "s/^$1=//p" "$res/outputs")"; }
log_has() { matches "log" "$1" "$(cat "$res/log")"; }
log_lacks() { lacks "log" "$1" "$(cat "$res/log")"; }
said() { matches "the run's output" "$1" "$(cat "$res/stdout")"; }
no_say() { lacks "the run's output" "$1" "$(cat "$res/stdout")"; }

# ws_two: a workspace of a 0.1.0 and b 0.2.0 (changelogs by hand), and c at 0.0.0, never released.
ws_two() {
  workspace "crates/*"
  crate crates/a a 0.1.0
  crate crates/b b 0.2.0
  crate crates/c c 0.0.0
  changelog crates/a/CHANGELOG.md "a thing"
  changelog crates/b/CHANGELOG.md "b thing"
  changelog crates/c/CHANGELOG.md "c thing"
}
