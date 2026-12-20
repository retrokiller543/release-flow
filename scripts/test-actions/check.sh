# shellcheck shell=bash disable=SC2154
# The check action's scenarios. Sourced by scripts/test-actions.sh.

# check_run [key=value...]: commit and push the seed as master, check it out, run the check action.
check_run() {
  commit init
  publish_seed
  checkout_work master
  act check master "$@"
}

tests_check() {
  scenario "check: a single crate is fine"
  crate . solo 0.1.0
  check_run
  rc_is 0
  no_say '::error::'

  scenario "check: a pre-release says what it becomes"
  crate . solo 0.2.0-rc.1
  check_run
  rc_is 0
  said '::notice::0.2.0-rc.1 is a pre-release; merged into master, it is released as 0.2.0'

  scenario "check: a branch other than the default is not checked"
  crate . solo 0.2
  commit init
  publish_seed dev
  checkout_work dev
  act check dev
  rc_is 0
  said '::notice::dev may hold pre-release versions'

  scenario "check: a bad version fails"
  crate . solo 0.1
  check_run
  rc_is 1
  said '::error::0.1 is not a version like 0.1.0 or 0.1.0-rc.1'

  scenario "check: a root package without a version fails"
  printf '[package]\nname = "solo"\nedition = "2021"\n' > "$T/seed/Cargo.toml"
  check_run
  rc_is 1
  said 'no package.version or workspace.package.version'

  scenario "check: a virtual workspace checks every publishable member"
  workspace "crates/*"
  crate crates/a a 0.1.0
  crate crates/b b 0.2
  crate crates/c c 0.3.0-pre.1
  printf 'publish = false\n' >> "$T/seed/crates/c/Cargo.toml"
  crate crates/d d 0.4.x
  printf 'publish = false\n' >> "$T/seed/crates/d/Cargo.toml"
  check_run
  rc_is 1
  said '::error::b: 0.2 is not a version'
  no_say '::error::a:'
  no_say '::error::d:'
  no_say '::notice::c:'

  scenario "check: a virtual workspace of good members passes"
  workspace "crates/*"
  crate crates/a a 0.1.0
  crate crates/b b 0.2.0-pre.1
  check_run
  rc_is 0
  said '::notice::b: 0.2.0-pre.1 is a pre-release'

  scenario "check: a virtual workspace with no publishable member fails"
  workspace "crates/*"
  crate crates/a a 0.1.0
  printf 'publish = false\n' >> "$T/seed/crates/a/Cargo.toml"
  check_run
  rc_is 1
  said 'no version to check'

  scenario "check: a package input checks that package only"
  workspace "crates/*"
  crate crates/a a 0.1.0
  crate crates/b b 0.2
  check_run package=a
  rc_is 0
  act check master package=b
  rc_is 1
  said '::error::b: 0.2 is not a version'

  scenario "check: an unknown package is an error naming it"
  workspace "crates/*"
  crate crates/a a 0.1.0
  check_run package=ghost
  rc_is 1
  said 'no package "ghost" in the workspace'
}
