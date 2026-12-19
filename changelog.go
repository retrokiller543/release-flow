package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// release-plz writes a stable version's section from the commits since the last published version,
// which for a graduation is the last pre-release, so the section misses everything the pre-releases
// carried. foldChangelog copies the entries of every `## [<version>-<pre>]` section into the
// `## [<version>]` section, per heading (Added, Fixed, ...) and without duplicates. The pre-release
// sections stay as the history of each pre-release.

const noChanges = "No changes since the previous release."

type section struct {
	header string
	body   []string
}

// group is one `### ` heading of a section with its entries; an entry is a `- ` line together with
// the indented lines that continue it.
type group struct {
	heading string
	entries []string
}

func splitSections(lines []string) (head []string, sections []section) {
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "## "):
			sections = append(sections, section{header: line})
		case len(sections) > 0:
			sections[len(sections)-1].body = append(sections[len(sections)-1].body, line)
		default:
			head = append(head, line)
		}
	}

	return head, sections
}

// joinSections is the lines of a changelog with the sections after its head.
func joinSections(head []string, sections []section) []string {
	out := head
	for _, s := range sections {
		out = append(append(out, s.header), s.body...)
	}

	return out
}

// versionHeader matches the heading of the `## [<version>]` section.
func versionHeader(version string) *regexp.Regexp {
	return regexp.MustCompile(`^## \[` + regexp.QuoteMeta(version) + `\]`)
}

// newSectionAt is where a new version's section goes: below an `## [Unreleased]` first section,
// else first.
func newSectionAt(sections []section) int {
	if len(sections) > 0 && strings.HasPrefix(sections[0].header, "## [Unreleased]") {
		return 1
	}

	return 0
}

// parseBody splits a section body into its text before the first heading and its groups, in the
// order seen. Link definitions are left out: in the last section they are the file's footer, not
// part of an entry (see sectionLinks).
func parseBody(body []string) (intro []string, groups []group) {
	for _, line := range body {
		switch {
		case linkDefinition.MatchString(line):
			continue
		case strings.HasPrefix(line, "### "):
			groups = append(groups, group{heading: line})
		case len(groups) == 0:
			intro = append(intro, line)
		case strings.HasPrefix(line, "- "):
			g := &groups[len(groups)-1]
			g.entries = append(g.entries, line)
		case strings.TrimSpace(line) != "" && len(groups[len(groups)-1].entries) > 0:
			g := &groups[len(groups)-1]
			g.entries[len(g.entries)-1] += "\n" + line
		}
	}

	return intro, groups
}

func foldChangelog(text, version string) (string, error) {
	head, sections := splitSections(strings.Split(text, "\n"))
	stable := versionHeader(version)
	pre := regexp.MustCompile(`^## \[(` + regexp.QuoteMeta(version) + `-[^\]]+)\]`)

	target := slices.IndexFunc(sections, func(s section) bool { return stable.MatchString(s.header) })
	if target < 0 {
		return "", fmt.Errorf("no `## [%s]` section in the changelog", version)
	}

	var names []string
	var pres []section
	for _, s := range sections {
		if m := pre.FindStringSubmatch(s.header); m != nil {
			names = append(names, m[1])
			pres = append(pres, s)
		}
	}

	if len(pres) == 0 {
		return text, nil
	}

	intro, groups := parseBody(sections[target].body)
	for _, s := range pres {
		_, more := parseBody(s.body)
		for _, g := range more {
			i := slices.IndexFunc(groups, func(have group) bool { return have.heading == g.heading })
			if i < 0 {
				groups = append(groups, group{heading: g.heading})
				i = len(groups) - 1
			}

			for _, entry := range g.entries {
				if !slices.Contains(groups[i].entries, entry) {
					groups[i].entries = append(groups[i].entries, entry)
				}
			}
		}
	}

	// The changelog lists the newest pre-release first; the summary names them oldest first.
	slices.Reverse(names)
	body := []string{""}
	var kept []string
	for _, line := range intro {
		if trimmed := strings.TrimSpace(line); trimmed != "" && trimmed != noChanges {
			kept = append(kept, line)
		}
	}

	if len(kept) > 0 {
		body = append(append(body, kept...), "")
	}

	body = append(body, "Includes the changes of "+strings.Join(names, ", ")+".", "")
	for _, g := range groups {
		body = append(append(append(body, g.heading, ""), g.entries...), "")
	}

	if links := sectionLinks(sections[target].body); len(links) > 0 {
		body = append(append(body, links...), "")
	}

	sections[target].body = body

	return strings.TrimRight(strings.Join(joinSections(head, sections), "\n"), "\n") + "\n", nil
}

