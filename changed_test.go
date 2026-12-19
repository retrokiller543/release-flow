package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// repoAt commits files in a new temporary git repository, makes it the working directory, and
// returns the commit and a function that applies later edits to the working tree.
func repoAt(t *testing.T, files map[string]string) (string, func(map[string]string)) {
	t.Helper()
	dir := writeTree(t, files)
	git := gitIn(t, dir)
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "before")
	before := git("rev-parse", "HEAD")
	t.Chdir(dir)

	return before, func(edits map[string]string) {
		t.Helper()
		for name, content := range edits {
			if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// changedNames runs changedPackages in the working directory against before and returns the
// package names of the matrix and the warnings.
func changedNames(t *testing.T, before string) ([]string, []string, error) {
	t.Helper()
	var warnings []string
	matrix, err := changedPackages("Cargo.toml", before, func(msg string) { warnings = append(warnings, msg) })
	names := []string{}
	for _, e := range matrix.Include {
		names = append(names, e.Package)
	}

	return names, warnings, err
}

const wsRoot = "[workspace]\nmembers = [\"crates/*\"]\n"

func TestChangedBumpedAndAdded(t *testing.T) {
	before, edit := repoAt(t, map[string]string{
		"Cargo.toml":          wsRoot,
		"crates/a/Cargo.toml": crate("a", `version = "0.1.0"`),
		"crates/b/Cargo.toml": crate("b", `version = "0.2.0"`),
		"crates/p/Cargo.toml": crate("p", `version = "0.1.0"`+"\npublish = false"),
	})
	edit(map[string]string{
		"crates/a/Cargo.toml":   crate("a", `version = "0.1.1"`),
		"crates/p/Cargo.toml":   crate("p", `version = "0.2.0"`+"\npublish = false"),
		"crates/new/Cargo.toml": crate("new", `version = "0.0.0"`),
	})

	got, warnings, err := changedNames(t, before)
	if err != nil || !slices.Equal(got, []string{"a"}) || len(warnings) != 0 {
		t.Fatalf("got %q, %q, %v; want [a] without warnings", got, warnings, err)
	}
}

func TestChangedAddedAtNonZero(t *testing.T) {
	before, edit := repoAt(t, map[string]string{
		"Cargo.toml":          wsRoot,
		"crates/a/Cargo.toml": crate("a", `version = "0.1.0"`),
	})
	edit(map[string]string{"crates/late/Cargo.toml": crate("late", `version = "0.1.0"`)})

	got, warnings, err := changedNames(t, before)
	if err != nil || len(got) != 0 || len(warnings) != 1 || !strings.Contains(warnings[0], "late") {
		t.Fatalf("got %q, %q, %v; want nothing and one warning naming late", got, warnings, err)
	}
}

func TestChangedInheritingMemberFails(t *testing.T) {
	before, _ := repoAt(t, map[string]string{
		"Cargo.toml":          wsRoot + "\n[workspace.package]\nversion = \"0.1.0\"\n",
		"crates/a/Cargo.toml": crate("a", "version.workspace = true"),
	})

	if _, _, err := changedNames(t, before); err == nil || !strings.Contains(err.Error(), "lockstep") {
		t.Fatalf("got %v; want a lockstep error", err)
	}
}

// The dev dependency of mid on zzz does not order them; ties go by name.
func TestChangedDependencyOrder(t *testing.T) {
	dep := func(name, version, deps string) string {
		return crate(name, `version = "`+version+`"`) + "\n" + deps
	}
	before, edit := repoAt(t, map[string]string{
		"Cargo.toml":            "[workspace]\nmembers = [\"crates/*\"]\n\n[workspace.dependencies]\nlow = { path = \"crates/low\" }\n",
		"crates/aaa/Cargo.toml": dep("aaa", "0.1.0", "[dependencies]\nmid = { path = \"../mid\" }\n"),
		"crates/mid/Cargo.toml": dep("mid", "0.1.0", "[dependencies]\nlow.workspace = true\n\n[dev-dependencies]\nzzz = { path = \"../zzz\" }\n"),
		"crates/low/Cargo.toml": dep("low", "0.1.0", ""),
		"crates/zzz/Cargo.toml": dep("zzz", "0.1.0", ""),
		"crates/bbb/Cargo.toml": dep("bbb", "0.1.0", ""),
	})
	edit(map[string]string{
		"crates/aaa/Cargo.toml": dep("aaa", "0.2.0", "[dependencies]\nmid = { path = \"../mid\" }\n"),
		"crates/mid/Cargo.toml": dep("mid", "0.2.0", "[dependencies]\nlow.workspace = true\n\n[dev-dependencies]\nzzz = { path = \"../zzz\" }\n"),
		"crates/low/Cargo.toml": dep("low", "0.2.0", ""),
		"crates/zzz/Cargo.toml": dep("zzz", "0.2.0", ""),
		"crates/bbb/Cargo.toml": dep("bbb", "0.2.0", ""),
	})

	got, _, err := changedNames(t, before)
	want := []string{"bbb", "low", "mid", "aaa", "zzz"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

func TestChangedNothingChanged(t *testing.T) {
	before, _ := repoAt(t, map[string]string{
		"Cargo.toml":          wsRoot,
		"crates/a/Cargo.toml": crate("a", `version = "0.1.0"`),
	})

	got, _, err := changedNames(t, before)
	if err != nil || len(got) != 0 {
		t.Fatalf("got %q, %v; want nothing", got, err)
	}

	matrix, _ := changedPackages("Cargo.toml", before, func(string) {})
	out, _ := json.Marshal(matrix)
	if string(out) != `{"include":[]}` {
		t.Fatalf("got %s; want {\"include\":[]}", out)
	}
}

func TestChangedRootPackageAndRun(t *testing.T) {
	before, edit := repoAt(t, map[string]string{
		"Cargo.toml":     crate("root", `version = "1.0.0"`) + "\n[workspace]\nmembers = [\"sub\"]\n",
		"sub/Cargo.toml": crate("sub", `version = "0.1.0"`),
	})
	edit(map[string]string{"Cargo.toml": crate("root", `version = "1.1.0"`) + "\n[workspace]\nmembers = [\"sub\"]\n"})

	got, _, err := changedNames(t, before)
	if err != nil || !slices.Equal(got, []string{"root"}) {
		t.Fatalf("got %q, %v; want [root]", got, err)
	}

	if err := run([]string{"changed", "Cargo.toml", before}); err != nil {
		t.Errorf("run changed: %v", err)
	}

	if err := run([]string{"changed", "Cargo.toml", "deadbeefdeadbeef"}); err == nil {
		t.Error("a bad commit succeeded")
	}
}

func TestChangedSkipsUnpublishableInheritingMember(t *testing.T) {
	before, edit := repoAt(t, map[string]string{
		"Cargo.toml":          wsRoot + "\n[workspace.package]\nversion = \"0.1.0\"\n",
		"crates/a/Cargo.toml": crate("a", `version = "0.1.0"`),
		"crates/p/Cargo.toml": crate("p", "version.workspace = true\npublish = false"),
	})
	edit(map[string]string{"crates/a/Cargo.toml": crate("a", `version = "0.1.1"`)})

	got, warnings, err := changedNames(t, before)
	if err != nil || !slices.Equal(got, []string{"a"}) || len(warnings) != 0 {
		t.Fatalf("got %q, %q, %v; want [a] without warnings", got, warnings, err)
	}
}

func TestChangedFromWorkspaceVersionToOwn(t *testing.T) {
	lockstep := map[string]string{
		"Cargo.toml":          wsRoot + "\n[workspace.package]\nversion = \"0.1.0\"\n",
		"crates/a/Cargo.toml": crate("a", "version.workspace = true"),
	}
	for _, tc := range []struct {
		name, version string
		want          []string
	}{
		{"bumped", "0.2.0", []string{"a"}},
		{"same", "0.1.0", []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, edit := repoAt(t, lockstep)
			edit(map[string]string{
				"Cargo.toml":          wsRoot,
				"crates/a/Cargo.toml": crate("a", `version = "`+tc.version+`"`),
			})

			got, warnings, err := changedNames(t, before)
			if err != nil || !slices.Equal(got, tc.want) || len(warnings) != 0 {
				t.Fatalf("got %q, %q, %v; want %q without warnings", got, warnings, err, tc.want)
			}
		})
	}
}

func TestChangedWithoutAnyVersionBeforeWarns(t *testing.T) {
	before, edit := repoAt(t, map[string]string{
		"Cargo.toml":          wsRoot,
		"crates/a/Cargo.toml": crate("a", "version.workspace = true"),
	})
	edit(map[string]string{"crates/a/Cargo.toml": crate("a", `version = "0.2.0"`)})

	got, warnings, err := changedNames(t, before)
	if err != nil || len(got) != 0 || len(warnings) != 1 || !strings.Contains(warnings[0], "no version") {
		t.Fatalf("got %q, %q, %v; want nothing and one warning", got, warnings, err)
	}
}

func TestChangedRefusesManifestOutsideWorkingDirectory(t *testing.T) {
	before, _ := repoAt(t, map[string]string{
		"Cargo.toml":          wsRoot,
		"crates/a/Cargo.toml": crate("a", `version = "0.1.0"`),
	})
	abs, err := filepath.Abs("Cargo.toml")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := changedPackages(abs, before, func(string) {}); err == nil || !strings.Contains(err.Error(), "not below the working directory") {
		t.Fatalf("absolute: got %v; want a not-below-the-working-directory error", err)
	}

	t.Chdir("crates")
	if _, err := changedPackages("../Cargo.toml", before, func(string) {}); err == nil || !strings.Contains(err.Error(), "not below the working directory") {
		t.Fatalf("..: got %v; want a not-below-the-working-directory error", err)
	}
}

func TestChangedFromNoVersionBeforeCountsAsZero(t *testing.T) {
	before, edit := repoAt(t, map[string]string{
		"Cargo.toml":          wsRoot,
		"crates/a/Cargo.toml": crate("a", ""),
	})
	edit(map[string]string{"crates/a/Cargo.toml": crate("a", `version = "0.1.0"`)})

	got, warnings, err := changedNames(t, before)
	if err != nil || !slices.Equal(got, []string{"a"}) || len(warnings) != 0 {
		t.Fatalf("got %q, %q, %v; want a without warnings", got, warnings, err)
	}
}

func TestChangedWorkspaceVersionThatIsNotAStringFails(t *testing.T) {
	before, edit := repoAt(t, map[string]string{
		"Cargo.toml":          wsRoot + "\n[workspace.package]\nversion = 1\n",
		"crates/a/Cargo.toml": crate("a", "version.workspace = true"),
	})
	edit(map[string]string{
		"Cargo.toml":          wsRoot,
		"crates/a/Cargo.toml": crate("a", `version = "0.2.0"`),
	})

	if _, _, err := changedNames(t, before); err == nil || !strings.Contains(err.Error(), "Cargo.toml: workspace.package.version must be a string") {
		t.Fatalf("got %v; want an error naming the file", err)
	}
}
