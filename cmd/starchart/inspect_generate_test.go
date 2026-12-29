package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

const fixtureDecisions = `version: 1
system: {id: m, name: M, description: A module.}
containers:
  - {id: app, name: App, technology: Go, description: The program.}
layers:
  - {id: core, directory: internal/core, description: The core.}
components:
  - {id: rules, containers: [app], description: The rules., candidate: internal/core}
`

// partialDecisions extend the model of suggestFixture, which has no components.
const partialDecisions = `version: 1
components:
  - {id: rules, containers: [app], description: The rules., candidate: internal/core}
`

func generateCommandFixture(t *testing.T) string {
	t.Helper()
	dir := suggestFixture(t)
	writeFile(t, filepath.Join(dir, "decisions.yaml"), fixtureDecisions)
	writeFile(t, filepath.Join(dir, "partial.yaml"), partialDecisions)
	return dir
}

func runGenerate(t *testing.T, dir string, args ...string) (status int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	status = run(t.Context(), append([]string{"inspect", "-generate"}, args...), nil, dir, testEnv(""), &out, &errOut)
	return status, out.String(), errOut.String()
}

func TestGenerateArguments(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want inspectOptions
	}{
		{[]string{"-generate", "d.yaml"}, inspectOptions{generate: "d.yaml"}},
		{[]string{"--generate=a/d.yaml", "-model", "a/m.yaml", "-tests=false", "--"}, inspectOptions{generate: "a/d.yaml", model: "a/m.yaml"}},
	} {
		if got, err := parseInspect(tc.args); err != nil || !equalOptions(got, tc.want) {
			t.Errorf("parse(%q) = %+v, %v", tc.args, got, err)
		}
	}
	for _, args := range [][]string{
		{"-generate"},
		{"-generate", ""},
		{"-generate", "-json"},
		{"-generate", "-model", "m.yaml"},
		{"-generate", "../d.yaml"},
		{"-generate", "/d.yaml"},
		{"-generate", "a b.yaml"},
		{"-generate", "d.yaml", "-model", "-json"},
		{"-generate", "d.yaml", "-tests"},
		{"-generate", "d.yaml", "-json"},
		{"-generate", "d.yaml", "operand"},
		{"-generate", "d.yaml", "-suggest"},
		{"-generate", "d.yaml", "-components"},
		{"-generate", "d.yaml", "-api", "linux"},
		{"-generate", "d.yaml", "-path", "example.com/m", "example.com/m"},
		{"-generate", "d.yaml", "-base", "b.json"},
	} {
		if got, err := parseInspect(args); !errors.Is(err, errInspectArguments) || !equalOptions(got, inspectOptions{}) {
			t.Errorf("parse(%q) = %+v, %v", args, got, err)
		}
	}
}

func TestGenerateInputPaths(t *testing.T) {
	dir := generateCommandFixture(t)
	outside := filepath.Join(t.TempDir(), "private_marker.yaml")
	writeFile(t, outside, fixtureDecisions)
	for link, target := range map[string]string{"outside.yaml": outside, "inside.yaml": "decisions.yaml", "linked": "internal"} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(dir, "internal/decisions.yaml"), fixtureDecisions)
	writeFile(t, filepath.Join(dir, "large.yaml"), fixtureDecisions+strings.Repeat("#", model.ModelLimit))
	for name, want := range map[string]string{
		"outside.yaml": "cannot read decisions", "inside.yaml": "cannot read decisions", "linked/decisions.yaml": "cannot read decisions",
		"private_dir": "cannot read decisions", "absent.yaml": "cannot read decisions", "large.yaml": "decisions exceeds 1 MiB",
	} {
		if status, out, errOut := runGenerate(t, dir, name); status != 1 || out != "" || errOut != "starchart inspect: "+want+"\n" {
			t.Errorf("decisions %q = %d %q %q", name, status, out, errOut)
		}
	}
	for _, name := range []string{"outside.yaml", "linked/model.yaml", "private_dir"} {
		if status, out, errOut := runGenerate(t, dir, "partial.yaml", "-model", name); status != 1 || out != "" || errOut != "starchart inspect: cannot read model\n" {
			t.Errorf("model %q = %d %q %q", name, status, out, errOut)
		}
	}
	if status, out, errOut := runGenerate(t, dir, "internal/decisions.yaml"); status != 0 || !strings.HasPrefix(out, "version: 2\n") {
		t.Errorf("regular file = %d %q %q", status, out, errOut)
	}
}

func TestGenerateReadOnly(t *testing.T) {
	dir := generateCommandFixture(t)
	writeFile(t, filepath.Join(dir, "conflict.yaml"), "version: 1\nlayers:\n  - {id: core, directory: other, description: Other.}\n")
	before := readTree(t, dir)
	for _, tc := range []struct {
		args   []string
		status int
	}{
		{[]string{"decisions.yaml"}, 0},
		{[]string{"partial.yaml", "-model", "model.yaml"}, 0},
		{[]string{"conflict.yaml", "-model", "model.yaml"}, 1},
	} {
		first, model1, list1 := runGenerate(t, dir, tc.args...)
		second, model2, list2 := runGenerate(t, dir, tc.args...)
		if first != tc.status || second != tc.status || model1 != model2 || list1 != list2 || (model1 == "") != (tc.status == 1) || list1 == "" {
			t.Errorf("generate(%q) = %d %q %q, then %d %q %q", tc.args, first, model1, list1, second, model2, list2)
		}
	}
	if diff := cmp.Diff(before, readTree(t, dir)); diff != "" {
		t.Fatal(diff)
	}
}

