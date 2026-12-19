# shellcheck shell=bash disable=SC2154
# The publish action's scenarios without a package. Sourced by scripts/test-actions.sh.

# base_commit [<branch>...]: commit the seed and push it to master and the branches: the state
# before the push under test, whose tip becomes $before.
base_commit() {
  commit base
  publish_seed
  for b in "$@"; do publish_seed "$b"; done
  before=$(sg rev-parse HEAD)
}

# push_change <message> [<branch>]: commit the seed's changes and push them to the branch (master),
# as the push under test, whose tip becomes $sha.
push_change() {
  commit "$1"
  publish_seed "${2:-master}"
  sha=$(sg rev-parse HEAD)
}

# pub_run <branch> [key=value...]: run publish for the push of the branch's tip.
pub_run() {
  local ref=$1
  shift
  checkout_work "$ref"
  act publish "$ref" before="$before" sha="$sha" "$@"
}

# tag_commit <tag>: the commit a tag on origin points at, or nothing.
tag_commit() { remote rev-parse --verify --quiet "refs/tags/$1^{commit}" || true; }

# pre_changelog <file> <unreleased-entry> <version>: a changelog as a merged pre-release branch
# left it, with an entry under Unreleased and the pre-release's own section.
pre_changelog() {
  printf '# Changelog\n\n## [Unreleased]\n\n### Fixed\n\n- %s\n\n## [%s] - 2026-12-01\n\n### Added\n\n- first\n' "$2" "$3" > "$T/seed/$1"
}

tests_publish() {
  scenario "publish: a push that leaves the version alone publishes nothing"
  crate . solo 0.1.0
  base_commit
  echo hello > "$T/seed/README"
  push_change docs
  pub_run master
  rc_is 0
  out_is published false
  out_is version 0.1.0
  said 'leaves the version at 0\.1\.0'
  log_lacks 'release-plz'

  scenario "publish: a stable bump on the default branch publishes with a tag and a release"
  crate . solo 0.1.0
  changelog CHANGELOG.md first
  base_commit
  setver Cargo.toml 0.2.0
  push_change "chore: release v0.2.0"
  pub_run master
  rc_is 0
  out_is published true
  out_is version 0.2.0
  log_has 'release-plz release --config .*release-plz\.toml --manifest-path Cargo\.toml$'
  log_lacks '--dry-run'
  eq "tag v0.2.0" "$sha" "$(tag_commit v0.2.0)"
  log_has "gh release create v0\\.2\\.0 --target $sha --title v0\\.2\\.0 --notes-file "
  log_lacks '--prerelease'
  log_lacks 'git push .*(token|x-access)'

  scenario "publish: a pre-release on another branch is a pre-release"
  crate . solo 0.1.0
  base_commit release/x
  setver Cargo.toml 0.2.0-pre.1
  push_change pre release/x
  pub_run release/x
  rc_is 0
  out_is published true
  out_is version 0.2.0-pre.1
  eq "tag v0.2.0-pre.1" "$sha" "$(tag_commit v0.2.0-pre.1)"
  log_has "gh release create v0\\.2\\.0-pre\\.1 --target $sha .*--prerelease"
  log_lacks 'release-plz (update|set-version)'

  scenario "publish: a stable version on another branch waits for the merge"
  crate . solo 0.1.0
  base_commit dev
  setver Cargo.toml 0.2.0
  push_change bump dev
  pub_run dev
  rc_is 0
  out_is published false
  said '0\.2\.0 publishes when dev merges into master'
  log_lacks 'release-plz'

  scenario "publish: a release PR's branch publishes nothing"
  crate . solo 0.1.0
  base_commit 'release-plz-master-abc'
  setver Cargo.toml 0.2.0
  push_change bump 'release-plz-master-abc'
  pub_run 'release-plz-master-abc'
  rc_is 0
  out_is published false
  said 'is a release PR'"'"'s branch'

  scenario "publish: dry-run publishes nothing and gives the outputs of a real run"
  crate . solo 0.1.0
  base_commit
  setver Cargo.toml 0.2.0
  push_change "chore: release v0.2.0"
  pub_run master dry-run=true
  rc_is 0
  out_is published true
  out_is version 0.2.0
  log_has 'release-plz release --config .*release-plz\.toml --manifest-path Cargo\.toml --dry-run$'
  eq "no tag" "" "$(tag_commit v0.2.0)"
  eq "no tags at all" "" "$(remote tag -l)"
  log_lacks 'gh release create'
  said 'dry run: release-plz creates the GitHub release v0\.2\.0'

  scenario "publish: a tag-prefix outside A-Za-z0-9._/- is refused"
  crate . solo 0.1.0
  base_commit
  setver Cargo.toml 0.2.0
  push_change bump
  pub_run master tag-prefix=-v
  rc_is 1
  said '::error::release-flow: tag-prefix "-v" is not the start of a valid git ref name'
  log_lacks 'release-plz'
  eq "no tags" "" "$(remote tag -l)"

  scenario "publish: an explicit tag-prefix names the release"
  crate . solo 0.1.0
  base_commit
  setver Cargo.toml 0.2.0
  push_change bump
  pub_run master tag-prefix=rel/v
  rc_is 0
  log_has "gh release create rel/v0\\.2\\.0 --target $sha "

  scenario "publish: github_git hands the github-token to the server's host only"
  github_git_credentials

  scenario "publish: dry-run accepts only true or false"
  crate . solo 0.1.0
  base_commit
  setver Cargo.toml 0.2.0
  push_change bump
  pub_run master dry-run=yes
  rc_is 1
  said 'dry-run must be "true" or "false"'
  log_lacks 'release-plz'
  eq "no tags" "" "$(remote tag -l)"

  tests_publish_graduation
}

