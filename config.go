package main

import (
	"fmt"
	"os"
	"regexp"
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
	text, err := readOptional(in)
	if err != nil {
		return err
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

// configPath is the release-plz config the actions use: the given one, else release-plz.toml or
// .release-plz.toml in the working directory if there is one, else none.
func configPath(given string) string {
	if given != "" {
		return given
	}

	for _, name := range []string{"release-plz.toml", ".release-plz.toml"} {
		if info, err := os.Stat(name); err == nil && info.Mode().IsRegular() {
			return name
		}
	}

	return ""
}

// readOptional reads the file at path, or gives no text for an empty path.
func readOptional(path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}

	return os.ReadFile(path)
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
