package main

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autarchy-ai/starchart/internal/code"
)

// This test must also compile on the base revision without the other test files.
// Thus it has its own files, settings and arguments.
func TestRegressionReportOfNestedModuleIsNotStock(t *testing.T) {
	dir := rootFixture(t)
	if status, result := compareRoot(t, dir, "stock"); status != 0 || len(result.Gaps) != 0 || len(result.Reports) != 1 {
		t.Errorf("correct module: %d %+v", status, result)
	}
	if status, result := compareRoot(t, dir, "stock/nested"); status != 1 || len(result.Reports) != 0 || len(result.Gaps) != 1 || result.Gaps[0].Rule != "root-mismatch" || result.Gaps[0].Unit != "stock" {
		t.Errorf("nested module: %d %+v", status, result)
	}
}

// rootFixture writes the stock module and its nested module, both without imports.
func rootFixture(t *testing.T) string {
	t.Helper()
	for name, value := range map[string]string{
		"GOWORK": "off", "GOPROXY": "off", "GOENV": "off", "GOFLAGS": "", "CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": "amd64",
	} {
		t.Setenv(name, value)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "stock/nested"), 0o750); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"system.yaml":         `{"version":"1","units":[{"id":"stock","repo":"team/stock","language":"go","root":"example.org/stock"}],"interfaces":[],"permissions":[],"services":[]}`,
		"stock/go.mod":        "module example.org/stock\n\ngo 1.27.0\n",
		"stock/p.go":          "package stock\n",
		"stock/nested/go.mod": "module example.org/stock/nested\n\ngo 1.27.0\n",
		"stock/nested/p.go":   "package nested\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// compareRoot makes the report of one module with the unit ID stock and compares it with the system model.
func compareRoot(t *testing.T, dir, module string) (int, code.SystemResult) {
	t.Helper()
	revision := strings.Repeat("b", 40)
	status, report := rootCommand(t, filepath.Join(dir, module), "inspect", "-report", "stock", "-revision", revision)
	if status != 0 || !bytes.Contains(report, []byte(`"imports":[]`)) {
		t.Fatalf("report of %s: %d %s", module, status, report)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.json"), report, 0o600); err != nil {
		t.Fatal(err)
	}
	status, output := rootCommand(t, dir, "system", "-model", "system.yaml", "-format", "json", "-report", "stock=report.json", "-expect", "stock="+revision)
	var result code.SystemResult
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatal(err)
	}
	return status, result
}

func rootCommand(t *testing.T, dir string, args ...string) (int, []byte) {
	t.Helper()
	var out, errOut bytes.Buffer
	status := run(t.Context(), args, os.DirFS(dir), dir, environment{}, &out, &errOut)
	if errOut.Len() != 0 {
		t.Fatalf("run(%q) = %d, %s", args, status, errOut.String())
	}
	return status, out.Bytes()
}
