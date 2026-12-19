package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// setWorkspaceKeys returns a release-plz config with the given keys of its [workspace] table set,
// replacing any value they had. The actions run release-plz with such a copy, so a repository's
// own config needs none of the settings the flow depends on. A value of true or false is written
// as a boolean, anything else as a string.
func setWorkspaceKeys(text string, keys [][2]string) (string, error) {
	lines := splitLines(text)

	var settings []string
	var patterns []*regexp.Regexp
	for _, kv := range keys {
		key, value := kv[0], kv[1]
		if value != "true" && value != "false" {
			value = strconv.Quote(value)
		}
		settings = append(settings, key+" = "+value+"\n")
		patterns = append(patterns, regexp.MustCompile(`^\s*`+regexp.QuoteMeta(key)+`\s*=`))
	}

	header := -1
	inWorkspace := false
	var out []string
	for _, line := range lines {
		if m := tableHeader.FindStringSubmatch(line); m != nil {
			inWorkspace = !strings.HasPrefix(strings.TrimSpace(line), "[[") && strings.TrimSpace(m[1]) == "workspace"
			out = append(out, line)
			if inWorkspace {
				header = len(out)
				out = append(out, settings...)
			}
			continue
		}
		if inWorkspace && matchesAny(patterns, line) {
			continue
		}
		out = append(out, line)
	}

	if header < 0 {
		block := append([]string{"[workspace]\n"}, settings...)
		if len(out) > 0 {
			block = append(block, "\n")
		}
		out = append(block, out...)
	}

	result := strings.Join(out, "")
	var check map[string]any
	if _, err := toml.Decode(result, &check); err != nil {
		return "", fmt.Errorf("the release-plz config is not valid TOML after setting its keys: %w", err)
	}

	return result, nil
}

func matchesAny(patterns []*regexp.Regexp, line string) bool {
	for _, p := range patterns {
		if p.MatchString(line) {
			return true
		}
	}

	return false
}

// writeConfig reads the release-plz config at in (none when in is empty), sets the key=value
// pairs in its [workspace] table, and writes it to out.
func writeConfig(in, out string, pairs []string) error {
	return writePackageConfig(in, out, "", pairs)
}

// writePackageConfig is writeConfig for a config restricted to release the one package pkg (see
// onePackageConfig) before the pairs are set; pkg may be empty for no restriction.
func writePackageConfig(in, out, pkg string, pairs []string) error {
	var text []byte
	if in != "" {
		var err error
		if text, err = os.ReadFile(in); err != nil {
			return err
		}
	}

	var keys [][2]string
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || key == "" {
			return fmt.Errorf("%q is not key=value", pair)
		}
		keys = append(keys, [2]string{key, value})
	}

	if pkg != "" {
		restricted, err := onePackageConfig(string(text), pkg)
		if err != nil {
			return err
		}
		text = []byte(restricted)
	}

	config, err := setWorkspaceKeys(string(text), keys)
	if err != nil {
		return err
	}

	return os.WriteFile(out, []byte(config), 0o644)
}

// defaultPRBranchPrefix is release-plz's own default for pr_branch_prefix.
const defaultPRBranchPrefix = "release-plz-"

// prBranchPrefix returns the pr_branch_prefix a release-plz config sets in its [workspace] table,
// or release-plz's default when it sets none. The release PRs' branches start with it, so the
// actions name them after it and never publish from a branch that starts with it.
func prBranchPrefix(text string) (string, error) {
	var config struct {
		Workspace map[string]any `toml:"workspace"`
	}
	if _, err := toml.Decode(text, &config); err != nil {
		return "", err
	}

	value, ok := config.Workspace["pr_branch_prefix"]
	if !ok {
		return defaultPRBranchPrefix, nil
	}

	prefix, ok := value.(string)
	if !ok || prefix == "" {
		return "", fmt.Errorf("pr_branch_prefix must be a non-empty string, not %v", value)
	}
	if err := checkRefPart("pr_branch_prefix", prefix); err != nil {
		return "", err
	}

	return prefix, nil
}

