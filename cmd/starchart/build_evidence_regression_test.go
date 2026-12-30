package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const buildEvidenceModel = `version: 1
module: example.com/m
system: {id: m, name: M, description: A system.}
people: []
external_systems: []
relationships: []
containers: [{id: app, name: App, technology: Go, description: The application.}]
layers:
  - {id: top, directory: a, description: Top, uses: [low], external: []}
  - {id: low, directory: low, description: Low, uses: [], external: []}
components:
  - {id: a, description: A, packages: [example.com/m/a], containers: [app], depends_on: [b]}
  - {id: b, description: B, packages: [example.com/m/low/b], containers: [app]}
test_modules: []
rules: []
`

// buildEvidence holds the build settings that each report must share.
type buildEvidence struct {
	GoVersion *string  `json:"goVersion"`
	GOOS      *string  `json:"goos"`
	GOARCH    *string  `json:"goarch"`
	Tags      []string `json:"tags"`
	Cgo       *bool    `json:"cgo"`
}

type buildEvidenceReport struct {
	// A view uses scope for its kind and gives the settings in observations.
	Scope        json.RawMessage `json:"scope"`
	Gaps         []string        `json:"gaps"`
	Observations struct {
		Build buildEvidence `json:"build"`
		Gaps  []string      `json:"gaps"`
	} `json:"observations"`
}

// buildEvidenceFixture selects one of three files of package a by the build tags.
// The language version is older than each toolchain that can build this repository.
func buildEvidenceFixture(t *testing.T) string {
	t.Helper()
	const source = "\n\npackage a\n\nimport _ \"example.com/m/low/b\"\n\ntype T struct{}\n\nfunc (T) M() {}\n\ntype I interface{ M() }\n\nfunc F() {}\n"
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":                  "module example.com/m\n\ngo 1.26.0\n",
		"architecture/model.yaml": buildEvidenceModel,
		"a/red.go":                "//go:build red" + source,
		"a/blue.go":               "//go:build blue" + source,
		"a/plain.go":              "//go:build !red && !blue" + source,
		"a/a_test.go":             "package a\n\nfunc use() { F() }\n",
		"low/b/b.go":              "package b\n",
		"goenv":                   "GOFLAGS=-tags=red\n",
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for key, value := range map[string]string{
		"GOWORK": "off", "GOPROXY": "off", "GOTOOLCHAIN": "local", "GOENV": "off", "GOFLAGS": "",
		"GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "0",
		"GOAMD64": "", "GOEXPERIMENT": "", "GOFIPS140": "",
	} {
		t.Setenv(key, value)
	}
	return dir
}

func buildEvidenceOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	if status := run(t.Context(), args, os.DirFS(dir), dir, environment{}, &out, &stderr); status != 0 || stderr.Len() != 0 {
		t.Fatalf("%q: status %d, stderr %q", args, status, stderr.String())
	}
	return out.String()
}

// buildEvidenceJSON gives the build settings and the gaps of one JSON report.
func buildEvidenceJSON(t *testing.T, output string) (buildEvidence, []string) {
	t.Helper()
	var report buildEvidenceReport
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatal(err)
	}
	if report.Observations.Gaps != nil {
		return report.Observations.Build, report.Observations.Gaps
	}
	var settings buildEvidence
	if err := json.Unmarshal(report.Scope, &settings); err != nil {
		t.Fatal(err)
	}
	return settings, report.Gaps
}

func requireSelectedFile(t *testing.T, output, want string) {
	t.Helper()
	for _, name := range []string{"a/red.go", "a/blue.go", "a/plain.go"} {
		if strings.Contains(output, name) != (name == want) {
			t.Errorf("selected files do not agree with %s: %s", want, output)
		}
	}
}

// buildEvidenceQueries gives the queries that did not report the build settings.
func buildEvidenceQueries(tests bool) map[string][]string {
	queries := map[string][]string{
		"inventory": {"inspect"},
		"suggest":   {"inspect", "-suggest"},
		"symbol":    {"inspect", "-symbol=example.com/m/a.F"},
		"path":      {"inspect", "-path"},
		"interface": {"inspect", "-interface=example.com/m/a.I"},
	}
	if !tests {
		queries["type"] = []string{"inspect", "-type=example.com/m/a.T", "-interface=example.com/m/a.I"}
	}
	for name, args := range queries {
		if tests {
			args = append(args, "-tests")
		}
		if name == "path" {
			args = append(args, "example.com/m/a", "example.com/m/low/b")
		}
		queries[name] = args
	}
	return queries
}

