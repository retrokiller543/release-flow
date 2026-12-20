# release-flow: release crates of a workspace independently (v1.2.0)

**Branch:** feat/release/one-package

Repository: retrokiller543/release-flow (base `master`, 2382e10; tags v1.1.0 and the moving `v1`).
Asked for: Q28 of upwell plan 2026-12-19-upwell-utils ("fix it in release-flow now … fix release-flow better").

## Goal

A workspace whose crates each have their own version, changelog and tag (upwell-rs/upwell-utils)
can open release PRs and publish through release-flow, one crate at a time, with no hand-kept
per-crate files beyond a list of crates. Single-crate and lockstep users (aquifer,
upwell-security) see no change: same inputs, same defaults, same commands, same outputs.

## Acceptance criteria

- `release-pr` with `package: upwell-live` and `version: 0.1.0`, in a virtual workspace with two
  crates at 0.0.0 and hand-written changelogs, opens one PR titled `chore: release
  upwell-live-v0.1.0` that bumps only upwell-live and moves its `## [Unreleased]` into
  `## [0.1.0] - <date>`.
- A release PR for one crate never closes, replaces or bumps another crate's release PR or version.
- Pre-releases (`pre: pre`) and graduation to stable work per crate: tags `<package>-vX.Y.Z-pre.N`
  and `<package>-vX.Y.Z`.
- `publish` passes on the push that adds a new crate (manifest missing at BEFORE) and skips it.
- `publish` with `package` publishes only that crate, even if a sibling's version changed.
- The new `changed` action outputs the publish matrix of the crates whose versions a push changed.
- Without `package`, every command and output is byte-identical to v1.1.0 (Go tests and a
  regression run of aquifer and upwell-security against the PR commit).

## Faults found (survey of 2382e10 and release-plz 0.4.3 / 0.5.0 source)

1. `release-plz set-version <ver>` without a package fails with several packages and no workspace
   version (release-pr/action.yml:169, publish/action.yml:205). Reproduced with 0.4.3.
2. publish's decide runs `git show "$BEFORE:$MANIFEST"` before its 0.0.0 skip; a new crate fails
   the job (publish/action.yml:107-115; same at :134 in resume).
3. With `changelog_update = false`, release-plz reports a never-published 0.0.0 crate as
   "already up-to-date" and opens no PR, so release-pr stops before the `version` input is used
   (release-pr/action.yml:126-128; release-plz `diff.rs:86`, `command/update/mod.rs:60`).
4. With `changelog_update = false`, nothing writes a version section: a stable release PR fails in
   `fold-changelog` (changelog.go:73-74), pre-release notes are placeholders, and graduation leaves
   hand-written `## [Unreleased]` entries unreleased (changelog.go:136-157).
5. Release-PR branch prefix `<config prefix><branch>-` is matched by prefix, so two crates' PRs on
   one branch replace each other (release-pr/action.yml:99-102).
6. A config with one release-enabled package makes release-plz tag `v{{ version }}` unless
   `git_tag_name`/`git_release_name` are set (release-plz `project.rs:65-79`).
7. Graduation fetches, rebases and pushes once; two crates graduating from one push race
   (publish/action.yml:222-224).

## Approach

- **`package` input** on `release-pr`, `publish` and `check` (default `""` = v1.1.0 behaviour). It is
  the Cargo package name. From it release-flow derives, reading the workspace in Go (members with
  globs and `exclude`, no Rust needed): the member manifest; the changelog (`changelog` default
  becomes `""` → `<member dir>/CHANGELOG.md` with a package, `CHANGELOG.md` without); the tag prefix
  (`tag-prefix` default becomes `""` → `v` without a package; with one, rendered from the config's
  `git_tag_name`, else `<package>-v`). An unknown name fails listing the valid ones. `manifest` keeps
  meaning the root `Cargo.toml`; a member path still works (walks up to the root).
- **One-crate config written by release-flow** (`config --package`): `[workspace] release = false`,
  `release` removed from other `[[package]]` blocks, `release = true` on the chosen one, and
  `git_tag_name`/`git_release_name` added when unset. Idempotent, so existing per-crate files keep
  working. release-pr also passes `--package`.
- **`set-version <pkg>@<ver>`** with a package; bare without.
- **`version-at <commit> <manifest>`** prints `0.0.0` for a file missing at that commit; decide and
  resume use it, with the 0.0.0 skip first. A crate first added at another version is skipped with a
  warning to start new crates at 0.0.0.
