package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/autarchy-ai/starchart/internal/code"
)

func TestParseInspectSuggest(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want inspectOptions
	}{
		{[]string{"-suggest"}, inspectOptions{suggest: true}},
		{[]string{"--model=a/m.yaml", "-json", "-tests", "--suggest"}, inspectOptions{suggest: true, tests: true, json: true, model: "a/m.yaml"}},
		{[]string{"-model", "a.yaml", "-suggest=false", "-suggest=true", "-model", "b.yaml", "--"}, inspectOptions{suggest: true, model: "b.yaml"}},
		{[]string{"-suggest", "-suggest=false"}, inspectOptions{}},
	} {
		if got, err := parseInspect(tc.args); err != nil || !equalOptions(got, tc.want) {
			t.Errorf("parse(%q) = %+v, %v", tc.args, got, err)
		}
	}
}

func TestParseInspectSuggestConflicts(t *testing.T) {
	for _, args := range [][]string{
		{"-model", "m.yaml"},
		{"-suggest", "-suggest=false", "-model", "m.yaml"},
		{"-suggest", "operand"},
		{"-suggest", "-path", "example.com/m", "example.com/m"},
		{"-suggest", "-symbol", "example.com/m.F"},
		{"-suggest", "-type", "example.com/m.T", "-interface", "example.com/m.I"},
		{"-suggest", "-interface", "example.com/m.I"},
		{"-suggest", "-components"},
		{"-suggest", "-base", "base.json"},
		{"-suggest", "-edge", "a:b"},
		{"-suggest", "-model"},
		{"-suggest", "-model", ""},
		{"-suggest", "-model", "-json"},
		{"-suggest", "-model", "../m.yaml"},
		{"-suggest", "-model", "a/../m.yaml"},
		{"-suggest", "-model", "/m.yaml"},
		{"-suggest", "-model", "a//m.yaml"},
		{"-suggest", "-model", `a\m.yaml`},
		{"-suggest", "-model", "a b.yaml"},
		{"-suggest", "-model", "../m.yaml", "-model", "m.yaml"},
	} {
		if got, err := parseInspect(args); !errors.Is(err, errInspectArguments) || !equalOptions(got, inspectOptions{}) {
			t.Errorf("parse(%q) = %+v, %v", args, got, err)
		}
	}
}

func suggestReport() code.OwnershipInspection {
	inventory := emptyInspection()
	return code.OwnershipInspection{
		Query: "suggest", Version: "2", Scope: inventory.Scope, Gaps: inventory.Gaps, Model: true,
		Assignments:   []code.OwnershipAssignment{{Path: "example.com/m/a", Layer: "a", Component: "owner"}},
		OwnershipGaps: []code.OwnershipGap{{Path: "example.com/m/b", Reason: "missing-layer"}},
		Candidates:    []code.OwnershipCandidate{{Directory: "b", Packages: []string{"example.com/m/b"}, Reason: "first-directory"}},
		Unresolved:    []code.UnresolvedPackage{{Path: "example.com/m/internal/v2", Directory: new("internal/v2"), Reason: "invalid-directory"}},
		Groups: []code.PackageGroup{{
			ID: "example.com/m/a",
			Packages: []code.GroupMember{
				{Path: "example.com/m/a", Directory: "a", Component: new("owner"), Reason: "no-importer"},
				{Path: "example.com/m/b", Directory: "b", Reason: "one-importer-group"},
			},
			Owners:       []string{"owner"},
			UsedBy:       []string{},
			Uses:         []string{"example.com/m/c"},
			Imports:      []code.ComponentImport{{From: "example.com/m/a", To: "example.com/m/b", Sites: []code.InspectionSite{{File: "a/a.go", Line: 2, Column: 8}}}},
			Limits:       []string{"no-common-layer"},
			Alternatives: []code.GroupAlternative{{Join: "example.com/m/d", Cycle: []string{"example.com/m/d", "example.com/m/a"}, Limits: []string{"no-common-layer"}}},
		}},
		Connections: []code.ComponentEdge{{
			From:    "example.com/m/a",
			To:      "example.com/m/c",
			Imports: []code.ComponentImport{{From: "example.com/m/b", To: "example.com/m/c", Sites: []code.InspectionSite{{File: "b/b.go", Line: 3, Column: 8}}}},
		}},
		Differences: []code.BoundaryDifference{{
			Basis:   "directory",
			Kind:    "group-spans",
			ID:      "example.com/m/a",
			Parts:   []string{"a", "b"},
			Imports: []code.ComponentImport{{From: "example.com/m/a", To: "example.com/m/b", Sites: []code.InspectionSite{{File: "a/a.go", Line: 2, Column: 8}}}},
		}},
		Cycles: []code.BoundaryCycle{{
			Basis:      "directory",
			Join:       []string{"a", "b"},
			JoinLimits: []string{"no-common-layer"},
			Divide:     []string{"example.com/m/a", "example.com/m/b"},
			Connections: []code.ComponentEdge{{
				From:    "a",
				To:      "b",
				Imports: []code.ComponentImport{{From: "example.com/m/a", To: "example.com/m/b", Sites: []code.InspectionSite{{File: "a/a.go", Line: 2, Column: 8}}}},
			}},
		}},
		Packages: []code.InspectionPackage{{Path: "example.com/m", Name: "m", Variant: "production", Files: []code.InspectionFile{{Path: new("p.go"), Imports: []code.InspectionImport{{Path: "fmt", Kind: "standard", Replacement: new("none"), Line: new(2), Column: new(8)}}}}}},
	}
}

