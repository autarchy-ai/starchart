package code

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRegressionMixedInstallationVersion covers a GOROOT of a different release than the go command.
// The command selects the release tags, so the VERSION file of GOROOT does not describe the build.
// This test must also compile on the base revision, so it uses only Inspect and local helpers.
func TestRegressionMixedInstallationVersion(t *testing.T) {
	for _, source := range []string{"environment", "settings file"} {
		t.Run(source, func(t *testing.T) {
			dir := goFlagsFixture(t)
			installGo(t, "GOPROXY=off")
			replaceVersion(t, "go1.2.3\n")
			if source == "settings file" {
				writeFiles(t, dir, map[string]string{"goenv": "GOROOT=" + os.Getenv("GOROOT") + "\n"})
				t.Setenv("GOENV", filepath.Join(dir, "goenv"))
				t.Setenv("GOROOT", "")
			}
			r, err := Inspect(t.Context(), dir, false)
			if err != nil {
				t.Fatal(err)
			}
			if r.Scope.GoVersion != nil {
				t.Errorf("goVersion = %s for a different go command, want unknown", *r.Scope.GoVersion)
			}
		})
	}
}

// replaceVersion changes the temporary installation of installGo. The root keeps the linked installation safe.
func replaceVersion(t *testing.T, content string) {
	t.Helper()
	root, err := os.OpenRoot(os.Getenv("GOROOT"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := root.Remove("VERSION"); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("VERSION", []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