- **First release with hand-written changelogs (fault 3):** when release-plz opens no PR, the crate
  is at 0.0.0 and `version` is given, release-flow makes the branch (`<prefix><UTC timestamp>`,
  release-plz's format, so later runs find it), closes older PRs with that prefix, runs the normal
  version step, pushes and opens the PR with `gh pr create`.
- **Hand-written changelogs (fault 4):** `release-changelog <file> <version> <date>` moves the
  `## [Unreleased]` body into `## [<version>] - <date>` (no-op when the section exists; the
  "no changes" text when Unreleased is empty), run before the fold for pre-releases and stable.
  Graduation uses Unreleased content instead of the "no changes" text. Generated-changelog mode
  is unchanged.
- **Branch prefix with a package:** `<config prefix><sanitised branch>/<package>/`, which cannot be
  a prefix of another crate's or branch's. Without a package: unchanged.
- **Graduation push retries** up to 3 times, redoing the graduation on the fresh default-branch
  head; the first attempt is today's.
- **`changed` command and action:** `release-flow changed <root manifest> <before>` lists members
  with their own version that changed in the push (skipping 0.0.0 and `publish = false`; failing
  on members inheriting the workspace version), dependencies first, as
  `{"include":[{"package":…}]}`, plus `any`. Same skips as decide. Each publish job still decides
  for itself.
- **check** gets `package`; a virtual workspace without one checks every member.
- **Docs:** README section "Workspaces whose crates release independently" with a full example
  workflow (dispatch input `package` as validated free text, `changed` → matrix `publish` with
  `max-parallel: 1`, per-package concurrency groups), updated inputs table, tag advice.

Rejected: deriving the package from `manifest` (mixes root and member); a hard-coded
`crates/<dir>` convention; per-crate config files as the only mechanism; turning on
`changelog_update` for a run (writes generated text into a hand-written changelog); one publish job
looping over all crates (one failure hides the rest).

## Rules

- Go: `gofmt`, `go vet`, `go test ./...` as CI runs them (`.github/workflows/ci.yml`); shellcheck on
  every `action.yml` step CI lists.
- Backwards compatibility: no default, input or output of v1.1.0 changes meaning for a caller that
  passes no `package`.
- PR size: 500–1000 changed code lines per PR (docs and tests excluded), count in the PR body.
- Two related PRs: one GitHub stack.
- Commits via `mise exec -- git` where the repo has a mise config, Conventional Commits; the owner
  merges and tags.

## Stacks

- **release-flow**, base `master`:
  1. `feat/release/one-package`: T1–T7
  2. `feat/release/changed-matrix`: T8–T10

## Tasks

- [x] **T1 — workspace members, inherited versions, `version-at`** — tier: standard; files:
  `manifest.go`, `main.go`, `manifest_test.go`; done when: members (globs, `exclude`, root package
  plus members, `publish = false`, inherited `version.workspace = true`) resolve, `version-at`
  prints 0.0.0 for a missing file and errors on a bad commit, existing tests pass unchanged.
- [x] **T2 — one-crate config and tag-prefix derivation** — tier: standard; depends on: T1; files:
  `config.go`, `main.go`, `config_test.go`; done when: for an empty config, aquifer's config and
  upwell-utils' configs the output parses and has exactly one release-enabled package with tag and
  release names set; applying twice changes nothing; preset names are kept; a `git_tag_name` not
  ending in the version is an error.
- [x] **T3 — `release-changelog`, graduation from Unreleased, package-aware `pr-prefix`** — tier:
  standard; files: `changelog.go`, `config.go`, `main.go`, `changelog_test.go`, `config_test.go`;
  done when: promotion (entries, empty Unreleased, existing section, no Unreleased) and graduation
  with Unreleased content are tested; prefixes for `a`/`a-b` and two packages never prefix each
  other; the package-less prefix is byte-identical to today's.
- [x] **T4 — release-pr** — tier: senior; depends on: T1, T2, T3; files: `release-pr/action.yml`;
  done when: `package` resolution, `--package`, `pkg@` set-version, new prefix, first-release
  fallback PR, changelog promotion and an ERR trap that tolerates no PR are in; shellcheck clean;
  with no `package` the commands and outputs are identical.
- [x] **T5 — publish** — tier: senior; depends on: T1, T2, T3; files: `publish/action.yml`; done
  when: decide and resume use `version-at` with the 0.0.0 skip first, update/release use the
  one-crate config, `pkg@` set-version, promotion on graduation, push retry; shellcheck clean;
  no-`package` path unchanged.
- [x] **T6 — check** — tier: junior; depends on: T1; files: `check/action.yml`; done when:
  `package` input works and a virtual workspace checks each member.
- [x] **T7 — docs for one package** — tier: standard; depends on: T4, T5, T6; files: `README.md`;
  done when: the inputs table, the "independent crates" section (hand-kept list) and tag advice
  match the actions.
- [x] **T8 — `changed` command** — tier: standard; depends on: T1; files: `changed.go`,
  `changed_test.go`, `main.go`; done when: tested against temp git repos (one bumped, one added at
  0.0.0, one added at 0.1.0, an inheriting member errors, dependency order).
- [x] **T9 — `changed` action** — tier: standard; depends on: T8; files: `changed/action.yml`,
  `.github/workflows/ci.yml` (shellcheck list); done when: outputs `matrix` and `any` with
  decide's skips; shellcheck clean.
- [ ] **T10 — docs for `changed`** — tier: junior; depends on: T9; files: `README.md`; done when:
  the full example workflow and upwell-utils migration notes are in.
- [ ] **T11 — adopt in upwell-utils** — tier: standard; depends on: T7 (and T10 for the matrix);
  repository upwell-rs/upwell-utils, on the T3 branch of plan 2026-12-19-upwell-utils; files:
  `.github/workflows/release.yml`, `.github/release-plz/*` or a root `release-plz.toml`,
  `CONTRIBUTING.md`; done when: the workflow passes `package`, pins release-flow to the PR's SHA
  until v1.2.0 is tagged, and actionlint passes.
- [x] **Review**

## Real-Actions checks (cannot be unit-tested)

Before `v1` moves: run upwell-utils' release workflow against the PR SHA (dispatch a release PR for
upwell-live with `version: 0.1.0`, inspect, close it unmerged), and aquifer's and upwell-security's
against the same SHA in dry mode where possible; compare tags, titles, branch prefixes and outputs.