// graduateChangelog prepares the changelog of a pre-release that is merged into the default branch
// as its stable version. release-plz has written a `## [<version>]` section from the commits since
// the last pre-release, unless there were none; then one is inserted under `## [Unreleased]`,
// dated date. With promote (a changelog written by hand, see promoteUnreleased) it holds the
// `## [Unreleased]` entries, else the "no changes" text. The version's pre-release sections are
// then folded into it.
func graduateChangelog(text, version, date string, promote bool) (string, error) {
	head, sections := splitSections(strings.Split(text, "\n"))
	stable := versionHeader(version)

	if !slices.ContainsFunc(sections, func(s section) bool { return stable.MatchString(s.header) }) {
		if promote {
			var err error
			if text, err = promoteUnreleased(text, version, date); err != nil {
				return "", err
			}
		} else {
			added := section{header: "## [" + version + "] - " + date, body: []string{"", noChanges, ""}}
			sections = slices.Insert(sections, newSectionAt(sections), added)
			text = strings.Join(joinSections(head, sections), "\n")
		}
	}

	return foldChangelog(text, version)
}

// sectionNotes returns the body of the `## [<version>]` section, trimmed, as the notes of its
// GitHub release.
func sectionNotes(text, version string) (string, error) {
	_, sections := splitSections(strings.Split(text, "\n"))
	header := versionHeader(version)

	i := slices.IndexFunc(sections, func(s section) bool { return header.MatchString(s.header) })
	if i < 0 {
		return "", fmt.Errorf("no `## [%s]` section in the changelog", version)
	}

	return strings.TrimSpace(strings.Join(sections[i].body, "\n")) + "\n", nil
}

// A link reference definition such as `[Unreleased]: https://...`, which stays where it is.
var linkDefinition = regexp.MustCompile(`^\[[^\]]+\]:\s`)

// promoteUnreleased gives the version a `## [<version>] - <date>` section made of what the
// `## [Unreleased]` section holds, for changelogs written by hand: the Unreleased body moves into
// the new section, which sits just below an Unreleased section that stays, empty. An Unreleased
// section without entries, or none, gives the section the "no changes" text. Link definitions in
// Unreleased stay where they are; when Unreleased is the last section they are the file's footer
// and stay last, after the new section. A changelog that already has the version's section is
// returned as it is.
func promoteUnreleased(text, version, date string) (string, error) {
	head, sections := splitSections(strings.Split(text, "\n"))
	stable := versionHeader(version)
	if slices.ContainsFunc(sections, func(s section) bool { return stable.MatchString(s.header) }) {
		return text, nil
	}

	at := newSectionAt(sections)

	body := []string{"", noChanges, ""}
	var footer []string
	if at == 1 {
		var moved, kept []string
		for _, line := range sections[0].body {
			if linkDefinition.MatchString(line) {
				kept = append(kept, line)
			} else {
				moved = append(moved, line)
			}
		}

		content := trimBlankLines(moved)
		if len(content) > 0 {
			body = append(append([]string{""}, content...), "")
		}

		switch {
		case len(kept) > 0 && len(sections) == 1:
			// The links follow the new section, a blank line apart, and end the file as before.
			footer = kept
			if strings.HasSuffix(text, "\n") {
				footer = append(footer, "")
			}

			sections[0].body = []string{""}
		case len(content) > 0:
			sections[0].body = append([]string{""}, kept...)
		}
	}

	sections = slices.Insert(sections, at, section{header: "## [" + version + "] - " + date, body: body})

	return strings.Join(append(joinSections(head, sections), footer...), "\n"), nil
}

// sectionLinks returns the link definitions of a section body, which a rewritten body keeps last.
func sectionLinks(body []string) []string {
	var links []string
	for _, line := range body {
		if linkDefinition.MatchString(line) {
			links = append(links, line)
		}
	}

	return links
}

func trimBlankLines(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}

	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}

	return lines
}