func TestRenderInspectSuggest(t *testing.T) {
	scopeText := "scope \"example.com/m\" go=null goos=null goarch=null tags=null cgo=null tests=false\ngaps [\"cgo\",\"goVersion\",\"goarch\",\"goos\",\"tags\"]\n"
	text := "query \"suggest\" version=\"2\"\n" + scopeText +
		"model true\n" +
		"assignment \"example.com/m/a\" \"a\" \"owner\"\n" +
		"ownership-gap \"example.com/m/b\" null \"missing-layer\"\n" +
		"candidate \"b\" null [\"example.com/m/b\"] \"first-directory\"\n" +
		"unresolved \"example.com/m/internal/v2\" \"internal/v2\" \"invalid-directory\"\n" +
		"group \"example.com/m/a\" owners=[\"owner\"] usedBy=[] uses=[\"example.com/m/c\"] limits=[\"no-common-layer\"]\n" +
		"  member \"example.com/m/a\" \"a\" \"owner\" \"no-importer\"\n" +
		"  member \"example.com/m/b\" \"b\" null \"one-importer-group\"\n" +
		"  import \"example.com/m/a\" \"example.com/m/b\"\n" +
		"    site \"a/a.go\":2:8\n" +
		"  alternative join=\"example.com/m/d\" cycle=[\"example.com/m/d\",\"example.com/m/a\"] limits=[\"no-common-layer\"]\n" +
		"connection \"example.com/m/a\" \"example.com/m/c\"\n" +
		"  import \"example.com/m/b\" \"example.com/m/c\"\n" +
		"    site \"b/b.go\":3:8\n" +
		"difference \"directory\" \"group-spans\" \"example.com/m/a\" [\"a\",\"b\"]\n" +
		"  import \"example.com/m/a\" \"example.com/m/b\"\n" +
		"    site \"a/a.go\":2:8\n" +
		"cycle \"directory\" join=[\"a\",\"b\"] joinLimits=[\"no-common-layer\"] divide=[\"example.com/m/a\",\"example.com/m/b\"]\n" +
		"cycle-connection \"a\" \"b\"\n" +
		"  import \"example.com/m/a\" \"example.com/m/b\"\n" +
		"    site \"a/a.go\":2:8\n" +
		"package \"example.com/m\" \"m\" \"production\" null\n  file \"p.go\"\n    import \"fmt\" \"standard\" null \"none\" 2:8\n"
	jsonText := `{"query":"suggest","version":"2","scope":{"module":"example.com/m","goVersion":null,"goos":null,"goarch":null,"tags":null,"cgo":null,"tests":false},"gaps":["cgo","goVersion","goarch","goos","tags"],"model":true,` +
		`"assignments":[{"path":"example.com/m/a","layer":"a","component":"owner"}],"ownershipGaps":[{"path":"example.com/m/b","layer":null,"reason":"missing-layer"}],` +
		`"candidates":[{"directory":"b","layer":null,"packages":["example.com/m/b"],"reason":"first-directory"}],"unresolved":[{"path":"example.com/m/internal/v2","directory":"internal/v2","reason":"invalid-directory"}],` +
		`"groups":[{"id":"example.com/m/a","packages":[{"path":"example.com/m/a","directory":"a","component":"owner","reason":"no-importer"},{"path":"example.com/m/b","directory":"b","component":null,"reason":"one-importer-group"}],"owners":["owner"],"usedBy":[],"uses":["example.com/m/c"],"imports":[{"from":"example.com/m/a","to":"example.com/m/b","sites":[{"file":"a/a.go","line":2,"column":8}]}],"limits":["no-common-layer"],"alternatives":[{"join":"example.com/m/d","cycle":["example.com/m/d","example.com/m/a"],"limits":["no-common-layer"]}]}],` +
		`"connections":[{"from":"example.com/m/a","to":"example.com/m/c","imports":[{"from":"example.com/m/b","to":"example.com/m/c","sites":[{"file":"b/b.go","line":3,"column":8}]}]}],` +
		`"differences":[{"basis":"directory","kind":"group-spans","id":"example.com/m/a","parts":["a","b"],"imports":[{"from":"example.com/m/a","to":"example.com/m/b","sites":[{"file":"a/a.go","line":2,"column":8}]}]}],` +
		`"cycles":[{"basis":"directory","join":["a","b"],"joinLimits":["no-common-layer"],"divide":["example.com/m/a","example.com/m/b"],"connections":[{"from":"a","to":"b","imports":[{"from":"example.com/m/a","to":"example.com/m/b","sites":[{"file":"a/a.go","line":2,"column":8}]}]}]}],` +
		`"packages":[{"path":"example.com/m","name":"m","variant":"production","forTest":null,"files":[{"path":"p.go","imports":[{"path":"fmt","kind":"standard","module":null,"replacement":"none","line":2,"column":8}]}]}]}` + "\n"
	for _, tc := range []struct {
		json bool
		want string
	}{{false, text}, {true, jsonText}} {
		var out bytes.Buffer
		if err := renderOwnershipInspection(&out, suggestReport(), tc.json); err != nil || out.String() != tc.want {
			t.Fatalf("render(json=%t) = %q, %v\nwant: %q", tc.json, out.String(), err, tc.want)
		}
	}
}

