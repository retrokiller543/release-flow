# shellcheck shell=bash disable=SC2154
# The release-pr action's scenarios. Sourced by scripts/test-actions.sh.

# pr_run <ref> [key=value...]: commit and push the seed to master (and <ref>), then run the action.
pr_run() {
  local ref=$1
  shift
  commit init
  publish_seed
  if [ "$ref" != master ]; then publish_seed "$ref"; fi
  checkout_work "$ref"
  act release-pr "$ref" "$@"
}

# remote_show <branch> <file>
remote_show() { remote show "refs/heads/$1:$2"; }

# pr_branch: the branch the action pushed, the one `gh pr create` or `gh pr edit` was about.
pr_branch() { remote for-each-ref --format='%(refname:short)' refs/heads | grep -v '^master$' | head -n 1; }

tests_release_pr() {
  scenario "release-pr: a stable release PR keeps the proposed version"
  crate . solo 0.1.0
  changelog CHANGELOG.md first
  export STUB_PR_VERSION=0.2.0
  pr_run master
  rc_is 0
  out_is version 0.2.0
  out_is pr-number 7
  out_is pr-url https://example.com/o/r/pull/7
  log_lacks 'release-plz set-version'
  log_lacks 'release-plz release-pr .*--package'
  log_has 'gh pr edit 7 --title chore: release v0.2.0'
  eq "PR branch" "release-plz-master-stub" "$(pr_branch)"
  env_has '^GIT_TOKEN: release-plz release-pr '
  env_has '^GH_TOKEN: gh pr edit '

  scenario "release-pr: an explicit version is set without a package"
  crate . solo 0.1.0
  changelog CHANGELOG.md first
  export STUB_PR_VERSION=0.2.0
  pr_run master version=0.3.0
  rc_is 0
  out_is version 0.3.0
  log_has 'release-plz set-version 0\.3\.0 --config .*release-plz\.toml --manifest-path Cargo\.toml$'
  log_lacks 'set-version .*@'
  log_has 'gh pr edit 7 --title chore: release v0\.3\.0'
  eq "version on the PR branch" 'version = "0.3.0"' "$(remote_show release-plz-master-stub Cargo.toml | grep '^version')"
  eq "commit on the PR branch" "chore: release v0.3.0" "$(remote log -1 --format=%s release-plz-master-stub)"

  scenario "release-pr: a pre-release label on another branch"
  crate . solo 0.1.0
  export STUB_PR_VERSION=0.2.0
  pr_run dev pre=rc
  rc_is 0
  out_is version 0.2.0-rc.1
  log_has 'release-plz set-version 0\.2\.0-rc\.1 '
  log_has 'gh pr edit 7 --title chore: release v0\.2\.0-rc\.1'

  scenario "release-pr: a pre-release label on the default branch is refused"
  crate . solo 0.1.0
  export STUB_PR_VERSION=0.2.0
  pr_run master pre=rc
  rc_is 1
  said 'master only releases stable versions'
  log_lacks 'release-plz'

  scenario "release-pr: a tag-prefix outside A-Za-z0-9._/- is refused"
  crate . solo 0.1.0
  export STUB_PR_VERSION=0.2.0
  pr_run master tag-prefix='v@'
  rc_is 1
  said '::error::release-flow: tag-prefix "v@" may only use A-Za-z0-9\._/-'
  log_lacks 'release-plz'

  scenario "release-pr: an explicit tag-prefix names the release"
  crate . solo 0.1.0
  export STUB_PR_VERSION=0.2.0
  pr_run master tag-prefix=rel/v
  rc_is 0
  log_has 'gh pr edit 7 --title chore: release rel/v0\.2\.0'

  scenario "release-pr: nothing to release fails"
  crate . solo 0.1.0
  pr_run master
  rc_is 1
  said '::error::nothing new to release on master since 0.1.0'

  tests_release_pr_package
}