## Open questions

- **Fault 3 fallback scope** (owner) Answered (Q30, recommended): only for never-released (0.0.0) crates with `version` given.
- **Crate first added at a version other than 0.0.0** (owner) Answered (Q30, recommended): warn and skip.
- **upwell-utils config layout** (owner) Answered (Q30, recommended): one root `release-plz.toml`, release-flow restricts per crate; drop the per-crate files.
- **Hand-written changelog model** (owner) Answered (Q30, recommended): release PR moves `## [Unreleased]` into a dated version section; stable folds the pre-release sections.
- **Branch names `release-plz-<branch>/<package>/<timestamp>` and the existing `x`/`x-y` prefix mix-up for non-package users** (owner) Answered (Q30, recommended): new names with a package; leave the non-package mix-up for a separate change.
- **release-pr crate input** (owner) Answered (Q30, recommended): validated free-text package name; no directory aliases.
- **Two PRs, and a v1.1.1 hotfix first?** (owner) Answered (Q30, recommended): two stacked PRs, no hotfix (nothing is released before T4 of the upwell-utils plan).
- **`tag-prefix: ""` users** (lead) Answered: none; aquifer, upwell-security and upwell pass no `tag-prefix`.
- **`dry-run` input on publish** (owner) Answered (Q30, recommended): yes, small, and it makes the real-Actions regression safe.

## Deviations

