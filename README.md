# release-flow

GitHub Actions for releasing Rust crates to crates.io with
[release-plz](https://release-plz.dev), with pre-releases (`0.1.0-pre.1`, `0.1.0-rc.2`) that are
tried out on a branch before the stable version reaches the default branch. They work for a single
crate, for a workspace released in lockstep, and for a workspace whose crates release independently,
one `package` at a time.

## The flow

- **Release PRs, by hand.** Run the repository's release workflow on any branch. release-plz opens
  a release PR **into that branch**, with the next version (from the conventional commits and
  `cargo-semver-checks`) and its changelog. The action then gives the PR its exact version:
  - `version` replaces release-plz's `X.Y.Z` when the next version is known (the first release of a
    project at `0.0.0` needs it);
  - `pre` appends `-<pre>.<n>`, with `n` counted from the tags. Leave it empty for a stable release.
    A stable release also folds the changelog sections of its pre-releases into its own, which
    stay as their history.

  If there is nothing new to release, the run fails.
- **Publishing, when a push changes the version.** Merging the release PR is that push. Pushes to
  a release PR's own branch never publish: `publish` knows them by the config's `pr_branch_prefix`
  (release-plz's default `release-plz-` without one).
  - A pre-release publishes from the branch it was merged into, as a GitHub pre-release. The
    branch keeps every pre-release's version commit and changelog section.
  - A stable version publishes only from the default branch. Merge a release branch into it as it
    is, at its last pre-release: `publish` then does what a stable release PR would. release-plz
    writes the changelog of the commits since that pre-release, the version becomes its stable
    `X.Y.Z`, and the pre-releases' changelog sections are folded into its section. That commit
    (`chore: release <version>`, or `chore: release <package>-v<version>` for one package of a
    workspace) goes onto the default branch and is published. A stable release
    PR can still be merged on the release branch first, or opened straight into the default
    branch for a quick patch.
  - The default branch holds a pre-release only for the push that merges it. `check` says on the
    pull request which stable version merging it releases.
- **Only releases start a run.** The example workflow below triggers on pushes to the default
  branch and `release/**` only, and on a release branch runs `publish` only for a release PR's
  squash commit, which keeps the PR's `chore: release <version>` (or `chore: release
  <package>-v<version>`) title. Changing `Cargo.toml`
  anywhere else (a new dependency, say) starts no job. Keep that title when merging a release PR.
- **`0.0.0` means never released.** Start a new project at `0.0.0`; it is never published, and the
  first release PR takes the first version from `version`.

A failed publish can be rerun: release-plz skips the crates already on crates.io, and `publish`
creates the GitHub release if it is missing. Rerunning a pre-release's merge into the default
branch finds the stable version's commit that the first run pushed and publishes that again.

## Release branches

Name a release branch after what the release is about, not its version: `release/stable-api`,
`release/upwell`. The version is release-plz's to propose, and may not be known when the branch is
cut. Each release gets its own branch, which is done once its stable version reaches the default
branch.

Merge pull requests, release branches included, by squash (or rebase), never with a merge
commit. The pre-releases stay in the history through their tags, which keep their commits, and
their changelog sections are folded into the stable version's when the branch reaches the default
branch.

## Example: a first release

1. Create `release/stable-api` from the default branch, and point the release's work at it.
2. Run *Release* on `release/stable-api` with `version: 0.1.0`, `pre: pre`. Merge the PR it
   opens: `0.1.0-pre.1` is published.
3. More work lands on the branch. Run *Release* with `pre: pre` for `0.1.0-pre.2`, and so on, and
   with `pre: rc` once a build could ship as is.
4. Squash-merge `release/stable-api` into the default branch: `0.1.0` is set there and published.

## Setup

Secrets:

- `CARGO_REGISTRY_TOKEN`: a crates.io token with `publish-new` and `publish-update`.
- `RELEASE_PLZ_TOKEN`: a fine-grained token with *Contents* and *Pull requests*: read and write. It
  pushes the release PR's branch and opens the PR; pushes and PRs made with the built-in
  `GITHUB_TOKEN` don't trigger CI.

`publish` pushes the stable version's commit to the default branch with the `github-token` it is
given (the built-in `GITHUB_TOKEN` with *Contents: write* in the example). If the default branch is
protected, let that token push to it.

`.github/workflows/release.yaml`:

```yaml
name: Release

on:
  push:
    branches: [master, "release/**"] # the default branch and the release branches
    paths: [Cargo.toml] # where the version lives
  workflow_dispatch:
    inputs:
      pre:
        description: "Pre-release label (pre, rc, ...): publishes X.Y.Z-<label>.<n>. Empty for a stable release."
        default: pre
        type: string
      version:
        description: "X.Y.Z, when you know it; empty lets release-plz choose"
        default: ""
        type: string

jobs:
  # Release merges only: anything on the default branch, a release PR's squash commit elsewhere.
  publish:
    if: >-
      github.event_name == 'push' &&
      (github.ref_name == github.event.repository.default_branch ||
       startsWith(github.event.head_commit.message, 'chore: release '))
    runs-on: ubuntu-latest
    permissions:
      contents: write
    concurrency:
      group: publish-${{ github.ref }}
      cancel-in-progress: false
    steps:
      - uses: actions/checkout@v5
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: dtolnay/rust-toolchain@stable
      - uses: retrokiller543/release-flow/publish@v1
        with:
          github-token: ${{ secrets.GITHUB_TOKEN }}
          cargo-registry-token: ${{ secrets.CARGO_REGISTRY_TOKEN }}

  release-pr:
    if: github.event_name == 'workflow_dispatch'
    runs-on: ubuntu-latest
    concurrency:
      group: release-pr-${{ github.ref }}
      cancel-in-progress: false
    steps:
      - uses: actions/checkout@v5
        with:
          fetch-depth: 0
          token: ${{ secrets.RELEASE_PLZ_TOKEN }}
      - uses: dtolnay/rust-toolchain@stable
      - uses: retrokiller543/release-flow/release-pr@v1
        with:
          pre: ${{ inputs.pre }}
          version: ${{ inputs.version }}
          github-token: ${{ secrets.RELEASE_PLZ_TOKEN }}
```

In CI, on pull requests (and pushes to the default branch):

```yaml
  version:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v5
      - uses: retrokiller543/release-flow/check@v1
```

`release-plz.toml` is optional. The actions set the keys the flow depends on in a copy of it:
`release_always = true` to publish, and a `pr_branch_prefix` per base branch (the configured one
plus the branch's name), because release-plz finds its open release PRs by branch prefix alone.
Settings worth knowing:

- `git_tag_name = "v{{ version }}"` matches the `tag-prefix` of `v` that applies without a
  `package`. In a workspace, also set `git_release_name = "v{{ version }}"` on the crate that owns
  the tag: release-plz names the GitHub release `{{ package }}-v{{ version }}` by default there.
- `git_release_type = "auto"` makes a pre-release a GitHub pre-release.
- A workspace released in lockstep puts its crates in one `version_group`, with one changelog and
  one tag. Exact pins of path dependencies in `[workspace.dependencies]` (`version = "=0.1.0"`)
  move with the version.
- Path dependencies between the crates that are only dev-dependencies should have no version
  (`{ path = "../x" }`, not `{ workspace = true }` with an exact pin): cargo then drops them on
  publish. With a version, cargo needs that crate on crates.io first, but release-plz orders the
  crates by their normal dependencies only.
- In such a workspace, give only the crate that owns the tag `git_tag_name = "v{{ version }}"`,
  and the rest a name of their own that is never created, such as
  `git_tag_name = "{{ package }}-v{{ version }}"` at the workspace level. `release-plz release`
  skips a crate whose tag exists before it asks crates.io, so with one shared name, rerunning a
  partial publish would skip the crates that were still missing.

## Workspaces whose crates release independently

When a workspace's crates have their own versions, changelogs and tags, give `package` to
`release-pr`, `publish` and `check`: each run then releases that one crate and nothing else. Without
`package` the actions release the whole project, as above.

One root `release-plz.toml` is enough, or none. For the chosen package release-flow writes the
one-crate config in its copy: `[workspace] release = false`, and `release = true` plus the tag and
release names on the package.

- **Tags and names.** Tags are `<package>-vX.Y.Z`. Release-PR branches are
  `<pr prefix>+<branch>/<package>/<timestamp>`, the branch escaped (`release/a` becomes
  `release_2Fa`), and the PR title is `chore: release <package>-vX.Y.Z`. Leave `tag-prefix`
  empty: it is then the config's `git_tag_name` prefix for the package, or `<package>-v`.
- **Changelogs.** release-plz writes each crate's `CHANGELOG.md` from its conventional commits
  (`changelog_update`, on by default), as without `package`: the release PR gets the version's
  section from release-plz, renamed to the exact version when release-flow sets one, and a stable
  release folds in the sections of its pre-releases. release-flow adds nothing else to it.
- **Hand-written changelogs, optionally.** With `changelog_update = false` for a crate, its
  changelog is kept by hand under `## [Unreleased]`, and release-flow moves those entries into
  `## [X.Y.Z] - <date>` on the release PR (and on a graduation). A changelog that already has the
  version's section, as a generated one does, is left alone.
- **First release.** A crate at `0.0.0` needs `version`. With a generated changelog, release-plz
  opens that PR as for any release. With a hand-written one, release-plz has nothing to propose,
  so release-flow opens it, without the config's `pr_labels` and `pr_draft`, and closes the older
  open first-release PRs of that crate into the same branch, deleting their branches.
  New crates must start at `0.0.0`: one added at another version is skipped with a warning.
- **What is skipped or refused.** A member with `publish = false` is skipped. `release-pr` and
  `publish` refuse a `package` that inherits the workspace version (`version.workspace = true`):
  release those in lockstep, without `package`. `check` checks its version like any other. A
  `manifest` must be a relative path, members must lie inside the workspace, and a changelog
  release-flow edits must be a regular file (not a symlink) inside the checkout.
- **Graduation.** Crates graduating from the same push race to push to the default branch; the
  push is retried (up to 3 times) on the fresh head.

A workflow that publishes the crates a push released. The `changed` action lists them, and `publish`
runs once per crate, one at a time, dependencies first. The release PR takes the crate as a
free-text input:

```yaml
name: Release

on:
  push:
    branches: [master, "release/**"]
    paths: ["**/Cargo.toml"] # where the versions live
  workflow_dispatch:
    inputs:
      package:
        description: "The crate to release"
        type: string
      pre:
        description: "Pre-release label (pre, rc, ...). Empty for a stable release."
        default: pre
        type: string
      version:
        description: "X.Y.Z, when you know it; empty lets release-plz choose"
        default: ""
        type: string

jobs:
  changed:
    if: >-
      github.event_name == 'push' &&
      (github.ref_name == github.event.repository.default_branch ||
       startsWith(github.event.head_commit.message, 'chore: release '))
    runs-on: ubuntu-latest
    outputs:
      matrix: ${{ steps.changed.outputs.matrix }}
      any: ${{ steps.changed.outputs.any }}
    steps:
      - uses: actions/checkout@v5
        with:
          fetch-depth: 0
          persist-credentials: false
      - id: changed
        uses: retrokiller543/release-flow/changed@v1

  publish:
    needs: changed
    if: needs.changed.outputs.any == 'true'
    runs-on: ubuntu-latest
    permissions:
      contents: write
    strategy:
      fail-fast: false
      max-parallel: 1
      matrix: ${{ fromJSON(needs.changed.outputs.matrix) }}
    concurrency:
      group: publish-${{ matrix.package }}-${{ github.ref }}
      cancel-in-progress: false
    steps:
      - uses: actions/checkout@v5
        with:
          fetch-depth: 0
          persist-credentials: false
      - uses: dtolnay/rust-toolchain@stable
      - uses: retrokiller543/release-flow/publish@v1
        with:
          package: ${{ matrix.package }}
          github-token: ${{ secrets.GITHUB_TOKEN }}
          cargo-registry-token: ${{ secrets.CARGO_REGISTRY_TOKEN }}

  release-pr:
    if: github.event_name == 'workflow_dispatch'
    runs-on: ubuntu-latest
    concurrency:
      group: release-pr-${{ inputs.package }}-${{ github.ref }}
      cancel-in-progress: false
    steps:
      - uses: actions/checkout@v5
        with:
          fetch-depth: 0
          token: ${{ secrets.RELEASE_PLZ_TOKEN }}
      - uses: dtolnay/rust-toolchain@stable
      - uses: retrokiller543/release-flow/release-pr@v1
        with:
          package: ${{ inputs.package }}
          pre: ${{ inputs.pre }}
          version: ${{ inputs.version }}
          github-token: ${{ secrets.RELEASE_PLZ_TOKEN }}
```

To list the crates by hand instead, drop the `changed` job and give `publish` a
`strategy.matrix.package: [crate-a, crate-b]`; a crate with no version change then does nothing.

`check` takes `package` too, and the same job runs it for each crate in a matrix. Without `package`
it checks the root's version or, in a virtual workspace without `workspace.package.version`, every
publishable member's.

### Moving per-crate configs to one root `release-plz.toml`

A workspace that kept one config per crate (`.github/release-plz/<crate>.toml`, passed as `config`)
can keep them: release-flow applies the one-crate config on top, and applying it to a config that
already is one changes nothing. One root `release-plz.toml` is enough now, so the per-crate files
can go once their shared settings (`pr_branch_prefix`, `pr_labels`, changelog options) live there.
Drop `config` from the jobs when you do, or point it at the root file.

## Actions

| Action | Runs on | Does |
| --- | --- | --- |
| `release-pr` | `workflow_dispatch` | Opens the release PR into the current branch and sets its exact version. Inputs: `pre`, `version`, `package`, `github-token`. |
| `publish` | `push` | Publishes when the push changed the version; a pre-release merged into the default branch is released as its stable version. Inputs: `github-token`, `cargo-registry-token`, `package`, `dry-run`, `semver-checks`. |
| `changed` | `push` | Outputs the publish matrix of a push: the crates whose own version the push changed, dependencies first. Inputs: `manifest`, `config`, `before`. Outputs: `matrix` (`{"include":[{"package":"name"},...]}`), `any` (`true` or `false`). |
| `check` | `pull_request`, `push` | Fails when the version into the default branch is not `X.Y.Z` or `X.Y.Z-<pre>`, and says which stable version a pre-release becomes. Inputs: `package`. |

`release-pr` and `publish` also take `manifest` (`Cargo.toml`), `config`, `default-branch`,
`release-plz-version` (`0.4.3`) and `semver-checks` (`true`), and a `changelog` and `tag-prefix`
that default to empty. Without a `package` they resolve to `CHANGELOG.md` and `v`. With one,
`changelog` is `<member dir>/CHANGELOG.md` and `tag-prefix` is the config's `git_tag_name` prefix
for it, else `<package>-v`. An explicit value wins. A tag prefix, given or from the config, and the
config's `pr_branch_prefix` may only use `A-Za-z0-9._/-` and must start a valid git ref name; the
actions fail otherwise. `publish` also takes `github-release` (`true`: create the GitHub release
when release-plz didn't). `check` takes `manifest`, `package` (empty) and `default-branch`.
`default-branch` defaults to the repository's. See each `action.yml`.

`changed` takes `manifest` (`Cargo.toml`), `config` (empty: `release-plz.toml` or
`.release-plz.toml` if present) and `before` (the push's `github.event.before`). It needs a checkout
with `fetch-depth: 0`. It gives an empty matrix and `any` of `false` for anything but a push to an
existing branch that changes versions: other events, a new branch, a release PR's branch (the
config's `pr_branch_prefix`), and a commit before the push that cannot be fetched. A crate added at
`0.0.0` is not in it, one added at another version is skipped with a warning, and one that
inherits the workspace version is an error. It only narrows the list: each `publish` job still
decides for itself, with its own skips.

`dry-run: "true"` on `publish` does everything but upload to crates.io, push, and create tags and
GitHub releases, and says what it would have done; any value but `"true"` or `"false"` fails the
run. It commits and rebases locally, runs `release-plz release --dry-run` and only reads GitHub
releases. The outputs are what a real run would give.

The actions build a small Go helper from this repository (`main.go`), which reads
versions, picks the next pre-release, folds changelogs and reads and edits the
release-plz config. `go test ./...` runs its tests.

## Versions

Use `@v1`, which moves with every compatible release, or pin a `v1.x.y` tag or a commit.

## License

Licensed under either of [MIT](LICENSE-MIT) or [Apache-2.0](LICENSE-APACHE), at your option.