// refPart is what the flow accepts in the parts of a branch or tag name it reads from a config:
// the actions write them to step outputs, git refspecs and commit messages.
var refPart = regexp.MustCompile(`^[A-Za-z0-9._/-]*$`)

// checkRefPart accepts the start of a branch or tag name made only of A-Za-z0-9._/- and shaped as
// git check-ref-format wants a ref: no `..`, `//`, `/.` or `.lock/`, and no leading `/`, `.` or
// `-` (which git would read as an option).
func checkRefPart(what, s string) error {
	switch {
	case !refPart.MatchString(s):
		return fmt.Errorf("%s %q may only use A-Za-z0-9._/-", what, s)
	case strings.Contains(s, ".."), strings.Contains(s, "//"), strings.Contains(s, "/."), strings.Contains(s, ".lock/"),
		strings.HasPrefix(s, "/"), strings.HasPrefix(s, "."), strings.HasPrefix(s, "-"):
		return fmt.Errorf("%s %q is not the start of a valid git ref name", what, s)
	}

	return nil
}

// configPRBranchPrefix reads prBranchPrefix from the config at path, or gives the default when
// path is empty (no config).
func configPRBranchPrefix(path string) (string, error) {
	if path == "" {
		return defaultPRBranchPrefix, nil
	}

	text, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	prefix, err := prBranchPrefix(string(text))
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}

	return prefix, nil
}

// packageName is what a Cargo package may be called; it is checked before a name is written into a
// config or a branch name.
var packageName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// A `{{ name }}` placeholder of a tag or release name template.
var placeholder = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)

// A template's closing version placeholder.
var versionSuffix = regexp.MustCompile(`\{\{\s*version\s*\}\}$`)

// releaseConfig is the part of a release-plz config the one-package rewrite decides on.
type releaseConfig struct {
	Workspace map[string]any   `toml:"workspace"`
	Package   []map[string]any `toml:"package"`
}

func parseReleaseConfig(text string) (releaseConfig, error) {
	var config releaseConfig
	if _, err := toml.Decode(text, &config); err != nil {
		return config, err
	}

	return config, nil
}

// find returns the index of the [[package]] block called name, or -1.
func (c releaseConfig) find(name string) int {
	return slices.IndexFunc(c.Package, func(p map[string]any) bool { return p["name"] == name })
}

// stringKey returns the string a key of the package block (when i >= 0) or else of the [workspace]
// table holds; ok is false when neither sets it. A key of another type is an error.
func (c releaseConfig) stringKey(i int, key string) (value string, ok bool, err error) {
	if i >= 0 {
		if v, set := c.Package[i][key]; set {
			s, isString := v.(string)
			if !isString {
				return "", false, fmt.Errorf("%s of package %v must be a string, not %v", key, c.Package[i]["name"], v)
			}
			return s, true, nil
		}
	}
	if v, set := c.Workspace[key]; set {
		s, isString := v.(string)
		if !isString {
			return "", false, fmt.Errorf("workspace %s must be a string, not %v", key, v)
		}
		return s, true, nil
	}

	return "", false, nil
}

// defaultTagTemplate is the tag name of a package of a workspace that has no git_tag_name.
const defaultTagTemplate = "{{ package }}-v{{ version }}"

// checkTagTemplate accepts a tag name template the flow can turn into a tag prefix: it ends in
// `{{ version }}`, has it only there, and uses no placeholder besides `package` and `version`.
func checkTagTemplate(template string) error {
	if !versionSuffix.MatchString(template) {
		return fmt.Errorf("git_tag_name %q must end in {{ version }}", template)
	}

	versions := 0
	for _, m := range placeholder.FindAllStringSubmatch(template, -1) {
		switch m[1] {
		case "version":
			versions++
		case "package":
		default:
			return fmt.Errorf("git_tag_name %q uses {{ %s }}; only {{ package }} and {{ version }} are supported", template, m[1])
		}
	}
	if versions != 1 {
		return fmt.Errorf("git_tag_name %q must use {{ version }} exactly once, at the end", template)
	}
	if strings.Contains(strings.ReplaceAll(strings.ReplaceAll(template, "{{", ""), "}}", ""), "{") {
		return fmt.Errorf("git_tag_name %q has a stray brace", template)
	}

	return nil
}

