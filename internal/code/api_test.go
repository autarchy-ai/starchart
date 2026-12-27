package code

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

const (
	apiModelPath = "architecture/model.yaml"
	linuxAPIFile = "architecture/api/linux.txt"
)

// apiModel declares the builds linux and tagged, which has the tag extra.
func apiModel() *model.Model {
	return &model.Model{Version: 2, Module: "example.com/m", APIConfigurations: []model.APIConfiguration{
		{ID: "linux", GOOS: "linux", GOARCH: "amd64"},
		{ID: "tagged", GOOS: "linux", GOARCH: "arm64", Tags: []string{"extra", "more"}},
	}}
}

func linuxModel() *model.Model {
	m := apiModel()
	m.APIConfigurations = m.APIConfigurations[:1]
	return m
}

func apiSources() map[string]string {
	return map[string]string{
		"a/a.go":      "package a\n\nimport \"example.com/m/b\"\n\nfunc Open() *b.T { return nil }\n",
		"a/a_test.go": "package a\n\nfunc OnlyForTests() {}\n",
		"b/b.go":      "package b\n\ntype T struct{ x int }\n",
		"b/extra.go":  "//go:build extra && more\n\npackage b\n\nconst Extra = 1\n",
		"c/c_test.go": "package c\n",
	}
}

const (
	linuxAPI  = "package example.com/m/a\nname a\nfunc Open() *example.com/m/b.T\npackage example.com/m/b\nname b\ntype T struct{}\n"
	taggedAPI = "package example.com/m/a\nname a\nfunc Open() *example.com/m/b.T\npackage example.com/m/b\nname b\nconst Extra untyped int = 1\ntype T struct{}\n"
)

func declaredAPI(linux string) fstest.MapFS {
	return fstest.MapFS{linuxAPIFile: {Data: []byte(linux)}}
}

func requireAPI(t *testing.T, dir, id, want string) {
	t.Helper()
	got, err := InspectAPI(t.Context(), dir, apiModel(), id)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("InspectAPI(%s) (-want +got):\n%s", id, diff)
	}
}

// checkAPI returns the location and the message of each finding.
func checkAPI(t *testing.T, dir string, m *model.Model, declared fstest.MapFS) []string {
	t.Helper()
	findings, err := CheckAPI(t.Context(), dir, m, apiModelPath, declared)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range finding.Sort(findings) {
		if f.Rule != finding.ExportedAPI || f.Fix == "" {
			t.Errorf("finding = %+v, want the rule %s and a fix", f, finding.ExportedAPI)
		}
		got = append(got, f.Location+": "+f.Message)
	}
	return got
}

func TestInspectAPI(t *testing.T) {
	dir := moduleFixture(t, apiSources())
	requireAPI(t, dir, "linux", linuxAPI)
	requireAPI(t, dir, "tagged", taggedAPI)
	if got, err := InspectAPI(t.Context(), dir, apiModel(), "other"); got != "" || !errors.Is(err, ErrAPIConfiguration) {
		t.Errorf("InspectAPI(other) = %q, %v, want %v", got, err, ErrAPIConfiguration)
	}
}

// TestInspectAPIEnvironment gives the process a different target, other tags
// and a package driver that fails.
func TestInspectAPIEnvironment(t *testing.T) {
	sources := apiSources()
	sources["a/a_windows.go"] = "package a\n\nconst Windows = 1\n"
	sources["a/a_386.go"] = "package a\n\nconst I386 = 1\n"
	sources["a/cgo.go"] = "//go:build cgo\n\npackage a\n\nconst Cgo = 1\n"
	dir := moduleFixture(t, sources)
	t.Setenv("GOOS", "windows")
	t.Setenv("GOARCH", "386")
	t.Setenv("CGO_ENABLED", "1")
	t.Setenv("GOFLAGS", "-tags=extra,more")
	t.Setenv("GOPACKAGESDRIVER", filepath.Join(dir, "no-such-driver"))
	requireAPI(t, dir, "linux", linuxAPI)
	requireAPI(t, dir, "tagged", taggedAPI)
}

