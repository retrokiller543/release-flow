# shellcheck shell=bash disable=SC2154
# The publish action's scenarios with a package. Sourced by scripts/test-actions.sh, with
# the helpers of publish.sh (base_commit, push_change, pub_run, tag_commit, pre_changelog).

# ws_ab: a workspace of a 0.1.0 and b 0.2.0, each with a changelog.
ws_ab() {
  workspace "crates/*"
  crate crates/a a 0.1.0
  crate crates/b b 0.2.0
  changelog crates/a/CHANGELOG.md "a thing"
  changelog crates/b/CHANGELOG.md "b thing"
}

tests_publish_package() {
  scenario "publish package: a crate added at 0.0.0 is skipped"
  ws_ab
  base_commit
  crate crates/c c 0.0.0
  push_change "add c"
  pub_run master package=c
  rc_is 0
  out_is published false
  said 'c is at 0\.0\.0, which is never released'
  log_lacks 'release-plz'

  scenario "publish package: a crate added at 0.1.0 warns and is skipped"
  ws_ab
  base_commit
  crate crates/c c 0.1.0
  push_change "add c at 0.1.0"
  pub_run master package=c
  rc_is 0
  out_is published false
  said '::warning::this push adds c at 0\.1\.0; not publishing'
  log_lacks 'release-plz'

  scenario "publish package: a bump releases only that crate"
  ws_ab
  base_commit
  setver crates/a/Cargo.toml 0.2.0
  setver crates/b/Cargo.toml 0.3.0
  push_change "release a and b"
  pub_run master package=a
  rc_is 0
  out_is published true
  out_is version 0.2.0
  log_has 'release-plz release --config .*release-plz\.toml --manifest-path Cargo\.toml$'
  eq "tag a-v0.2.0" "$sha" "$(tag_commit a-v0.2.0)"
  eq "no tag for b" "" "$(tag_commit b-v0.3.0)"
  eq "tags" "a-v0.2.0" "$(remote tag -l)"
  log_has "gh release create a-v0\\.2\\.0 --target $sha --title a-v0\\.2\\.0 "
  # The config release-plz got releases that one crate and no other.
  config=$(cat "$T/runner/release-plz.toml")
  matches "workspace releases nothing" '^release = false$' "$config"
  matches "package a is released" '^name = "a"$' "$config"
  lacks "package b is not named" '^name = "b"$' "$config"

  scenario "publish package: a push that bumps only another crate publishes nothing"
  ws_ab
  base_commit
  setver crates/b/Cargo.toml 0.3.0
  push_change "release b"
  pub_run master package=a
  rc_is 0
  out_is published false
  out_is version 0.1.0
  said 'leaves the version at 0\.1\.0'
  log_lacks 'release-plz'

  scenario "publish package: a crate that stops inheriting the workspace version publishes"
  printf '[workspace]\nmembers = ["crates/*"]\n\n[workspace.package]\nversion = "0.1.0"\n' > "$T/seed/Cargo.toml"
  mkdir -p "$T/seed/crates/a"
  printf '[package]\nname = "a"\nversion.workspace = true\n' > "$T/seed/crates/a/Cargo.toml"
  changelog crates/a/CHANGELOG.md "a thing"
  base_commit
  workspace "crates/*"
  crate crates/a a 0.2.0
  push_change "a gets its own version"
  pub_run master package=a
  rc_is 0
  out_is published true
  out_is version 0.2.0
  eq "tag a-v0.2.0" "$sha" "$(tag_commit a-v0.2.0)"

  scenario "publish package: an empty tag prefix (git_tag_name = version) does not end the step"
  printf '[workspace]\ngit_tag_name = "{{ version }}"\n' > "$T/seed/release-plz.toml"
  ws_ab
  base_commit
  setver crates/a/Cargo.toml 0.2.0
  push_change "release a"
  pub_run master package=a
  rc_is 0
  out_is published true
  out_is prefix ""
  eq "tag 0.2.0" "$sha" "$(tag_commit 0.2.0)"

  scenario "publish package: a package that inherits the workspace version is refused"
  printf '[workspace]\nmembers = ["crates/*"]\n\n[workspace.package]\nversion = "0.1.0"\n' > "$T/seed/Cargo.toml"
  mkdir -p "$T/seed/crates/m"
  printf '[package]\nname = "m"\nversion.workspace = true\n' > "$T/seed/crates/m/Cargo.toml"
  base_commit
  sed -i 's/^version = "0.1.0"/version = "0.2.0"/' "$T/seed/Cargo.toml"
  push_change bump
  pub_run master package=m
  rc_is 1
  said 'm inherits the workspace version'
  log_lacks 'release-plz'

  scenario "publish package: an absolute manifest is refused"
  ws_ab
  base_commit
  setver crates/a/Cargo.toml 0.2.0
  push_change bump
  checkout_work master
  act publish master before="$before" sha="$sha" package=a manifest="$work/Cargo.toml"
  rc_is 1
  said "not below the working directory"
  log_lacks 'release-plz'

  scenario "publish package: dry-run releases nothing and gives the real outputs"
  ws_ab
  base_commit
  setver crates/a/Cargo.toml 0.2.0
  push_change bump
  pub_run master package=a dry-run=true
  rc_is 0
  out_is published true
  out_is version 0.2.0
  log_has 'release-plz release .*--manifest-path Cargo\.toml --dry-run$'
  eq "no tags" "" "$(remote tag -l)"
  log_lacks 'gh release create'

  scenario "publish package: a pre-release of a package merged into the default branch graduates it"
  ws_ab
  base_commit
  setver crates/a/Cargo.toml 1.0.0-pre.1
  pre_changelog crates/a/CHANGELOG.md "late fix" 1.0.0-pre.1
  push_change "merge release/a"
  pub_run master package=a
  rc_is 0
  out_is published true
  out_is version 1.0.0
  log_has 'release-plz update --config .*release-plz\.toml --manifest-path Cargo\.toml --package a$'
  log_has 'release-plz set-version a@1\.0\.0 '
  eq "a on master" 'version = "1.0.0"' "$(remote show master:crates/a/Cargo.toml | grep '^version')"
  eq "b untouched" 'version = "0.2.0"' "$(remote show master:crates/b/Cargo.toml | grep '^version')"
  eq "graduation commit" "chore: release a-v1.0.0" "$(remote log -1 --format=%s master)"
  eq "tag a-v1.0.0 on the graduation commit" "$(remote rev-parse master)" "$(tag_commit a-v1.0.0)"
  # With a package, the stable section takes the Unreleased entries.
  changelog=$(remote show master:crates/a/CHANGELOG.md)
  eq "Unreleased is emptied" "" "$(sed -n '/^## \[Unreleased\]/,/^## \[1\.0\.0\]/p' <<< "$changelog" | grep -- '- late fix' || true)"
  eq "the stable section has the entry" "- late fix" "$(sed -n '/^## \[1\.0\.0\] /,/^## \[1\.0\.0-pre/p' <<< "$changelog" | grep -- '- late fix')"

  tests_publish_package_generated
}