// tagPrefix returns the tag prefix of a package: its git_tag_name without the closing version,
// from the package's block, else the [workspace] table, else `<package>-v`.
func tagPrefix(text, pkg string) (string, error) {
	if !packageName.MatchString(pkg) {
		return "", fmt.Errorf("%q is not a package name", pkg)
	}
	config, err := parseReleaseConfig(text)
	if err != nil {
		return "", err
	}

	template, ok, err := config.stringKey(config.find(pkg), "git_tag_name")
	if err != nil {
		return "", err
	}
	if !ok {
		template = defaultTagTemplate
	}

	return templatePrefix(template, pkg)
}

// templatePrefix returns what a tag name template gives before the version for the package pkg,
// failing for a template the flow can't use or a prefix that is not safe in a ref name.
func templatePrefix(template, pkg string) (string, error) {
	if err := checkTagTemplate(template); err != nil {
		return "", err
	}

	prefix := placeholder.ReplaceAllString(versionSuffix.ReplaceAllString(template, ""), pkg)
	if err := checkRefPart("the tag prefix of git_tag_name "+strconv.Quote(template), prefix); err != nil {
		return "", err
	}

	return prefix, nil
}

// configTagPrefix reads tagPrefix from the config at path (none when path is empty).
func configTagPrefix(path, pkg string) (string, error) {
	var text []byte
	if path != "" {
		var err error
		if text, err = os.ReadFile(path); err != nil {
			return "", err
		}
	}

	prefix, err := tagPrefix(string(text), pkg)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}

	return prefix, nil
}

// onePackageConfig restricts a release-plz config to release only the package pkg: the [workspace]
// table gets `release = false`, `release` is dropped from every [[package]] block, and pkg's block
// (added when there is none) gets `release = true` plus, unless the config already names them at
// package or workspace level, a git_tag_name and a git_release_name. release-plz otherwise tags a
// workspace with one release-enabled package `v<version>`. The result is unchanged by a second
// run.
func onePackageConfig(text, pkg string) (string, error) {
	if !packageName.MatchString(pkg) {
		return "", fmt.Errorf("%q is not a package name", pkg)
	}
	config, err := parseReleaseConfig(text)
	if err != nil {
		return "", err
	}
	idx := config.find(pkg)

	tag, tagSet, err := config.stringKey(idx, "git_tag_name")
	if err != nil {
		return "", err
	}
	if !tagSet {
		tag = defaultTagTemplate
	}
	if _, err := templatePrefix(tag, pkg); err != nil {
		return "", err
	}
	if blocks := packageBlocks(text); blocks != len(config.Package) {
		return "", fmt.Errorf("the config lists %d packages but has %d [[package]] tables; write each package as a [[package]] table", len(config.Package), blocks)
	}
	_, releaseNameSet, err := config.stringKey(idx, "git_release_name")
	if err != nil {
		return "", err
	}

	added := []string{"release = true\n"}
	if !tagSet {
		added = append(added, "git_tag_name = "+strconv.Quote(tag)+"\n")
	}
	if !releaseNameSet {
		added = append(added, "git_release_name = "+strconv.Quote(tag)+"\n")
	}

	lines := splitLines(text)
	var out []string
	block, current := -1, -1
	for _, line := range lines {
		if m := tableHeader.FindStringSubmatch(line); m != nil {
			current = -1
			if strings.HasPrefix(strings.TrimSpace(line), "[[") && strings.TrimSpace(m[1]) == "package" {
				block++
				current = block
			}
			out = append(out, line)
			if current == idx && current >= 0 {
				out = append(out, added...)
			}
			continue
		}
		if current >= 0 && releaseKey.MatchString(line) {
			continue
		}
		out = append(out, line)
	}

	if idx < 0 {
		if len(out) > 0 {
			out = append(out, "\n")
		}
		out = append(out, "[[package]]\n")
		out = append(out, added...)
		out = append(out, "name = "+strconv.Quote(pkg)+"\n")
	}

	result, err := setWorkspaceKeys(strings.Join(out, ""), [][2]string{{"release", "false"}})
	if err != nil {
		return "", err
	}
	if err := checkReleasesOnly(result, pkg); err != nil {
		return "", fmt.Errorf("the one-package config is wrong, please report it: %w\n%s", err, result)
	}

	return result, nil
}

