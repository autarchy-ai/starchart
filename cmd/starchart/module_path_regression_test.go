package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// relativeSpellings returns operating system spellings of a slash-separated path.
func relativeSpellings(name string) map[string]string {
	native := filepath.FromSlash(name)
	separator := string(filepath.Separator)
	return map[string]string{
		"leading dot":        "./" + name,
		"trailing separator": name + separator,
		"native separators":  native,
		"native combined":    "." + separator + native + separator,
	}
}

func TestRegressionCheckRelativePaths(t *testing.T) {
	fsys := fstest.MapFS{
		"arch/model.yaml":       {Data: []byte(fixtureModel)},
		"arch/records/wrong.md": {Data: []byte(fixtureRecord)},
	}
	models := relativeSpellings("arch/model.yaml")
	for name, designs := range relativeSpellings("arch/records") {
		t.Run(name, func(t *testing.T) {
			// The finding proves that the command read the directory and shows the normalized name.
			status, _, stderr := runCommand(t, []string{"-code=false", "-model", models[name], "-designs", designs}, fsys)
			if status != 1 || !strings.HasPrefix(stderr, "arch/records/wrong.md: design-record: ") {
				t.Errorf("run() = %d, %q, want 1 and a finding for arch/records/wrong.md", status, stderr)
			}
		})
	}
}

func TestRegressionReserveRelativePaths(t *testing.T) {
	for name, designs := range relativeSpellings("architecture/designs") {
		t.Run(name, func(t *testing.T) {
			_, server := newFakeGitHub(t)
			status, stdout, stderr := runReserveCommand(t.Context(), testEnv(server.URL), records(1, 2), "-repo", "o/r", "-issue", "38", "-designs", designs)
			if status != 0 || stdout != "0003\n" || stderr != "" {
				t.Errorf("reserve = %d, %q, %q, want 0 and 0003", status, stdout, stderr)
			}
		})
	}
}

func TestModulePathRestriction(t *testing.T) {
	parent := t.TempDir()
	for _, dir := range []string{"module", "outside"} {
		if err := os.MkdirAll(filepath.Join(parent, dir, "designs"), 0o700); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(parent, dir, "model.yaml"), fixtureModel)
	}
	module := filepath.Join(parent, "module")
	fsys := os.DirFS(module)
	for _, prefix := range []string{"../outside", "./../outside", "designs/../../outside", filepath.Join(parent, "outside"), module} {
		assertPathRejected(t, fsys, prefix+"/model.yaml", prefix+"/designs")
	}
	assertPathRejected(t, fsys, "", "")
}

// assertPathRejected checks that both commands reject paths that are not module-relative.
func assertPathRejected(t *testing.T, fsys fs.FS, modelPath, designs string) {
	t.Helper()
	f, server := newFakeGitHub(t)
	for _, args := range [][]string{
		{"-code=false", "-model", modelPath, "-designs", "designs"},
		{"-code=false", "-model", "model.yaml", "-designs", designs},
		{"reserve", "-repo", "o/r", "-issue", "38", "-designs", designs},
	} {
		var stdout, stderr bytes.Buffer
		status := run(t.Context(), args, fsys, ".", testEnv(server.URL), &stdout, &stderr)
		if status != 1 || !strings.Contains(stderr.String(), "invalid argument") {
			t.Errorf("run(%q) = %d, %q, want 1 and an invalid argument", args, status, stderr.String())
		}
	}
	if f.posts() != 0 {
		t.Errorf("reserve made %d reservations, want 0", f.posts())
	}
}
