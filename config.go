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
	lines := strings.SplitAfter(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) > 0 && !strings.HasSuffix(lines[len(lines)-1], "\n") {
		lines[len(lines)-1] += "\n"
	}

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

	config, err := setWorkspaceKeys(string(text), keys)
	if err != nil {
		return err
	}

	return os.WriteFile(out, []byte(config), 0o644)
}