# github_git_credentials: what `git credential fill` gets through github_git (publish/github-git.sh)
# for the server's host and for others, with a helper of the user's configured for every host.
github_git_credentials() {
  local helper
  git config --global credential.helper '!f() { echo username=user; echo password=users-own; }; f'
  # fill <protocol> <host>: the password github_git's git gets, or nothing.
  fill() {
    (
      export GITHUB_SERVER_URL=https://example.com GIT_TOKEN=$GH_TOKEN_VALUE GIT_TERMINAL_PROMPT=0
      # shellcheck source=../../publish/github-git.sh
      source "$ROOT/publish/github-git.sh"
      if [ -n "${GIT_TOKEN:-}" ]; then echo "GIT_TOKEN still set"; fi
      printf 'protocol=%s\nhost=%s\n\n' "$1" "$2" | github_git credential fill 2> /dev/null | sed -n 's/^password=//p'
    )
  }
  eq "the server" "$GH_TOKEN_VALUE" "$(fill https example.com)"
  eq "another host" "users-own" "$(fill https other.example)"
  eq "a host that starts like the server's" "users-own" "$(fill https example.com.other.example)"
  eq "the server's host over http" "users-own" "$(fill http example.com)"
  eq "the server's host on another port" "users-own" "$(fill https example.com:8443)"
  # The helper itself answers only for the server, even where git would ask it for another host.
  helper=$(sed -n "s/^ *GIT_CONFIG_VALUE_1='\(.*\)' \\\\$/\1/p" "$ROOT/publish/github-git.sh")
  matches "the helper" '^!f\(\) ' "$helper"
  for host in example.com other.example; do
    eq "the helper alone, for $host" "$([ "$host" = example.com ] && echo "$GH_TOKEN_VALUE")" \
      "$(printf 'protocol=https\nhost=%s\n\n' "$host" |
        GIT_CONFIG_GLOBAL=/dev/null GIT_TERMINAL_PROMPT=0 GIT_TOKEN=$GH_TOKEN_VALUE GITHUB_GIT_SERVER=https://example.com \
          git -c credential.helper="$helper" credential fill 2> /dev/null | sed -n 's/^password=//p')"
  done
}

