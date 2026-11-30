package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A semver identifier of a pre-release: a number without leading zeros, or alphanumerics and
// hyphens with at least one non-digit.
const preIdent = `(?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)`

// A full semver version without the leading v and without build metadata, which crates.io ignores
// when comparing versions and this flow never sets.
var fullVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-(` + preIdent + `(?:\.` + preIdent + `)*))?$`)

// A pre-release label: lowercase letters only, so the counter after it is unambiguous.
var preLabel = regexp.MustCompile(`^[a-z]+$`)

// version is a parsed semver version: its three numbers and its pre-release identifiers.
type version struct {
	core [3]string
	pre  []string
}

func parseVersion(v string) (version, error) {
	m := fullVersion.FindStringSubmatch(v)
	if m == nil {
		return version{}, fmt.Errorf("%q is not a version like 0.1.0 or 0.1.0-pre.1", v)
	}

	parsed := version{core: [3]string{m[1], m[2], m[3]}}
	if m[4] != "" {
		parsed.pre = strings.Split(m[4], ".")
	}

	return parsed, nil
}

// isStable reports whether v is a full version without a pre-release.
func isStable(v string) bool {
	return fullVersion.MatchString(v) && !strings.Contains(v, "-")
}

// coreOf returns the X.Y.Z of a version, without its pre-release.
func coreOf(v string) string {
	core, _, _ := strings.Cut(v, "-")

	return core
}

// compareNumbers compares two decimal numbers without leading zeros, of any length.
func compareNumbers(a, b string) int {
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}

	return strings.Compare(a, b)
}

// isNumber reports whether a pre-release identifier is numeric, which orders it below any
// alphanumeric one.
func isNumber(ident string) bool {
	return ident != "" && strings.Trim(ident, "0123456789") == ""
}

// compareVersions orders by semver precedence: 0.1.0-pre.1 < 0.1.0-pre.2 < 0.1.0-rc.1 < 0.1.0.
func compareVersions(a, b version) int {
	for i := range 3 {
		if c := compareNumbers(a.core[i], b.core[i]); c != 0 {
			return c
		}
	}

	switch {
	case len(a.pre) == 0 && len(b.pre) == 0:
		return 0
	case len(a.pre) == 0:
		return 1
	case len(b.pre) == 0:
		return -1
	}

	for i := range min(len(a.pre), len(b.pre)) {
		x, y := a.pre[i], b.pre[i]
		xn, yn := isNumber(x), isNumber(y)
		var c int
		switch {
		case xn && yn:
			c = compareNumbers(x, y)
		case xn:
			c = -1
		case yn:
			c = 1
		default:
			c = strings.Compare(x, y)
		}
		if c != 0 {
			return c
		}
	}

	return compareNumbers(strconv.Itoa(len(a.pre)), strconv.Itoa(len(b.pre)))
}

// isNewer reports whether next has higher semver precedence than current.
func isNewer(current, next string) (bool, error) {
	c, err := parseVersion(current)
	if err != nil {
		return false, err
	}
	n, err := parseVersion(next)
	if err != nil {
		return false, err
	}

	return compareVersions(n, c) > 0, nil
}

// nextPre returns the next pre-release of core with the given label: <core>-<pre>.<n>, n one
// higher than the highest among the tags (<prefix><core>-<pre>.<n>), or 1. Other tags are ignored.
func nextPre(core, pre, prefix string, tags []string) (string, error) {
	if !isStable(core) {
		return "", fmt.Errorf("%q is not a version like 0.1.0", core)
	}
	if !preLabel.MatchString(pre) {
		return "", fmt.Errorf("%q is not a pre-release label like pre or rc", pre)
	}

	start := prefix + core + "-" + pre + "."
	highest := 0
	for _, tag := range tags {
		rest, ok := strings.CutPrefix(tag, start)
		if !ok {
			continue
		}
		if n, err := strconv.Atoi(rest); err == nil && n > highest {
			highest = n
		}
	}

	return fmt.Sprintf("%s-%s.%d", core, pre, highest+1), nil
}

// finalVersion picks the version a release PR sets. proposed is the version release-plz chose,
// override the X.Y.Z to use instead (empty to keep release-plz's), pre the pre-release label
// (empty for a stable release) and tags the repository's tags, each <prefix><version>.
//
// The version is the override's X.Y.Z, or else the proposal's, with -<pre>.<n> appended for a
// pre-release, n counted from the tags. 0.0.0 marks a never-released project and is never
// released itself, and a stable version that is already tagged cannot be released again. The
// notice, if any, says where the override departs from release-plz's proposal.
func finalVersion(proposed, override, pre, prefix string, tags []string) (final, notice string, err error) {
	if _, err := parseVersion(proposed); err != nil {
		return "", "", fmt.Errorf("release-plz proposed %w", err)
	}

	core := coreOf(proposed)
	if override != "" {
		if !isStable(override) {
			return "", "", fmt.Errorf("the version %q is not a version like 0.1.0; give the label as pre", override)
		}
		if override != core {
			notice = fmt.Sprintf("release-plz proposes %s; using %s", core, override)
		}
		core = override
	}

	if core == "0.0.0" {
		return "", "", fmt.Errorf("0.0.0 marks a project that was never released; give the first version, e.g. 0.1.0")
	}

	if slices.Contains(tags, prefix+core) {
		if pre == "" {
			return "", "", fmt.Errorf("%s%s is already released", prefix, core)
		}
		return "", "", fmt.Errorf("%s%s is already released, and its pre-releases come before it; give a later version", prefix, core)
	}

	if pre == "" {
		return core, notice, nil
	}

	final, err = nextPre(core, pre, prefix, tags)

	return final, notice, err
}
