package main

import (
	"bytes"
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
	// The model finding proves that the command read the model, and the record
	// finding proves that it read the directory. Both show the normalized name.
	fsys := fstest.MapFS{
		"arch/model.yaml":       {Data: []byte("version: 1\n")},
		"arch/records/wrong.md": {Data: []byte("no front matter\n")},
	}
	models := relativeSpellings("arch/model.yaml")
	for name, designs := range relativeSpellings("arch/records") {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			status := run(t.Context(), []string{"-code=false", "-model", models[name], "-designs", designs}, fsys, ".", environment{}, &stdout, &stderr)
			got := "\n" + stderr.String()
			if status != 1 || !strings.Contains(got, "\narch/model.yaml: ") || !strings.Contains(got, "\narch/records/wrong.md: ") {
				t.Errorf("run() = %d, %q, want 1 and findings for arch/model.yaml and arch/records/wrong.md", status, stderr.String())
			}
		})
	}
}