tests_publish_graduation() {
  local master_before
  scenario "publish: a pre-release merged into the default branch graduates"
  crate . solo 0.1.0
  changelog CHANGELOG.md first
  base_commit
  setver Cargo.toml 0.2.0-pre.1
  pre_changelog CHANGELOG.md "late fix" 0.2.0-pre.1
  push_change "merge release/x"
  pub_run master
  rc_is 0
  out_is published true
  out_is version 0.2.0
  log_has 'release-plz update --config .*release-plz\.toml --manifest-path Cargo\.toml$'
  log_has 'release-plz set-version 0\.2\.0 '
  log_lacks 'set-version .*@'
  # The update step gets the github-token, for the remote data of the changelog.
  env_has '^GIT_TOKEN: release-plz update '
  lacks "CARGO_REGISTRY_TOKEN on update" '^CARGO_REGISTRY_TOKEN: release-plz update ' "$(cat "$res/log.env")"
  # The github-token reaches git only where it talks to the repository, and never a submodule.
  env_has '^GIT_TOKEN: git fetch --quiet --no-recurse-submodules https://example\.com/o/r\.git master$'
  env_has '^GIT_TOKEN: git ls-remote --tags https://example\.com/o/r\.git '
  env_has '^GIT_TOKEN: git push --quiet --no-recurse-submodules https://example\.com/o/r\.git HEAD:master$'
  env_has '^GIT_TOKEN: release-plz release '
  env_has '^CARGO_REGISTRY_TOKEN: release-plz release '
  env_has '^GH_TOKEN: gh release create '
  eq "master holds the stable version" 'version = "0.2.0"' "$(remote show master:Cargo.toml | grep '^version')"
  eq "graduation commit" "chore: release v0.2.0" "$(remote log -1 --format=%s master)"
  eq "tag v0.2.0 on the graduation commit" "$(remote rev-parse master)" "$(tag_commit v0.2.0)"
  log_has "gh release create v0\\.2\\.0 --target $(remote rev-parse master) "
  log_lacks '--prerelease'
  matches "the pre-release section stays" '^## \[0\.2\.0-pre\.1\]' "$(remote show master:CHANGELOG.md)"
  matches "the stable section is added" '^## \[0\.2\.0\] - ' "$(remote show master:CHANGELOG.md)"
  # Without a package, Unreleased entries stay where they are: --promote is the package's.
  eq "Unreleased keeps its entry" "- late fix" "$(remote show master:CHANGELOG.md | sed -n '/^## \[Unreleased\]/,/^## \[0\.2\.0\]/p' | grep -- '- late fix')"
  eq "the stable section lacks it" "" "$(remote show master:CHANGELOG.md | sed -n '/^## \[0\.2\.0\] /,/^## \[0\.2\.0-pre/p' | grep -- '- late fix' || true)"

  scenario "publish: a graduation push rejected once is redone on the new head"
  crate . solo 0.1.0
  base_commit
  setver Cargo.toml 0.2.0-pre.1
  push_change "merge release/x"
  race 1
  pub_run master
  rc_is 0
  out_is published true
  out_is version 0.2.0
  said '::warning::master moved before 0\.2\.0 could be pushed; setting it again on the new head \(retry 1 of 3\)'
  eq "pushes tried" 2 "$(grep -c '^git push .*HEAD:master' "$res/log")"
  eq "the other commit stays" 1 "$(remote log --format=%s master | grep -c '^concurrent$')"
  eq "master holds the stable version" 'version = "0.2.0"' "$(remote show master:Cargo.toml | grep '^version')"
  eq "tag v0.2.0 on master" "$(remote rev-parse master)" "$(tag_commit v0.2.0)"

  scenario "publish: a graduation push that is always rejected gives up"
  crate . solo 0.1.0
  base_commit
  setver Cargo.toml 0.2.0-pre.1
  push_change "merge release/x"
  race 4
  pub_run master
  rc_is 1
  said '::error::could not push 0\.2\.0 to master after 3 retries'
  eq "no tag" "" "$(tag_commit v0.2.0)"
  log_lacks 'release-plz release'

  scenario "publish: dry-run graduation pushes and tags nothing"
  crate . solo 0.1.0
  base_commit
  setver Cargo.toml 0.2.0-pre.1
  push_change "merge release/x"
  master_before=$(remote rev-parse master)
  pub_run master dry-run=true
  rc_is 0
  out_is published true
  out_is version 0.2.0
  eq "master unmoved" "$master_before" "$(remote rev-parse master)"
  eq "no tags" "" "$(remote tag -l)"
  said '::notice::dry run: would push '
  log_has 'release-plz release .*--dry-run$'
  log_lacks 'gh release create'
  log_lacks '^git push'
}
