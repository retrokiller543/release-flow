package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPinWorkspaceDeps(t *testing.T) {
	manifest := `[workspace]
members = ["crates/*"]

[workspace.package]
version = "0.1.0"

[workspace.dependencies]
rupa-core = { path = "crates/rupa-core", version = "=0.1.0", default-features = false }
rupa-macros = { version = '=0.1.0', path = "crates/rupa-macros" }
rupa-upwell = { path = "crates/rupa-upwell" }
serde = { version = "1", features = ["derive"] }
exact-registry = { version = "=1.2.3" }
sha2 = "0.11"

[workspace.dependencies.rupa-sql]
version = "=0.1.0"
path = "crates/rupa-sql"

[workspace.dependencies.pinned-registry]
version = "=2.0.0"

[[package]]
name = "x"

[dependencies]
other = { path = "other", version = "=0.1.0" }
`
	want := strings.NewReplacer(
		`rupa-core", version = "=0.1.0"`, `rupa-core", version = "=0.1.0-pre.1"`,
		`rupa-macros = { version = '=0.1.0'`, `rupa-macros = { version = '=0.1.0-pre.1'`,
		"[workspace.dependencies.rupa-sql]\nversion = \"=0.1.0\"", "[workspace.dependencies.rupa-sql]\nversion = \"=0.1.0-pre.1\"",
	).Replace(manifest)

	got, err := pinWorkspaceDeps(manifest, "0.1.0-pre.1")

	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestPinWorkspaceDepsRejects(t *testing.T) {
	if _, err := pinWorkspaceDeps("[workspace.dependencies]\n", "v0.1.0"); err == nil {
		t.Fatal("expected an error for a bad version")
	}

	multiline := "[workspace.dependencies]\na = { path = \"a\", version = \"\"\"=0.1.0\"\"\" }\n"
	if _, err := pinWorkspaceDeps(multiline, "0.2.0"); err == nil || !strings.Contains(err.Error(), "a (=0.1.0)") {
		t.Fatalf("got %v; want the stale pin named", err)
	}
}

func TestPinFile(t *testing.T) {
	dir := t.TempDir()
	pinned := filepath.Join(dir, "pinned.toml")
	single := filepath.Join(dir, "single.toml")
	singleText := "[package]\nname = \"x\"\nversion = \"0.1.0\"\n\n[dependencies]\nsha2 = \"0.11\"\n"
	if err := os.WriteFile(pinned, []byte("[workspace.dependencies]\na = { path = \"a\", version = \"=0.1.0\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(single, []byte(singleText), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := run([]string{"pin", pinned, "0.2.0"}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"pin", single, "0.2.0"}); err != nil {
		t.Fatalf("a crate without pins: %v", err)
	}

	text, err := os.ReadFile(pinned)
	if err != nil || !strings.Contains(string(text), `version = "=0.2.0"`) {
		t.Fatalf("got %q, %v", text, err)
	}
	text, err = os.ReadFile(single)
	if err != nil || string(text) != singleText {
		t.Fatalf("a crate without pins changed: %q, %v", text, err)
	}
}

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
