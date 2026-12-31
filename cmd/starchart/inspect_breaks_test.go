package main

import (
	"io"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/finding"
)

func TestBreaksArguments(t *testing.T) {
	for _, args := range []string{"-components -component a -breaks", "-breaks -components -edge a:b", "-breaks=false"} {
		if _, err := parseInspect(strings.Fields(args)); err != nil {
			t.Error(args, err)
		}
	}
	for _, args := range []string{"-breaks", "-components -breaks", "-components -base b -breaks", "-impact -base b -package m/a -breaks", "-components -edge a:b -breaks -model m", "-components -edge a:b -breaks -omit m/a:m/b", "-components -component a -tests -breaks", "-components -omit m/a:m/b -omit m/a:m/b", "-components -omit m/a:m/b -omit ../a:m/b"} {
		if status, out, _ := runCommand(t, strings.Fields("inspect "+args), nil); status != 2 || out != "" {
			t.Error(args, status, out)
		}
	}
}

func TestBreaksReadOnly(t *testing.T) {
	dir := trialFixture(t)
	before := readTree(t, dir)
	for _, id := range []string{"core", "absent"} {
		status, out, msg := runTrial(t.Context(), dir, "-component", id, "-breaks", "-json")
		if id == "core" && (status != 0 || !strings.Contains(out, `"options":[]`)) || id == "absent" && (status != 1 || out != "") {
			t.Error(id, status, out, msg)
		}
		if diff := cmp.Diff(before, readTree(t, dir)); diff != "" {
			t.Error(diff)
		}
	}
}

func TestBreaksOutput(t *testing.T) {
	p := code.ComponentImport{From: "a\"\n\x1b.go"}
	e := []code.ComponentEdge{{Imports: []code.ComponentImport{p}}}
	r := code.ComponentBreaks{Path: e, Findings: []finding.Finding{{}}, Omissions: []code.SingleOmission{{Omitted: p, Remaining: e}}, Options: []code.BreakOption{{Remove: e, Cycles: []code.ComponentCycle{{Path: e}}, Findings: code.FindingChanges{Removed: []finding.Finding{{}}}}}}
	for _, jsonOutput := range []bool{true, false} {
		checkRenderer(t, "breaks", func(w io.Writer) error { return renderBreaks(w, r, jsonOutput) })
	}
}