func TestInspectSuggestHostileFields(t *testing.T) {
	r := suggestReport()
	r.Unresolved[0].Path = "a\"\nmodel false\n<x>"
	r.Groups[0].ID = "g\"\nmodel false\n<y>"
	var out bytes.Buffer
	if err := renderOwnershipInspection(&out, r, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `unresolved "a\"\nmodel false\n\u003cx\u003e" "internal/v2" "invalid-directory"`+"\n") ||
		!strings.Contains(out.String(), `group "g\"\nmodel false\n\u003cy\u003e" `) ||
		strings.Contains(out.String(), "\nmodel false") {
		t.Fatalf("text = %q", out.String())
	}
}

func TestInspectSuggestOutputErrors(t *testing.T) {
	r := suggestReport()
	for _, format := range []bool{false, true} {
		var full bytes.Buffer
		if err := renderOwnershipInspection(&full, r, format); err != nil {
			t.Fatal(err)
		}
		for budget := range full.Len() {
			if err := renderOwnershipInspection(&budgetInspectionWriter{remaining: budget}, r, format); err == nil {
				t.Fatalf("swallowed error at byte %d (json=%t)", budget, format)
			}
		}
	}
}

// suggestFixture writes a module and a valid model for it.
func suggestFixture(t *testing.T) string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("CGO_ENABLED", "0")
	t.Setenv("GOFLAGS", "")
	dir := t.TempDir()
	for _, sub := range []string{"internal/core", "private_dir"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(dir, "go.mod"), "module example.com/m\n\ngo 1.27.0\n")
	writeFile(t, filepath.Join(dir, "internal/core/p.go"), "package core\n")
	writeFile(t, filepath.Join(dir, "model.yaml"), fixtureModel)
	return dir
}

func runSuggest(t *testing.T, dir string, args ...string) (status int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	status = run(t.Context(), append([]string{"inspect", "-suggest"}, args...), nil, dir, testEnv(""), &out, &errOut)
	return status, out.String(), errOut.String()
}