func TestInspectAPIOverlay(t *testing.T) {
	overlayRegression(t, func(t *testing.T, dir string) {
		t.Helper()
		if got, err := InspectAPI(t.Context(), dir, apiModel(), "linux"); got != "" || !errors.Is(err, ErrInspectionLoad) {
			t.Errorf("InspectAPI() = %q, %v, want %v", got, err, ErrInspectionLoad)
		}
	})
}

func TestInspectAPISourceLink(t *testing.T) {
	dir := outsideSourceFixture(t)
	if got, err := InspectAPI(t.Context(), dir, apiModel(), "linux"); got != "" || err == nil || !strings.Contains(err.Error(), "outside the module") {
		t.Errorf("InspectAPI() = %q, %v, want an error for the linked source", got, err)
	}
	if err := os.Remove(filepath.Join(dir, "linked.go")); err != nil {
		t.Fatal(err)
	}
	requireAPI(t, dir, "linux", "package example.com/m\nname m\npackage example.com/m/z\nname z\n")
}

func TestCheckAPIDifference(t *testing.T) {
	dir := moduleFixture(t, apiSources())
	m := linuxModel()
	if got := checkAPI(t, dir, m, declaredAPI(linuxAPI)); len(got) != 0 {
		t.Errorf("CheckAPI() of a complete file = %q, want no findings", got)
	}
	writeFiles(t, dir, map[string]string{"b/b.go": "package b\n\ntype T struct{ x, y int }\n\nfunc New() {}\n", "b/extra.go": "package b\n"})
	want := []string{
		linuxAPIFile + `: package "example.com/m/a" in API configuration "linux" does not have the declared line: func Close()`,
		linuxAPIFile + `: package "example.com/m/b" in API configuration "linux" has a line that is not declared: func New()`,
	}
	// The order of the lines and the line ends have no meaning.
	declared := "package example.com/m/b\r\ntype T struct{}\r\nname b\r\n\r\npackage example.com/m/a\nfunc Close()\nname a\nfunc Open() *example.com/m/b.T"
	if diff := cmp.Diff(want, checkAPI(t, dir, m, declaredAPI(declared))); diff != "" {
		t.Errorf("CheckAPI() (-want +got):\n%s", diff)
	}
}

func TestCheckAPIMissing(t *testing.T) {
	sources := apiSources()
	delete(sources, "b/extra.go")
	dir := moduleFixture(t, sources)
	missing := func(name string) string {
		return linuxAPIFile + `: package "example.com/m/` + name + `" has no declared interface for API configuration "linux"`
	}
	for name, tc := range map[string]struct {
		files fstest.MapFS
		want  []string
	}{
		"no file":      {fstest.MapFS{}, []string{missing("a"), missing("b")}},
		"empty file":   {declaredAPI(""), []string{missing("a"), missing("b")}},
		"no package":   {declaredAPI(strings.SplitAfter(linuxAPI, ".T\n")[0]), []string{missing("b")}},
		"more package": {declaredAPI(linuxAPI + "package example.com/m/c\n"), []string{linuxAPIFile + `: API configuration "linux" does not build the declared package "example.com/m/c"`}},
	} {
		t.Run(name, func(t *testing.T) {
			if diff := cmp.Diff(tc.want, checkAPI(t, dir, linuxModel(), tc.files)); diff != "" {
				t.Errorf("CheckAPI() (-want +got):\n%s", diff)
			}
		})
	}
	fix := `run "starchart inspect -api linux -model architecture/model.yaml"`
	findings, err := CheckAPI(t.Context(), dir, linuxModel(), apiModelPath, fstest.MapFS{})
	if err != nil || len(findings) != 2 || !strings.Contains(findings[0].Fix, fix) {
		t.Errorf("CheckAPI() = %v, %v, want two findings with the fix %q", findings, err, fix)
	}
}

func TestCheckAPIUndeclaredTarget(t *testing.T) {
	dir := moduleFixture(t, map[string]string{
		"a/a.go":         "package a\n",
		"a/a_windows.go": "package a\n\nfunc windows() {}\n",
		"w/w_windows.go": "package w\n",
	})
	if got := checkAPI(t, dir, linuxModel(), declaredAPI("package example.com/m/a\nname a\n")); len(got) != 0 {
		t.Errorf("CheckAPI() = %q, want no findings for a target that the model does not declare", got)
	}
}