func TestGenerateOutputErrors(t *testing.T) {
	dir := generateCommandFixture(t)
	args := []string{"inspect", "-generate", "decisions.yaml"}
	for _, stderr := range []io.Writer{failWriter{}, shortInspectWriter{}} {
		var out bytes.Buffer
		if status := run(t.Context(), args, nil, dir, testEnv(""), &out, stderr); status != 1 || out.Len() != 0 {
			t.Errorf("failed list = %d %q, want no model", status, out.String())
		}
	}
	for _, stdout := range []io.Writer{failWriter{}, shortInspectWriter{}} {
		var errOut bytes.Buffer
		if status := run(t.Context(), args, nil, dir, testEnv(""), stdout, &errOut); status != 1 || !strings.HasSuffix(errOut.String(), "starchart inspect: cannot write report\n") {
			t.Errorf("failed model = %d %q", status, errOut.String())
		}
	}
}

func TestGenerateHostileFields(t *testing.T) {
	const hostile = "a\nproposal \x1b[31m"
	g := code.Generation{
		Scope:      code.InspectionScope{Module: "example.com/m", Tests: true},
		Gaps:       []string{},
		Proposals:  []code.Proposal{{Field: "layers.uses", ID: hostile, Value: hostile, Imports: []code.ImportSite{{Path: hostile, File: hostile, Line: 3}, {Path: hostile, File: hostile, Line: 4, Test: true}}}},
		Unresolved: []finding.Finding{{Location: hostile, Rule: "layer", Message: hostile, Fix: hostile}},
	}
	var out bytes.Buffer
	if err := renderGeneration(&out, g); err != nil {
		t.Fatal(err)
	}
	const quoted = `"a\nproposal \u001b[31m"`
	want := "query \"generate\" version=\"1\"\nscope \"example.com/m\" go=null goos=null goarch=null tags=null cgo=null tests=true\ngaps []\n" +
		"proposal \"layers.uses\" " + quoted + " " + quoted + "\n  import " + quoted + " at " + quoted + ":3\n  test import " + quoted + " at " + quoted + ":4\n" +
		"unresolved " + quoted + " \"layer\" " + quoted + " " + quoted + "\n"
	if diff := cmp.Diff(want, out.String()); diff != "" {
		t.Fatal(diff)
	}
	for budget := range strings.Count(want, "\n") {
		if err := renderGeneration(&budgetInspectionWriter{remaining: budget}, g); err == nil {
			t.Errorf("write error %d is lost", budget)
		}
	}
}

func TestGenerateSecretMarkerIsolation(t *testing.T) {
	dir := generateCommandFixture(t)
	const marker = "private_credential_sentinel_204"
	t.Setenv("GH_TOKEN", marker)
	t.Setenv("GITHUB_TOKEN", marker)
	if status, out, errOut := runGenerate(t, dir, "decisions.yaml"); status != 0 || strings.Contains(out+errOut, marker) {
		t.Errorf("environment = %d %q %q", status, out, errOut)
	}
	writeFile(t, filepath.Join(dir, "bad.yaml"), marker+": [")
	if status, out, errOut := runGenerate(t, dir, "bad.yaml"); status != 1 || out != "" || errOut != "starchart inspect: cannot parse decisions\n" {
		t.Errorf("decisions = %d %q %q", status, out, errOut)
	}
	for _, content := range []string{marker + ": [", marker + ": 1\n", strings.Replace(fixtureModel, "uses: []", "uses: [private-marker]", 1)} {
		writeFile(t, filepath.Join(dir, "bad.yaml"), content)
		if status, out, errOut := runGenerate(t, dir, "partial.yaml", "-model", "bad.yaml"); status != 1 || out != "" || errOut != "starchart inspect: check the architecture model\n" {
			t.Errorf("model = %d %q %q", status, out, errOut)
		}
	}
	writeFile(t, filepath.Join(dir, "internal/core/p.go"), "package core\nvar _ = "+marker+"\n")
	if status, out, errOut := runGenerate(t, dir, "decisions.yaml"); status != 1 || out != "" || errOut != "starchart inspect: check the Go build and its dependencies\n" {
		t.Errorf("source = %d %q %q", status, out, errOut)
	}
}

func TestGenerateCanceled(t *testing.T) {
	dir := generateCommandFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out, errOut bytes.Buffer
	if status := run(ctx, []string{"inspect", "-generate", "decisions.yaml"}, nil, dir, testEnv(""), &out, &errOut); status != 1 || out.Len() != 0 || errOut.String() != "starchart inspect: inspection canceled\n" {
		t.Errorf("canceled = %d %q %q", status, out.String(), errOut.String())
	}
}