# A package whose changelog release-plz writes (changelog_update, its default) graduates as a
# changelog without a package does: release-plz's section, or a new one, gets the pre-releases.
tests_publish_package_generated() {
  local want
  scenario "publish package: a graduation keeps the section release-plz writes and folds into it"
  workspace "crates/*"
  crate crates/a a 0.1.0
  generated crates/a/CHANGELOG.md 0.1.0
  base_commit
  setver crates/a/Cargo.toml 1.0.0-pre.1
  generated crates/a/CHANGELOG.md 1.0.0-pre.1
  push_change "merge release/a"
  export STUB_UPDATE_TO=1.0.0 STUB_CHANGELOG=1
  pub_run master package=a
  rc_is 0
  out_is version 1.0.0
  log_lacks 'release-plz set-version'
  want=$(printf '# Changelog\n\n## [Unreleased]\n\n## [1.0.0] - 2026-12-19\n\nIncludes the changes of 1.0.0-pre.1.\n\n### Fixed\n\n- a change\n\n### Added\n\n- first\n\n## [1.0.0-pre.1] - 2026-12-01\n\n### Added\n\n- first')
  eq "the changelog on master" "$want" "$(remote show master:crates/a/CHANGELOG.md)"
  eq "tag a-v1.0.0 on the graduation commit" "$(remote rev-parse master)" "$(tag_commit a-v1.0.0)"

  scenario "publish package: a graduation without new commits adds the stable section"
  workspace "crates/*"
  crate crates/a a 0.1.0
  generated crates/a/CHANGELOG.md 0.1.0
  base_commit
  setver crates/a/Cargo.toml 1.0.0-pre.1
  generated crates/a/CHANGELOG.md 1.0.0-pre.1
  push_change "merge release/a"
  export STUB_CHANGELOG=1
  pub_run master package=a
  rc_is 0
  out_is version 1.0.0
  log_has 'release-plz set-version a@1\.0\.0 '
  want=$(printf '# Changelog\n\n## [Unreleased]\n\n## [1.0.0] - %s\n\nIncludes the changes of 1.0.0-pre.1.\n\n### Added\n\n- first\n\n## [1.0.0-pre.1] - 2026-12-01\n\n### Added\n\n- first' "$(date -u +%F)")
  eq "the changelog on master" "$want" "$(remote show master:crates/a/CHANGELOG.md)"
}