func TestInspectSuggestLocalModel(t *testing.T) {
	dir := suggestFixture(t)
	status, out, errOut := runSuggest(t, dir, "-model", "model.yaml")
	if status != 0 || errOut != "" || !strings.Contains(out, "\nmodel true\n") || !strings.Contains(out, `ownership-gap "example.com/m/internal/core" "core" "missing-component"`) {
		t.Fatalf("local model = %d %q %q", status, out, errOut)
	}
	// The default model file is not read without the flag.
	status, out, _ = runSuggest(t, dir)
	if status != 0 || !strings.Contains(out, "\nmodel false\n") || strings.Contains(out, "ownership-gap") {
		t.Fatalf("no model = %d %q", status, out)
	}
	if status := run(t.Context(), []string{"inspect", "-suggest"}, nil, dir, testEnv(""), shortInspectWriter{}, io.Discard); status != 1 {
		t.Fatalf("short write = %d", status)
	}
}

func TestInspectSuggestUnsafeModelPath(t *testing.T) {
	dir := suggestFixture(t)
	outside := filepath.Join(t.TempDir(), "private_marker.yaml")
	writeFile(t, outside, fixtureModel)
	for link, target := range map[string]string{"outside.yaml": outside, "inside.yaml": "model.yaml", "linked": "internal"} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(dir, "internal/model.yaml"), fixtureModel)
	for _, name := range []string{"outside.yaml", "inside.yaml", "linked/model.yaml", "private_dir", "private_marker.yaml", "model.yaml/x"} {
		checkSuggestModelError(t, dir, name, "check the architecture model")
	}
	status, out, errOut := runSuggest(t, filepath.Join(dir, "absent"), "-model", "model.yaml")
	if status != 1 || out != "" || errOut != "starchart inspect: check the architecture model\n" {
		t.Fatalf("absent root = %d %q %q", status, out, errOut)
	}
}

func checkSuggestModelError(t *testing.T, dir, name, want string) {
	t.Helper()
	status, out, errOut := runSuggest(t, dir, "-model", name)
	if status != 1 || out != "" || errOut != "starchart inspect: "+want+"\n" {
		t.Errorf("model %q = %d %q %q", name, status, out, errOut)
	}
}

// Each invalid model holds a marker, which must stay out of the diagnostics.
func TestInspectSuggestInvalidModel(t *testing.T) {
	dir := suggestFixture(t)
	for _, content := range []string{
		"private_marker: [",
		"private_marker: 1\n",
		strings.Replace(fixtureModel, "uses: []", "uses: [private-marker]", 1),
	} {
		writeFile(t, filepath.Join(dir, "bad.yaml"), content)
		checkSuggestModelError(t, dir, "bad.yaml", "check the architecture model")
	}
	writeFile(t, filepath.Join(dir, "bad.yaml"), strings.ReplaceAll(fixtureModel, "example.com/m", "example.com/private-marker"))
	checkSuggestModelError(t, dir, "bad.yaml", "model module does not match go.mod")
}

func TestInspectSuggestReadOnly(t *testing.T) {
	dir := suggestFixture(t)
	before := readTree(t, dir)
	for _, args := range [][]string{{"-tests"}, {"-json"}, {"-model", "model.yaml"}, {"-model", "model.yaml", "-tests", "-json"}} {
		_, first, errOut := runSuggest(t, dir, args...)
		status, second, _ := runSuggest(t, dir, args...)
		if status != 0 || first == "" || first != second {
			t.Fatalf("suggest(%q) = %d, %q then %q, %q", args, status, first, second, errOut)
		}
	}
	if diff := cmp.Diff(before, readTree(t, dir)); diff != "" {
		t.Fatal(diff)
	}
}

// readTree returns the content of each file below dir, with an empty value for a directory.
func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	fsys := os.DirFS(dir)
	if err := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			tree[name] = ""
			return err
		}
		data, err := fs.ReadFile(fsys, name)
		tree[name] = string(data)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return tree
}

func TestInspectSuggestIncompleteBuild(t *testing.T) {
	dir := suggestFixture(t)
	writeFile(t, filepath.Join(dir, "internal/core/p.go"), "package core\nvar _ = private_marker\n")
	for _, args := range [][]string{nil, {"-json", "-model", "model.yaml"}} {
		if status, out, errOut := runSuggest(t, dir, args...); status != 1 || out != "" || errOut != "starchart inspect: check the Go build and its dependencies\n" {
			t.Fatalf("broken build = %d %q %q", status, out, errOut)
		}
	}
}
