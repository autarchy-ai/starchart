package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// These tests must also compile on the base revision, so they use only the command and local helpers.

// toolchainFixture has a package that imports standard library code with Go 1.27 syntax.
func toolchainFixture(t *testing.T) string {
	t.Helper()
	dir := observedFixture(t)
	writeFile(t, filepath.Join(dir, "a", "a.go"), "package a\nimport (_ \"math/rand/v2\"; _ \"os\"; _ \"example.com/m/low/b\")\n")
	return dir
}

// olderGo puts a go command first in PATH that acts as an older version.
// With modules off, it cannot select a toolchain, so it gives its own version.
// Otherwise it starts the go command that runs the test, as toolchain selection does.
func olderGo(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the older go command uses a POSIX shell")
	}
	root := os.Getenv("GOROOT") // The go command sets this value for a test.
	if root == "" {
		t.Fatal("GOROOT is not set")
	}
	t.Setenv("STARCHART_TEST_GOROOT", root)
	const script = `#!/bin/sh
if [ "$GO111MODULE" = off ]; then
	echo '[go1.1 go1.25 go1.26]'
	exit 0
fi
GOROOT="$STARCHART_TEST_GOROOT" exec "$STARCHART_TEST_GOROOT/bin/go" "$@"
`
	bin := t.TempDir()
	// The test user must be able to run the go command.
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o700); err != nil { // #nosec G306 -- executable test fixture in t.TempDir.
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// Toolchain selection replaces this value, but a direct go command finds no standard library there.
	t.Setenv("GOROOT", bin)
}

func runToolchain(t *testing.T, dir string, args []string) (status int, stdout, stderr string) {
	t.Helper()
	// A load can change these values. The cleanup of Setenv restores them.
	t.Setenv("PATH", os.Getenv("PATH"))
	t.Setenv("GOROOT", os.Getenv("GOROOT"))
	var out, errOut bytes.Buffer
	status = run(t.Context(), args, os.DirFS(dir), dir, testEnv(""), &out, &errOut)
	return status, out.String(), errOut.String()
}

func toolchainQueries() map[string][]string {
	return map[string][]string{
		"inventory": {"inspect", "-json"},
		"snapshot":  {"inspect", "-snapshot", strings.Repeat("a", 40)},
		"view":      {"view", "-observed", "-format", "json"},
	}
}

// TestRegressionOlderGoCommand compares the go command of the test with an older command that selects it.
func TestRegressionOlderGoCommand(t *testing.T) {
	dir := toolchainFixture(t)
	for name, args := range toolchainQueries() {
		t.Run(name, func(t *testing.T) {
			status, want, stderr := runToolchain(t, dir, args)
			if status != 0 || stderr != "" || !strings.Contains(want, "math/rand/v2") {
				t.Fatalf("direct command = %d %q %q", status, want, stderr)
			}
			olderGo(t)
			status, got, stderr := runToolchain(t, dir, args)
			if status != 0 || stderr != "" {
				t.Fatalf("older command = %d %q", status, stderr)
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("reports differ (-direct +older):\n%s", diff)
			}
		})
	}
}

// TestRegressionOlderGoCommandTypeError shows that the selection hides no type error of the module.
func TestRegressionOlderGoCommandTypeError(t *testing.T) {
	dir := toolchainFixture(t)
	olderGo(t)
	args := toolchainQueries()["inventory"]
	if status, _, stderr := runToolchain(t, dir, args); status != 0 {
		t.Fatalf("valid module = %d %q", status, stderr)
	}
	writeFile(t, filepath.Join(dir, "low", "c", "c.go"), "package c\nvar _ int = \"private-marker\"\n")
	status, stdout, stderr := runToolchain(t, dir, args)
	if status != 1 || stdout != "" || stderr != "starchart inspect: check the Go build and its dependencies\n" {
		t.Errorf("type error = %d %q %q", status, stdout, stderr)
	}
}

// TestRegressionUnavailableToolchain covers a toolchain that the go command cannot get.
// The output of the go command contains paths and environment values, so no diagnostic can show it.
func TestRegressionUnavailableToolchain(t *testing.T) {
	const message = `the selected Go toolchain is not available: run "go list ./..." in the module directory for the cause` + "\n"
	commands := map[string][]string{"starchart: ": nil, "starchart inspect: ": toolchainQueries()["snapshot"], "starchart: observations unavailable: ": toolchainQueries()["view"]}
	for name, setting := range map[string]struct{ version, toolchain, flags, proxy string }{
		"download":       {"1.99.0", "auto", "", "off"},
		"download flags": {"1.99.0", "auto", "-tags=private_marker", "off"},
		"proxy":          {"1.99.0", "auto", "", "http://private:marker@127.0.0.1:1"},
		"path":           {"1.99.0", "path", "", "off"},
		"local":          {"1.99.0", "local", "", "off"},
		"invalid":        {"1.27.0", "private-marker", "", "off"},
		"language":       {"1.27.0", "go1.99", "", "off"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := observedFixture(t)
			if err := os.Mkdir(filepath.Join(dir, "architecture", "designs"), 0o700); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(dir, "architecture", "designs", "0001-start.md"), fixtureRecord)
			writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/m\n\ngo "+setting.version+"\n")
			t.Setenv("GOTOOLCHAIN", setting.toolchain)
			t.Setenv("GOFLAGS", setting.flags)
			t.Setenv("GOPROXY", setting.proxy)
			for prefix, args := range commands {
				status, stdout, stderr := runToolchain(t, dir, args)
				if status != 1 || stdout != "" || stderr != prefix+message {
					t.Errorf("%v = %d %q %q", args, status, stdout, stderr)
				}
			}
		})
	}
}
