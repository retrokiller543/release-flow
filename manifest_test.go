package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPackageVersion(t *testing.T) {
	for _, tc := range []struct {
		name, manifest, want string
		fails                bool
	}{
		{"plain", "[package]\nname = \"x\"\nversion = \"0.1.0\"\n", "0.1.0", false},
		{"inline comment", "[package]\nversion = \"0.1.0-pre.1\" # pre\n", "0.1.0-pre.1", false},
		{"workspace root", "[workspace]\nmembers = [\"crates/*\"]\n\n[workspace.package]\nversion = \"0.1.0\"\n", "0.1.0", false},
		{"package over workspace", "[package]\nversion = \"0.3.0\"\n\n[workspace.package]\nversion = \"0.1.0\"\n", "0.3.0", false},
		{"inherited package version", "[package]\nversion.workspace = true\n\n[workspace.package]\nversion = \"0.1.0\"\n", "0.1.0", false},
		{"no version", "[workspace]\n", "", true},
		{"not toml", "[package\n", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "Cargo.toml")
			if err := os.WriteFile(path, []byte(tc.manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := packageVersion(path)
			if tc.fails {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