// buildEvidenceCase is one build with its selected file and its tags in each format.
type buildEvidenceCase struct {
	name, flags, file, tags, htmlTags string
	saved, tests                      bool
}

// check compares one JSON report with the settings of the component report.
func (tc *buildEvidenceCase) check(t *testing.T, name, output string, want buildEvidence) {
	t.Helper()
	requireSelectedFile(t, output, tc.file)
	got, gaps := buildEvidenceJSON(t, output)
	if diff := cmp.Diff(want, got); diff != "" || len(gaps) != 0 {
		t.Errorf("%s: gaps %q, settings (-components +got):\n%s", name, gaps, diff)
	}
}

// checkText requires the selected file and each setting in a text or HTML report.
func (tc *buildEvidenceCase) checkText(t *testing.T, name, output string, settings ...string) {
	t.Helper()
	requireSelectedFile(t, output, tc.file)
	for _, setting := range settings {
		if !strings.Contains(output, setting) {
			t.Errorf("%s does not contain %s: %s", name, setting, output)
		}
	}
}

// componentSettings gives the settings of the component report, which must be complete.
func (tc *buildEvidenceCase) componentSettings(t *testing.T, dir string) buildEvidence {
	t.Helper()
	output := buildEvidenceOutput(t, dir, "inspect", "-components", "-json")
	settings, _ := buildEvidenceJSON(t, output)
	if settings.GoVersion == nil || *settings.GoVersion != runtime.Version() || settings.Tags == nil {
		t.Fatalf("component report settings %+v", settings)
	}
	tc.check(t, "components", output, settings)
	return settings
}

// TestRegressionReportBuildEvidence compares the build settings of each report with
// the component report and the snapshot of the same build.
func TestRegressionReportBuildEvidence(t *testing.T) {
	for _, tc := range []buildEvidenceCase{
		{name: "one tag", flags: "-tags=red", file: "a/red.go", tags: `["red"]`, htmlTags: "<ul><li>red</li></ul>"},
		{name: "two tags", flags: "-tags=extra,blue", file: "a/blue.go", tags: `["blue","extra"]`, htmlTags: "<ul><li>blue</li><li>extra</li></ul>"},
		{name: "saved flags", saved: true, file: "a/red.go", tags: `["red"]`, htmlTags: "<ul><li>red</li></ul>"},
		{name: "no tags", file: "a/plain.go", tags: `[]`, htmlTags: "<ul><li>None</li></ul>"},
		{name: "tests", flags: "-tags=red", tests: true, file: "a/red.go", tags: `["red"]`, htmlTags: "<ul><li>red</li></ul>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := buildEvidenceFixture(t)
			t.Setenv("GOFLAGS", tc.flags)
			view := []string{"view", "-observed"}
			if tc.saved {
				t.Setenv("GOENV", filepath.Join(dir, "goenv"))
			}
			if tc.tests {
				view = append(view, "-tests")
			}
			want := tc.componentSettings(t, dir)
			tc.check(t, "snapshot", buildEvidenceOutput(t, dir, "inspect", "-snapshot", strings.Repeat("a", 40)), want)
			scope := `go="` + runtime.Version() + `" goos="linux" goarch="amd64" tags=` + tc.tags + ` cgo=false`
			for name, args := range buildEvidenceQueries(tc.tests) {
				tc.check(t, name, buildEvidenceOutput(t, dir, jsonQuery(args)...), want)
				tc.checkText(t, name, buildEvidenceOutput(t, dir, args...), scope)
			}
			tc.check(t, "view", buildEvidenceOutput(t, dir, append(view, "-format", "json")...), want)
			tc.checkText(t, "HTML", buildEvidenceOutput(t, dir, view...), "Go version: "+runtime.Version()+"<", "Tags: "+tc.htmlTags)
		})
	}
}

// TestRegressionReportHiddenTags keeps a gap for GOAMD64, which adds build tags that no -tags list shows.
func TestRegressionReportHiddenTags(t *testing.T) {
	dir := buildEvidenceFixture(t)
	t.Setenv("GOFLAGS", "-tags=red")
	t.Setenv("GOAMD64", "v3")
	for name, args := range buildEvidenceQueries(false) {
		got, gaps := buildEvidenceJSON(t, buildEvidenceOutput(t, dir, jsonQuery(args)...))
		if got.GoVersion == nil || *got.GoVersion != runtime.Version() || got.Tags != nil || !slices.Equal(gaps, []string{"tags"}) {
			t.Errorf("%s: settings %+v, gaps %q", name, got, gaps)
		}
	}
}

func jsonQuery(args []string) []string { return slices.Insert(slices.Clone(args), 1, "-json") }