tests_release_pr_package() {
  scenario "release-pr: a package sets its own version, branch and title"
  ws_two
  export STUB_PR_VERSION=0.1.1
  pr_run master package=a version=0.4.0
  rc_is 0
  out_is version 0.4.0
  log_has 'release-plz release-pr .*--package a '
  log_has 'release-plz set-version a@0\.4\.0 '
  log_lacks 'set-version b'
  log_has 'gh pr edit 7 --title chore: release a-v0\.4\.0'
  eq "PR branch" "release-plz-+master/a/stub" "$(pr_branch)"
  matches "a's changelog gets the version's section" '^## \[0\.4\.0\] - ' "$(remote_show 'release-plz-+master/a/stub' crates/a/CHANGELOG.md)"
  eq "b stays" 'version = "0.2.0"' "$(remote_show 'release-plz-+master/a/stub' crates/b/Cargo.toml | grep '^version')"
  eq "a's version on the branch" 'version = "0.4.0"' "$(remote_show 'release-plz-+master/a/stub' crates/a/Cargo.toml | grep '^version')"

  scenario "release-pr: a package keeps the proposed version and escapes the branch"
  ws_two
  export STUB_PR_VERSION=0.1.1
  pr_run release/1.0 package=a
  rc_is 0
  out_is version 0.1.1
  log_lacks 'release-plz set-version'
  log_has 'gh pr edit 7 --title chore: release a-v0\.1\.1'
  eq "PR branch" 'release-plz-+release_2F1.0/a/stub' "$(pr_branch)"

  scenario "release-pr: a package that is not in the workspace is refused"
  ws_two
  export STUB_PR_VERSION=0.1.1
  pr_run master package=ghost
  rc_is 1
  said '::error::release-flow: no package "ghost" in the workspace of Cargo.toml; packages: a, b, c'
  log_lacks 'release-plz'

  scenario "release-pr: a package name with a workflow command in it is not printed raw"
  ws_two
  export STUB_PR_VERSION=0.1.1
  pr_run master "package=a"$'\n'"::stop-commands::x"
  rc_is 1
  said '::error::.*is not a package name'
  no_say '^::stop-commands::'
  log_lacks 'release-plz'

  scenario "release-pr: a package that inherits the workspace version is refused"
  printf '[workspace]\nmembers = ["crates/*"]\n\n[workspace.package]\nversion = "0.1.0"\n' > "$T/seed/Cargo.toml"
  mkdir -p "$T/seed/crates/m"
  printf '[package]\nname = "m"\nversion.workspace = true\n' > "$T/seed/crates/m/Cargo.toml"
  export STUB_PR_VERSION=0.1.1
  pr_run master package=m
  rc_is 1
  said 'm inherits the workspace version'
  log_lacks 'release-plz'

  tests_release_pr_generated
  tests_release_pr_first
}