- Branch names carry no issue number (release-flow has no issue for this work): `feat/release/one-package`, `feat/release/changed-matrix`.
- The `dry-run` publish input (answered yes in Q30) is built in T5 and documented in T7.
- T1–T3 run one after another in one implementer: all three edit `main.go`.
- T1–T3 add these CLI commands for the actions: `members <Cargo.toml>`, `package <Cargo.toml> <name> [manifest|dir|changelog|version|publish]`, `version-at <commit> <Cargo.toml>` (run from the repo root, on a manifest with its own version), `config [--package <name>] <in> <out> [key=value...]` (`--package` must come first), `tag-prefix <config> <package>`, `release-changelog <file> <version> <date>`, `pr-prefix [config [branch package]]`. Package names must match `[A-Za-z0-9_-]+`; the default tag template is `{{ package }}-v{{ version }}`; a member without `version` counts as 0.0.0 and unpublishable; member globs use Go's `filepath.Glob` (`**` acts as `*`).
- PR 1 will land somewhat over 1000 code lines: T1–T3 alone are ~700 Go lines; the action steps follow.
- T8 (on `feat/release/changed-matrix`, c5ee6e8): `changed <Cargo.toml> <commit>` prints only `{"include":[…]}`; T9's action derives `any` from it. Warnings go to stderr as `::warning::`. A bad commit is an error; dependency order uses normal and build path dependencies (also via `[workspace.dependencies]`); a cycle among changed packages is an error.
- T4 (103c63c): the first-release fallback runs only with a package (no-package runs keep today's "nothing new to release" stop); a 0.0.0 package without `version` fails asking for one. The fallback creates the branch, sets the version, pushes, opens the PR, and only then closes older PRs with the same prefix (a failed run leaves the old PR in place); it does not apply `pr_labels`/`pr_draft`. Changelog promotion runs only with a package. With a package the tag prefix comes from the written one-package config unless `tag-prefix` is given. The ERR trap closes a known PR as today, or deletes a pushed fallback branch when no PR exists yet.
- Follow-up for review: `package` has no `inherits` field, so release-pr does not reject a package with `version.workspace = true`.
- T5 (4289819): without a package, decide keeps today's `git show "$BEFORE:$MANIFEST"` (identical commands), so fault 2 stays for package-less callers whose root manifest is added in the push; `version-at` is used only with a package. With a package: 0.0.0 skip first, an inheriting member is an error, a manifest missing at BEFORE warns and skips, `publish = false` skips. The graduation push retry also applies without a package: a rejected push used to fail the job and now retries (up to 3 times, redoing the graduation on the fresh head, erroring if the crate moved meanwhile); this is the one behaviour change without a package. An explicit `tag-prefix`/`changelog` wins over derivation. `dry-run` commits and rebases locally but never pushes, runs `release-plz release --dry-run`, and only reads GitHub releases; `published` reports what a real run would publish. A `manifest` given as an absolute path does not work with `package`.
- Review round 1 fixes (4ae8f25..be2c816): the package release-PR branch is now `<pr prefix>+<branch, escaped>/<package>/<timestamp>` (bytes outside `A-Za-z0-9.-` become `_XX`), not the `<config prefix><sanitised branch>/<package>/` form the Approach and open question 5 quote. The `+` cannot appear in a whole-project prefix, so neither form can be a prefix of the other, and `release/1.0` no longer collides with `release-1.0`. Changes without a package, accepted for security: no `--git-token` in argv (release-plz reads `GIT_TOKEN`); graduation fetch/push use a token-free URL with an env credential helper; the helper `config` call runs without the tokens; `dry-run` must be exactly `true` or `false`; a symlinked changelog or one outside the checkout is refused; a `pr_branch_prefix` or tag prefix outside `[A-Za-z0-9._/-]` (and ref-unsafe shapes) is refused, so a template like `{{ package }}@{{ version }}` no longer works; an output value with a line break fails. A `[workspace] # comment` header, which used to fail with a duplicate-table error, now works. `package <m> <n> inherits` added; release-pr and publish refuse an inheriting package, check still checks its version. `graduate-changelog` promotes Unreleased only with `--promote`, which publish passes only with a package.
- Owner decisions on the review: Q34, keep the local harnesses as a CI script plus one real Actions run before `v1` moves; Q35, ship as v1.2.0 moving `v1`, with release notes saying an explicit `tag-prefix: ""` now means `v` and that the graduation push retries.
- Review follow-up 1 fixes (e8a0ac2..8c8048b): owner decision (2026-12-19) that every repo uses release-plz-generated changelogs, so the README makes generated changelogs the norm for independent crates and hand-written ones (`changelog_update = false`, Unreleased promotion) an optional mode; release-flow leaves a generated changelog untouched. Changes without a package, accepted for security: the graduation credential helper is scoped to `credential.$GITHUB_SERVER_URL.helper`, answers only for that host, and fetch/push pass `--no-recurse-submodules` (`publish/github-git.sh`, sourced by decide and graduate); `GIT_TOKEN` reaches only `github_git`'s git, `release-plz release-pr` and `release-plz release`, `GH_TOKEN` only gh, `CARGO_REGISTRY_TOKEN` only `release-plz release`; an explicit `tag-prefix` input is checked like a config prefix (`check-prefix`). `fold-changelog`/`graduate-changelog` no longer copy link definitions into the stable section.
