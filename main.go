// Command release-flow is the helper of the release-flow actions (see README.md).
//
//	version [Cargo.toml]                      print package.version, or else
//	                                          workspace.package.version
//	newer <current> <next>                    print true if next has higher semver
//	                                          precedence than current, else false
//	final <proposed> <version> <pre> <prefix> [tag...]
//	                                          print the version a release PR sets (see
//	                                          finalVersion); version and pre may be empty
//	fold-changelog <CHANGELOG.md> <version>   fold the version's pre-release sections into
//	                                          its own section
//	graduate-changelog [--promote] <CHANGELOG.md> <version> <date>
//	                                          make sure the stable version has a section
//	                                          (dated date; with --promote made of the
//	                                          Unreleased entries, as release-changelog does),
//	                                          then fold its pre-releases into it
//	release-changelog <CHANGELOG.md> <version> <date>
//	                                          for hand-written changelogs: move the
//	                                          `## [Unreleased]` entries into a new
//	                                          `## [<version>] - <date>` section; the "no
//	                                          changes" text when Unreleased is empty; nothing
//	                                          when the version has a section
//	notes <CHANGELOG.md> <version>            print the version's changelog section
//	config [--package <name>] <in> <out> [key=value...]
//	                                          write a release-plz config with [workspace]
//	                                          keys set; in may be empty. With --package the
//	                                          config releases only that package (release =
//	                                          false elsewhere, git_tag_name and
//	                                          git_release_name set when unset); a second run
//	                                          changes nothing
//	tag-prefix <config> <package>             print the package's tag prefix: git_tag_name
//	                                          of its [[package]] block, else of [workspace],
//	                                          else <package>-v, without the closing version;
//	                                          config may be empty
//	resolve <Cargo.toml> <config> <package> <changelog> <tag-prefix>
//	                                          print the changelog path, then the tag prefix, of
//	                                          a release: the given ones, else the package's
//	                                          (CHANGELOG.md in its directory, the config's
//	                                          git_tag_name for it), else CHANGELOG.md and v
//	                                          without a package; the config and every other
//	                                          argument may be empty
//	members <Cargo.toml>                      list the workspace's packages, one per line:
//	                                          name, version, publish (true/false), manifest
//	                                          (tab separated); a member's Cargo.toml works
//	package <Cargo.toml> <name> [field]       print a field of the workspace package name:
//	                                          manifest (default), dir, changelog, version,
//	                                          publish or inherits (true when its version is
//	                                          the workspace's); an unknown name lists the
//	                                          valid ones
//	virtual <Cargo.toml>                      print true for a workspace root without a
//	                                          [package], else false
//	version-at <commit> <Cargo.toml>          print the package version of the manifest at
//	                                          commit, or 0.0.0 when it does not exist there
//	changed <Cargo.toml> <commit>             print {"include":[{"package":name},...]}: the
//	                                          workspace packages whose own version differs
//	                                          from commit's, dependencies first; skips 0.0.0,
//	                                          publish = false and crates new since commit;
//	                                          fails on members inheriting the version
//	config-path [config]                      print the release-plz config to use: config, else
//	                                          release-plz.toml or .release-plz.toml in the
//	                                          working directory if present, else nothing
//	pr-prefix [release-plz.toml [branch package]]
//	                                          print the config's pr_branch_prefix, or
//	                                          release-plz's default release-plz-. With a
//	                                          branch and a package, print
//	                                          <prefix>+<branch, escaped>/<package>/, which no
//	                                          other package's or branch's prefix, nor a
//	                                          whole-project one, starts with
//	check-prefix <prefix>                     fail unless the prefix, a tag-prefix input, uses
//	                                          only A-Za-z0-9._/- and starts a valid ref name
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "release-flow:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: release-flow version|newer|final|fold-changelog|graduate-changelog|release-changelog|notes|config|tag-prefix|resolve|members|package|virtual|version-at|changed|config-path|pr-prefix|check-prefix ...")
	}

	switch cmd, rest := args[0], args[1:]; {
	case cmd == "version" && len(rest) <= 1:
		path := "Cargo.toml"
		if len(rest) == 1 {
			path = rest[0]
		}

		return printValue(packageVersion(path))

	case cmd == "newer" && len(rest) == 2:
		newer, err := isNewer(rest[0], rest[1])

		return printValue(strconv.FormatBool(newer), err)

	case cmd == "final" && len(rest) >= 4:
		v, notice, err := finalVersion(rest[0], rest[1], rest[2], rest[3], rest[4:])
		if notice != "" && err == nil {
			fmt.Fprintln(os.Stderr, "::notice::"+notice)
		}

		return printValue(v, err)

	case cmd == "fold-changelog" && len(rest) == 2:
		return editFile(rest[0], func(text string) (string, error) { return foldChangelog(text, rest[1]) })

	case cmd == "graduate-changelog" && len(rest) == 3:
		return editFile(rest[0], func(text string) (string, error) { return graduateChangelog(text, rest[1], rest[2], false) })

	case cmd == "graduate-changelog" && len(rest) == 4 && rest[0] == "--promote":
		return editFile(rest[1], func(text string) (string, error) { return graduateChangelog(text, rest[2], rest[3], true) })

	case cmd == "release-changelog" && len(rest) == 3:
		return editFile(rest[0], func(text string) (string, error) { return promoteUnreleased(text, rest[1], rest[2]) })

	case cmd == "notes" && len(rest) == 2:
		text, err := os.ReadFile(rest[0])
		if err != nil {
			return err
		}

		notes, err := sectionNotes(string(text), rest[1])
		if err != nil {
			return err
		}

		fmt.Print(notes)

		return nil

	case cmd == "config" && len(rest) >= 2:
		pkg := ""
		if rest[0] == "--package" {
			if len(rest) < 4 {
				return fmt.Errorf("usage: release-flow config [--package <name>] <in> <out> [key=value...]")
			}

			pkg, rest = rest[1], rest[2:]
		}

		return writePackageConfig(rest[0], rest[1], pkg, rest[2:])

	case cmd == "tag-prefix" && len(rest) == 2:
		return printValue(configTagPrefix(rest[0], rest[1]))

	case cmd == "resolve" && len(rest) == 5:
		return printValue(resolveInputs(rest[0], rest[1], rest[2], rest[3], rest[4]))

	case cmd == "members" && len(rest) == 1:
		members, err := workspaceMembers(rest[0])
		if err != nil {
			return err
		}

		for _, m := range members {
			fmt.Printf("%s\t%s\t%t\t%s\n", m.Name, m.Version, m.Publish, m.Manifest)
		}

		return nil

	case cmd == "package" && (len(rest) == 2 || len(rest) == 3):
		field := "manifest"
		if len(rest) == 3 {
			field = rest[2]
		}

		if err := checkPackageName(rest[1]); err != nil {
			return err
		}

		m, err := findMember(rest[0], rest[1])
		if err != nil {
			return err
		}

		return printValue(memberField(m, field))

	case cmd == "virtual" && len(rest) == 1:
		virtual, err := isVirtual(rest[0])

		return printValue(strconv.FormatBool(virtual), err)

	case cmd == "version-at" && len(rest) == 2:
		return printValue(versionAt(rest[0], rest[1]))

	case cmd == "changed" && len(rest) == 2:
		return printChanged(rest[0], rest[1])

	case cmd == "config-path" && len(rest) <= 1:
		return printValue(configPath(strings.Join(rest, "")), nil)

	case cmd == "pr-prefix" && (len(rest) <= 1 || len(rest) == 3):
		path := ""
		if len(rest) >= 1 {
			path = rest[0]
		}

		prefix, err := configPRBranchPrefix(path)
		if err == nil && len(rest) == 3 {
			prefix, err = packagePRPrefix(prefix, rest[1], rest[2])
		}

		return printValue(prefix, err)

	case cmd == "check-prefix" && len(rest) == 1:
		return checkRefPart("tag-prefix", rest[0])

	default:
		return fmt.Errorf("unknown command or wrong arguments: %q", args)
	}
}

// printValue prints v on a line, or returns err when there is one.
func printValue(v string, err error) error {
	if err != nil {
		return err
	}

	fmt.Println(v)

	return nil
}

// editFile rewrites a file in place through edit. It refuses a symlink, and a file that lies
// outside the working directory (the checkout), so a changelog in the repository can't point the
// write at another file of the runner.
func editFile(path string, edit func(string) (string, error)) error {
	if err := checkEditable(path); err != nil {
		return err
	}

	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	edited, err := edit(string(text))
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	return os.WriteFile(path, []byte(edited), 0o644)
}

// checkEditable fails for a path that is a symlink or, with its directories' symlinks resolved,
// lies outside the working directory.
func checkEditable(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}

	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symlink; release-flow edits only regular files", path)
	}

	wd, err := os.Getwd()
	if err != nil {
		return err
	}

	realWD, err := realAbs(wd)
	if err != nil {
		return err
	}

	realPath, err := realAbs(path)
	if err != nil {
		return err
	}

	if rel, err := filepath.Rel(realWD, realPath); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%s lies outside the working directory (at %s)", path, realPath)
	}

	return nil
}
