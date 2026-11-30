package main

import (
	"strings"
	"testing"
)

func TestIsNewer(t *testing.T) {
	for _, tc := range []struct {
		current, next string
		want          bool
	}{
		{"0.0.0", "0.1.0-pre.1", true},
		{"0.1.0-pre.1", "0.1.0-pre.2", true},
		{"0.1.0-pre.2", "0.1.0-pre.10", true},
		{"0.1.0-pre.9", "0.1.0-rc.1", true},
		{"0.1.0-rc.1", "0.1.0", true},
		{"0.1.0", "0.1.0-rc.1", false},
		{"0.1.0", "0.1.0", false},
		{"0.1.0-pre.2", "0.1.0-pre.1", false},
		{"0.1.0", "0.1.1-alpha", true},
		{"0.1.0-alpha", "0.1.0-beta", true},
		{"0.1.0-alpha", "0.1.0-alpha.1", true},
		{"0.1.0-alpha.1", "0.1.0-alpha.beta", true},
		{"0.1.0-1", "0.1.0-alpha", true},
		{"0.9.0", "0.10.0", true},
		{"9.0.0", "10.0.0", true},
		{"99999999999999999999.0.0", "100000000000000000000.0.0", true},
	} {
		got, err := isNewer(tc.current, tc.next)
		if err != nil {
			t.Fatalf("%s -> %s: %v", tc.current, tc.next, err)
		}
		if got != tc.want {
			t.Errorf("%s -> %s: got %v, want %v", tc.current, tc.next, got, tc.want)
		}
	}
}

func TestParseVersionRejects(t *testing.T) {
	for _, v := range []string{"0.1", "v0.1.0", "01.0.0", "0.1.0-", "0.1.0-pre.01", "0.1.0+build", "0.1.0-pre..1", ""} {
		if _, err := parseVersion(v); err == nil {
			t.Errorf("%q: expected an error", v)
		}
	}
}

func TestNextPre(t *testing.T) {
	for _, tc := range []struct {
		name, core, pre string
		tags            []string
		want            string
	}{
		{"first", "0.2.0", "pre", nil, "0.2.0-pre.1"},
		{"after existing", "0.2.0", "pre", []string{"v0.2.0-pre.1", "v0.2.0-pre.2"}, "0.2.0-pre.3"},
		{"numeric order", "0.2.0", "pre", []string{"v0.2.0-pre.9", "v0.2.0-pre.10"}, "0.2.0-pre.11"},
		{"other labels and versions ignored", "0.2.0", "rc", []string{"v0.2.0-pre.4", "v0.1.0-rc.7", "v0.2.0-rc.x"}, "0.2.0-rc.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := nextPre(tc.core, tc.pre, "v", tc.tags)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestNextPreRejectsBadInput(t *testing.T) {
	for _, tc := range []struct{ core, pre string }{
		{"0.2.0-rc.1", "rc"}, {"0.2", "rc"}, {"v0.2.0", "rc"}, {"0.2.0", "rc1"}, {"0.2.0", ""}, {"0.2.0", "RC"},
	} {
		if _, err := nextPre(tc.core, tc.pre, "v", nil); err == nil {
			t.Errorf("%q %q: expected an error", tc.core, tc.pre)
		}
	}
}

func TestFinalVersion(t *testing.T) {
	for _, tc := range []struct {
		name, proposed, override, pre string
		tags                          []string
		want                          string
		notice                        bool
	}{
		{"first release takes the given version", "0.0.0", "0.1.0", "pre", nil, "0.1.0-pre.1", true},
		{"next pre-release of a proposed pre-release", "0.1.0-pre.2", "", "pre", []string{"v0.1.0-pre.1"}, "0.1.0-pre.2", false},
		{"the label can change", "0.1.0-pre.4", "", "rc", []string{"v0.1.0-pre.1", "v0.1.0-pre.3"}, "0.1.0-rc.1", false},
		{"stable from a pre-release proposal", "0.1.0-pre.4", "", "", []string{"v0.1.0-pre.3"}, "0.1.0", false},
		{"stable as proposed", "0.2.0", "", "", []string{"v0.1.0"}, "0.2.0", false},
		{"override of the proposal", "0.1.1", "0.2.0", "rc", []string{"v0.1.0"}, "0.2.0-rc.1", true},
		{"override equal to the proposal", "0.2.0", "0.2.0", "", []string{"v0.1.0"}, "0.2.0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, notice, err := finalVersion(tc.proposed, tc.override, tc.pre, "v", tc.tags)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
			if (notice != "") != tc.notice {
				t.Fatalf("notice %q; want one: %v", notice, tc.notice)
			}
		})
	}
}

func TestFinalVersionRejects(t *testing.T) {
	for _, tc := range []struct {
		name, proposed, override, pre string
		tags                          []string
		wantErr                       string
	}{
		{"never released and no version given", "0.0.0", "", "pre", nil, "never released"},
		{"0.0.0 given", "0.0.0", "0.0.0", "", nil, "never released"},
		{"stable already released", "0.2.0", "", "", []string{"v0.2.0"}, "already released"},
		{"pre-release of a released version", "0.2.0", "", "pre", []string{"v0.2.0"}, "pre-releases come before it"},
		{"override with a pre-release", "0.1.0", "0.2.0-rc.1", "", nil, "give the label as pre"},
		{"bad label", "0.1.0", "", "RC", nil, "not a pre-release label"},
		{"bad proposal", "0.1", "", "", nil, "release-plz proposed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := finalVersion(tc.proposed, tc.override, tc.pre, "v", tc.tags)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got %q, %v; want an error containing %q", got, err, tc.wantErr)
			}
		})
	}
}