func TestCheckAPIEmptyBuild(t *testing.T) {
	dir := moduleFixture(t, map[string]string{"a/a.go": "package a\n"})
	declared := declaredAPI("package example.com/m/a\nname a\n")
	if got := checkAPI(t, dir, linuxModel(), declared); len(got) != 0 {
		t.Fatalf("CheckAPI() of a correct target = %q, want no findings", got)
	}
	for _, target := range [][2]string{{"bogus", "amd64"}, {"linux", "bogus"}, {"linux", "wasm"}} {
		m := linuxModel()
		m.APIConfigurations = append(m.APIConfigurations, model.APIConfiguration{ID: "wrong", GOOS: target[0], GOARCH: target[1]})
		findings, err := CheckAPI(t.Context(), dir, m, apiModelPath, declared)
		if err == nil || len(findings) != 0 || !strings.Contains(err.Error(), `API configuration "wrong"`) {
			t.Errorf("CheckAPI() of %v = %v, %v, want an error that names the configuration", target, findings, err)
		}
	}
}

// unreadableFS fails to read each file.
type unreadableFS struct{ fstest.MapFS }

func (unreadableFS) ReadFile(string) ([]byte, error) { return nil, os.ErrPermission }

func TestCheckAPIErrors(t *testing.T) {
	dir := moduleFixture(t, map[string]string{"a/a.go": "package a\n"})
	if _, err := CheckAPI(t.Context(), dir, linuxModel(), apiModelPath, unreadableFS{}); !errors.Is(err, os.ErrPermission) {
		t.Errorf("CheckAPI() of an unreadable file: error = %v, want %v", err, os.ErrPermission)
	}
	_, err := CheckAPI(t.Context(), dir, linuxModel(), apiModelPath, declaredAPI("func\x1b F()\n"))
	if want := linuxAPIFile + ": line 1 comes before the first package line"; err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("CheckAPI() of a malformed file: error = %v, want %q", err, want)
	}
	writeFiles(t, dir, map[string]string{"a/a.go": "package a\n\nvar X int = \"\"\n"})
	if _, err = CheckAPI(t.Context(), dir, linuxModel(), apiModelPath, declaredAPI("")); err == nil {
		t.Error("CheckAPI() of a type error: error = nil, want an error")
	}
}

func TestCheckAPICanceled(t *testing.T) {
	dir := moduleFixture(t, map[string]string{"a/a.go": "package a\n"})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if findings, err := CheckAPI(ctx, dir, linuxModel(), apiModelPath, fstest.MapFS{}); !errors.Is(err, context.Canceled) || len(findings) != 0 {
		t.Errorf("CheckAPI() = %v, %v, want %v", findings, err, context.Canceled)
	}
}

// TestCheckAPIWithoutConfigurations uses a canceled context and no module, so
// each load gives an error.
func TestCheckAPIWithoutConfigurations(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if findings, err := CheckAPI(ctx, t.TempDir(), &model.Model{}, apiModelPath, nil); err != nil || len(findings) != 0 {
		t.Errorf("CheckAPI() = %v, %v, want no findings", findings, err)
	}
}

func TestParseAPIErrors(t *testing.T) {
	for text, want := range map[string]string{
		"name a\n":                               "line 1 comes before the first package line",
		"\npackages a\n":                         "line 2 comes before the first package line",
		"package a\nname a\npackage a\nname a\n": "line 3 repeats a package",
		"package \n":                             "line 1 has no package path",
	} {
		if got, err := parseAPI([]byte(text)); err == nil || err.Error() != want {
			t.Errorf("parseAPI(%q) = %v, %v, want the error %q", text, got, err, want)
		}
	}
}

func FuzzParseAPI(f *testing.F) {
	for _, seed := range []string{"", linuxAPI, taggedAPI, "name a\n", "package a\r\nname a\r\n\r\npackage b", "package a\npackage a\n", "package \n", "\x00\xff"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		first, err := parseAPI(data)
		if err != nil {
			return
		}
		second, err := parseAPI([]byte(formatAPI(first)))
		if err != nil {
			t.Fatalf("parseAPI() of formatted text: %v", err)
		}
		if diff := cmp.Diff(first, second); diff != "" {
			t.Errorf("the formatted text has a different interface (-first +second):\n%s", diff)
		}
	})
}
