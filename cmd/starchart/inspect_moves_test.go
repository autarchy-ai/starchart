package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

func TestMovesArguments(t *testing.T) {
	bad := [][]string{
		{"-propose", "api"},
		{"-components", "-propose", ""},
		{"-components", "-select", "package:example.com/m/a:store"},
		{"-components", "-propose", "api", "-select", ""},
		{"-components", "-propose", "api", "-select", "package:-overlay=x:store"},
		{"-components", "-propose", "api", "-select", "package:example.com/m/...:store"},
		{"-components", "-propose", "api", "-select", "package:../m:store"},
		{"-components", "-propose", "api", "-select", "package::store"},
		{"-components", "-propose", "api", "-select", "pkg:example.com/m/a:store"},
		{"-components", "-propose", "api", "-select", "package:example.com/m/a:Bad_Owner"},
		{"-components", "-propose", "api", "-select", "package:example.com/m/a:store:extra"},
		{"-components", "-propose", "api", "-component", "api"},
		{"-components", "-propose", "api", "-base", "base.json"},
		{"-components", "-propose", "api", "-edge", "api:store"},
		{"-components", "-propose", "api", "-omit", "example.com/m/a:example.com/m/b"},
		{"-components", "-propose", "api", "-model", "other.yaml"},
		{"-components", "-propose", "api", "-tests"},
		{"-components", "-propose", "api", "-json", "-select", "package:example.com/m/a:store"},
	}
	for _, args := range bad {
		status, out, errOut := runCommand(t, append([]string{"inspect"}, args...), nil)
		if status != 2 || out != "" || !strings.HasPrefix(errOut, "starchart inspect: invalid arguments\n") {
			t.Errorf("run(%q) = %d, %q, %q; want status 2", args, status, out, errOut)
		}
	}

	good := [][]string{
		{"-components", "-propose", "api"},
		{"-propose", "api", "-components", "-json"},
		{"-select", "group:example.com/m/a:store", "-propose", "api", "-components"},
	}
	for _, args := range good {
		if _, err := parseInspect(args); err != nil {
			t.Errorf("parseInspect(%q) error = %v", args, err)
		}
	}
}

func TestMovesRenderAndEscaping(t *testing.T) {
	goVer, goos, goarch := "go1.27.5", "linux", "amd64"
	grantEntry := code.PolicyEntry{Field: model.FieldModules, ID: "store", Value: "example.com/ext"}
	r := code.ComponentMoves{
		Query:       "component-moves",
		Version:     "1",
		Scope:       code.InspectionScope{Module: "example.com/m", GoVersion: &goVer, GOOS: &goos, GOARCH: &goarch, Tags: []string{}},
		Gaps:        []string{},
		TestSupport: []string{},
		Component:   "api\nforged",
		Unevaluated: []string{"tests"},
		Useful:      1,
		Moves: []code.ComponentMove{{
			ID:       "group:example.com/m/a:store",
			Useful:   true,
			Packages: []code.ComponentReassignment{{Package: "example.com/m/a", From: "api", To: "store"}},
			Edges:    code.EdgeChanges{Added: []code.ExplainedEdge{}, Removed: []code.ComponentEdge{}},
			Cycles:   []code.CycleChange{},
			Components: []code.ComponentChange{{
				ID: "api", OwnershipChanged: true,
				Incoming: code.NeighborChanges{Added: []string{}, Removed: []string{}},
				Outgoing: code.NeighborChanges{Added: []string{}, Removed: []string{}},
				Groups:   code.GroupChanges{Added: [][]string{}, Removed: [][]string{}},
			}},
			Findings: code.FindingChanges{
				Added:   []finding.Finding{{Location: "a.go:1", Rule: finding.ComponentDependency, Message: "bad\x1b[31m", Fix: "fix"}},
				Removed: []finding.Finding{},
			},
			Grants: []code.Proposal{{
				PolicyEntry: grantEntry,
				Imports:     []code.ImportSite{{Path: "example.com/ext", File: "a_test.go", Line: 4, Test: true}},
			}},
		}},
		Rejected: []code.RejectedMove{{
			ID: "package:example.com/m/a:web", Reason: "different-layer", FromLayer: "core", ToLayer: "web",
			Grants: []code.Proposal{},
		}},
	}

	var textBuf bytes.Buffer
	if err := renderMoves(&textBuf, r, false); err != nil {
		t.Fatal(err)
	}
	text := textBuf.String()
	for _, want := range []string{
		`query "component-moves" version="1"`,
		`component "api\nforged"`,
		`useful 1`,
		`move "group:example.com/m/a:store" useful=true`,
		`package reassigned "example.com/m/a" from="api" to="store"`,
		`finding added "a.go:1" "component-dependency" "bad\u001b[31m" "fix"`,
		`grant "components.modules" "store" "example.com/ext"`,
		`  import "example.com/ext" at "a_test.go":4 test=true`,
		`rejected "package:example.com/m/a:web" reason="different-layer" fromLayer="core" toLayer="web"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("text output missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "\x1b[31m") || strings.Contains(text, "\nforged") {
		t.Errorf("text output did not escape control characters:\n%s", text)
	}

	var jsonBuf bytes.Buffer
	if err := renderMoves(&jsonBuf, r, true); err != nil {
		t.Fatal(err)
	}
	var decoded code.ComponentMoves
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if decoded.Query != "component-moves" || decoded.Useful != 1 || len(decoded.Moves) != 1 || len(decoded.Rejected) != 1 {
		t.Errorf("decoded = %+v", decoded)
	}
}

func TestSelectMoveLimit(t *testing.T) {
	dir := t.TempDir()
	archDir := filepath.Join(dir, "architecture")
	if err := os.MkdirAll(archDir, 0o750); err != nil {
		t.Fatal(err)
	}
	oversized := bytes.Repeat([]byte("# pad\n"), (model.ModelLimit/6)+10)
	if err := os.WriteFile(filepath.Join(archDir, "model.yaml"), oversized, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	status := run(t.Context(), []string{"inspect", "-components", "-propose", "api", "-select", "package:example.com/m/a:store"}, os.DirFS(dir), dir, testEnv(""), &out, &errOut)
	if status != 1 || out.Len() != 0 || errOut.String() != "starchart inspect: model exceeds 1 MiB\n" {
		t.Errorf("status=%d out=%q err=%q, want 1, empty, model exceeds 1 MiB", status, out.String(), errOut.String())
	}
}
