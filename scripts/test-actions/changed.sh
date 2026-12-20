# shellcheck shell=bash disable=SC2154
# The changed action's scenarios. Sourced by scripts/test-actions.sh, with the helpers of
# publish.sh (base_commit, push_change) and publish-package.sh (ws_ab).

# changed_run <ref> [key=value...]: run changed for the push of the branch's tip, whose before
# commit is $before.
changed_run() {
  local ref=$1
  shift
  checkout_work "$ref"
  act changed "$ref" before="$before" sha="$sha" "$@"
}

tests_changed() {
  local empty='{"include":[]}'
  scenario "changed: a bump gives the package, and only that one"
  ws_ab
  base_commit
  setver crates/a/Cargo.toml 0.2.0
  push_change "release a"
  changed_run master
  rc_is 0
  out_is matrix '{"include":[{"package":"a"}]}'
  out_is any true

  scenario "changed: a push that leaves every version alone gives an empty matrix"
  ws_ab
  base_commit
  echo hello > "$T/seed/README"
  push_change docs
  changed_run master
  rc_is 0
  out_is matrix "$empty"
  out_is any false
  said 'changed no crate'

  scenario "changed: a new branch (all-zero before) publishes nothing"
  ws_ab
  base_commit
  setver crates/a/Cargo.toml 0.2.0
  push_change "release a"
  before=0000000000000000000000000000000000000000
  changed_run master
  rc_is 0
  out_is matrix "$empty"
  out_is any false
  said 'a new branch'

  scenario "changed: a before that is not a commit id is skipped without reaching git"
  ws_ab
  base_commit
  setver crates/a/Cargo.toml 0.2.0
  push_change "release a"
  before=--upload-pack=x
  changed_run master
  rc_is 0
  out_is matrix "$empty"
  out_is any false
  said 'before is not a commit id'
  no_say 'upload-pack'
  log_lacks 'git (fetch|cat-file).*upload-pack'

  scenario "changed: a commit the checkout lacks and origin does not have is skipped"
  ws_ab
  base_commit
  setver crates/a/Cargo.toml 0.2.0
  push_change "release a"
  before=1111111111111111111111111111111111111111
  changed_run master
  rc_is 0
  out_is matrix "$empty"
  said 'is unknown; not publishing'
  log_has 'git fetch --quiet --depth=1 origin --end-of-options 1111111111111111111111111111111111111111$'

  scenario "changed: a release PR's branch publishes nothing"
  ws_ab
  base_commit release-plz-master-a
  setver crates/a/Cargo.toml 0.2.0
  push_change "release a" release-plz-master-a
  changed_run release-plz-master-a
  rc_is 0
  out_is matrix "$empty"
  out_is any false
  said "is a release PR's branch"

  scenario "changed: something other than a push to a branch publishes nothing"
  ws_ab
  base_commit
  setver crates/a/Cargo.toml 0.2.0
  push_change "release a"
  changed_run master event=pull_request
  rc_is 0
  out_is matrix "$empty"
  said 'not a push to a branch'

  scenario "changed: a manifest outside the working directory is refused"
  ws_ab
  base_commit
  setver crates/a/Cargo.toml 0.2.0
  push_change "release a"
  checkout_work master
  act changed master before="$before" sha="$sha" manifest="$work/Cargo.toml"
  rc_is 1
  said "not below the working directory"
}