# A package whose changelog release-plz writes (changelog_update, its default): release-flow leaves
# the changelog as release-plz left it.
tests_release_pr_generated() {
  local branch='release-plz-+master/a/stub' want
  scenario "release-pr: a package's changelog that release-plz writes is left as written"
  workspace "crates/*"
  crate crates/a a 0.1.0
  generated crates/a/CHANGELOG.md 0.1.0
  export STUB_PR_VERSION=0.2.0 STUB_CHANGELOG=1
  pr_run master package=a
  rc_is 0
  out_is version 0.2.0
  log_lacks 'release-plz set-version'
  log_has 'gh pr edit 7 --title chore: release a-v0\.2\.0'
  eq "no commit of release-flow's" "chore: release" "$(remote log -1 --format=%s "$branch")"
  want=$(printf '# Changelog\n\n## [Unreleased]\n\n## [0.2.0] - 2026-12-19\n\n### Fixed\n\n- a change\n\n## [0.1.0] - 2026-12-01\n\n### Added\n\n- first')
  eq "the changelog release-plz wrote" "$want" "$(remote_show "$branch" crates/a/CHANGELOG.md)"

  scenario "release-pr: a package's pre-release keeps release-plz's changelog section, renamed"
  workspace "crates/*"
  crate crates/a a 0.1.0
  generated crates/a/CHANGELOG.md 0.1.0
  export STUB_PR_VERSION=0.2.0 STUB_CHANGELOG=1
  pr_run dev package=a pre=rc
  rc_is 0
  out_is version 0.2.0-rc.1
  log_has 'release-plz set-version a@0\.2\.0-rc\.1 '
  branch='release-plz-+dev/a/stub'
  eq "release-flow's commit" "chore: release a-v0.2.0-rc.1" "$(remote log -1 --format=%s "$branch")"
  want=$(printf '# Changelog\n\n## [Unreleased]\n\n## [0.2.0-rc.1] - 2026-12-19\n\n### Fixed\n\n- a change\n\n## [0.1.0] - 2026-12-01\n\n### Added\n\n- first')
  eq "the changelog, only renamed by release-plz" "$want" "$(remote_show "$branch" crates/a/CHANGELOG.md)"

  scenario "release-pr: release-plz opens the first release PR of a crate whose changelog it writes"
  workspace "crates/*"
  crate crates/c c 0.0.0
  generated crates/c/CHANGELOG.md
  # release-plz keeps a crate it never published at its version and writes that version's section.
  export STUB_PR_VERSION=0.0.0 STUB_CHANGELOG=1
  pr_run master package=c version=0.1.0
  rc_is 0
  out_is version 0.1.0
  out_is pr-number 7
  log_lacks 'gh pr (create|close)'
  log_has 'release-plz set-version c@0\.1\.0 '
  log_has 'gh pr edit 7 --title chore: release c-v0\.1\.0'
  branch='release-plz-+master/c/stub'
  want=$(printf '# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2026-12-19\n\n### Fixed\n\n- a change')
  eq "the changelog, only renamed by release-plz" "$want" "$(remote_show "$branch" crates/c/CHANGELOG.md)"
}

tests_release_pr_first() {
  local prefix='release-plz-+master/c/' head
  scenario "release-pr: the first release of a 0.0.0 crate opens the PR and closes only its own older ones"
  ws_two
  # An open PR is {number, head, base, cross-repo}.
  jq -n --arg p "$prefix" '[
    {number: 3, headRefName: ($p + "old"), baseRefName: "master", isCrossRepository: false},
    {number: 4, headRefName: ($p + "other-base"), baseRefName: "dev", isCrossRepository: false},
    {number: 5, headRefName: ($p + "fork"), baseRefName: "master", isCrossRepository: true},
    {number: 6, headRefName: "release-plz-+master/a/old", baseRefName: "master", isCrossRepository: false},
    {number: 12, headRefName: ($p + "newer"), baseRefName: "master", isCrossRepository: false}
  ]' > "$GH_STATE/prs.json"
  export NEW_PR=9
  pr_run master package=c version=0.1.0
  rc_is 0
  out_is version 0.1.0
  out_is pr-number 9
  out_is pr-url https://example.com/o/r/pull/9
  log_has 'release-plz release-pr .*--package c '
  log_has 'release-plz set-version c@0\.1\.0 '
  log_has 'gh pr create --base master --head release-plz-\+master/c/[0-9TZ-]+ --title chore: release c-v0\.1\.0 --body '
  head=$(sed -n 's/.*--head \([^ ]*\) .*/\1/p' "$res/log")
  eq "pushed branch has the version" 'version = "0.1.0"' "$(remote_show "$head" crates/c/Cargo.toml | grep '^version')"
  eq "pushed commit" "chore: release c-v0.1.0" "$(remote log -1 --format=%s "$head")"
  log_has 'gh pr close 3 --delete-branch'
  log_lacks 'gh pr close ([^3]|3[0-9])'
  log_lacks 'gh pr close 12'
  said '::notice::release PR #9 sets 0\.1\.0'

  scenario "release-pr: the first release of a 0.0.0 crate needs a version"
  ws_two
  pr_run master package=c
  rc_is 1
  said '::error::c was never released; give its first version as the version input'
  log_lacks 'gh pr create'
  log_lacks 'gh pr close'
}
