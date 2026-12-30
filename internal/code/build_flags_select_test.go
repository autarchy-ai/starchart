package code

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestSelectGoKeepsCallerInstallation uses a GOROOT that has no usable go command.
// The go command in PATH reads its standard library, so the selection must keep both.
func TestSelectGoKeepsCallerInstallation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the unusable go command uses a POSIX shell")
	}
	dir := goFlagsFixture(t)
	source := os.Getenv("GOROOT") // The go command sets this value for a test.
	t.Setenv("PATH", filepath.Join(source, "bin"))
	installGo(t, "GOFLAGS=")
	target := os.Getenv("GOROOT")
	replaceGoCommand(t, target)
	for range 2 { // A second selection changes nothing.
		if err := selectGo(t.Context(), dir); err != nil {
			t.Fatal(err)
		}
		if got := os.Getenv("GOROOT"); got != target {
			t.Errorf("GOROOT = %q, want %q", got, target)
		}
		if got, want := os.Getenv("PATH"), filepath.Join(source, "bin"); got != want {
			t.Errorf("PATH = %q, want %q", got, want)
		}
	}
	if _, err := Inspect(t.Context(), dir, false); err != nil {
		t.Error(err)
	}
}

// replaceGoCommand gives the installation a go command that always fails.
func replaceGoCommand(t *testing.T, installation string) {
	t.Helper()
	root, err := os.OpenRoot(installation)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	// The test user must be able to run the go command.
	if err := errors.Join(root.Remove("bin"), root.Mkdir("bin", 0o700), root.WriteFile("bin/go", []byte("#!/bin/sh\nexit 1\n"), 0o700)); err != nil {
		t.Fatal(err)
	}
}

// TestSelectGoKeepsSavedInstallation covers a GOROOT line in the settings file of the user.
// The direct go command uses its standard library, so the selection must not start its go command.
func TestSelectGoKeepsSavedInstallation(t *testing.T) {
	dir := goFlagsFixture(t)
	bin := filepath.Join(os.Getenv("GOROOT"), "bin")
	installGo(t, "GOFLAGS=")
	target := os.Getenv("GOROOT")
	replaceGoCommand(t, target)
	writeFiles(t, dir, map[string]string{"goenv": "GOROOT=" + target + "\n"})
	t.Setenv("GOENV", filepath.Join(dir, "goenv"))
	t.Setenv("GOROOT", "")
	t.Setenv("PATH", bin)
	if _, err := Inspect(t.Context(), dir, false); err != nil {
		t.Error(err)
	}
	if got := os.Getenv("PATH"); got != bin || os.Getenv("GOROOT") != "" {
		t.Errorf("PATH = %q, want %q", got, bin)
	}
}

// TestSelectGoWithoutCallerInstallation shows that the selection adds no GOROOT.
func TestSelectGoWithoutCallerInstallation(t *testing.T) {
	dir := goFlagsFixture(t)
	bin := filepath.Join(os.Getenv("GOROOT"), "bin")
	link := filepath.Join(t.TempDir(), "bin")
	if err := os.Symlink(bin, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOROOT", "")
	t.Setenv("PATH", link)
	if err := selectGo(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("GOROOT"); got != "" {
		t.Errorf("GOROOT = %q, want no value", got)
	}
	if got, want := os.Getenv("PATH"), bin+string(os.PathListSeparator)+link; got != want {
		t.Errorf("PATH = %q, want %q", got, want)
	}
}

func TestSelectGoFailures(t *testing.T) {
	dir := goFlagsFixture(t)
	path, root := os.Getenv("PATH"), os.Getenv("GOROOT")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := selectGo(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled selection: %v", err)
	}
	writeFiles(t, dir, map[string]string{"go.mod": "module example.com/m\n\nprivate marker\n"})
	if err := selectGo(t.Context(), dir); err == nil || errors.Is(err, ErrToolchain) || !strings.Contains(err.Error(), "go.mod") {
		t.Errorf("invalid module: %v", err)
	}
	if os.Getenv("PATH") != path || os.Getenv("GOROOT") != root {
		t.Error("a failed selection changed the environment")
	}
}