// A `release` key, bare or quoted.
var releaseKey = regexp.MustCompile(`^\s*(release|"release"|'release')\s*=`)

// packageBlocks counts the [[package]] headers of a config.
func packageBlocks(text string) int {
	n := 0
	for _, line := range splitLines(text) {
		if m := tableHeader.FindStringSubmatch(line); m != nil && strings.HasPrefix(strings.TrimSpace(line), "[[") && m[1] == "package" {
			n++
		}
	}

	return n
}

// checkReleasesOnly fails unless the config releases exactly the package pkg: the [workspace] table
// has release = false, pkg's block release = true, and no other block turns release back on.
func checkReleasesOnly(text, pkg string) error {
	config, err := parseReleaseConfig(text)
	if err != nil {
		return err
	}
	if config.Workspace["release"] != false {
		return fmt.Errorf("[workspace] release is %v, not false", config.Workspace["release"])
	}

	found := 0
	for _, p := range config.Package {
		switch {
		case p["name"] == pkg && p["release"] == true:
			found++
		case p["name"] == pkg:
			return fmt.Errorf("package %s has release = %v, not true", pkg, p["release"])
		case p["release"] != nil && p["release"] != false:
			return fmt.Errorf("package %v has release = %v besides %s", p["name"], p["release"], pkg)
		}
	}
	if found != 1 {
		return fmt.Errorf("%d [[package]] blocks release %s, not 1", found, pkg)
	}

	return nil
}

// splitLines splits text into lines that keep their newline, the last one gaining one.
func splitLines(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > 0 && !strings.HasSuffix(lines[len(lines)-1], "\n") {
		lines[len(lines)-1] += "\n"
	}

	return lines
}

// packagePRPrefix is the branch prefix of one package's release PRs on a base branch:
// `<prefix>+<branch, escaped>/<package>/`. The escaping keeps A-Za-z0-9.- and writes every other
// byte, `_` included, as `_XX` (hex), so two branches never escape alike.
//
// No prefix of the flow is a prefix of another's:
//   - A whole-project prefix is `<prefix><branch, sanitised>-`, and after `<prefix>` holds only
//     A-Za-z0-9._-. A package prefix has `+` right after `<prefix>`, which the whole-project one
//     can't have there, so neither starts with the other, whichever the two branches.
//   - Two package prefixes: the escaped branch holds no `/`, so one starts with the other only when
//     the escaped branches are equal, so the branches are; a package name holds no `/` either, so
//     then the packages are equal too.
func packagePRPrefix(prefix, branch, pkg string) (string, error) {
	if !packageName.MatchString(pkg) {
		return "", fmt.Errorf("%q is not a package name", pkg)
	}
	if branch == "" {
		return "", fmt.Errorf("the branch is empty")
	}

	var escaped strings.Builder
	for _, b := range []byte(branch) {
		if b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '.' || b == '-' {
			escaped.WriteByte(b)
		} else {
			fmt.Fprintf(&escaped, "_%02X", b)
		}
	}

	return prefix + "+" + escaped.String() + "/" + pkg + "/", nil
}
