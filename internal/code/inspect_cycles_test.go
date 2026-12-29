package code

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func pathText(path []ComponentEdge) string {
	steps := make([]string, 0, len(path))
	for _, e := range path {
		steps = append(steps, e.From+">"+e.To)
	}
	return strings.Join(steps, " ")
}

func cycleText(c ComponentCycle) string {
	return strings.Join(c.Members, ",") + " by " + pathText(c.Path)
}

// cycleTexts gives one line for each change. Each line has the base cycles and the current cycle.
func cycleTexts(r ComponentComparison) []string {
	lines := []string{}
	for _, c := range r.Cycles {
		parts := []string{c.Change}
		if c.Cause != nil {
			parts[0] += " " + *c.Cause
		}
		for _, b := range c.Base {
			parts = append(parts, "base "+cycleText(b))
		}
		if c.Current != nil {
			parts = append(parts, "current "+cycleText(*c.Current))
		}
		lines = append(lines, strings.Join(parts, " | "))
	}
	return lines
}

func TestComponentCycles(t *testing.T) {
	owners := map[string]string{"a": "a", "b": "b", "c": "c", "d": "d", "e": "e", "x": "a"}
	// Component e only uses a cycle, and the import between the two cycles goes in one direction.
	r := completeReport(owners, []string{"idle"}, "d>c", "c>d", "b>a", "a>b", "b>c", "e>a", "a>x")
	wantDiff(t, "cycles", []ComponentCycle{
		{Members: []string{"a", "b"}, Path: []ComponentEdge{testEdge("a", "b", testImport("a", "b", 4)), testEdge("b", "a", testImport("b", "a", 3))}},
		{Members: []string{"c", "d"}, Path: []ComponentEdge{testEdge("c", "d", testImport("c", "d", 2)), testEdge("d", "c", testImport("d", "c", 1))}},
	}, r.Cycles)

	// The path is a witness and can omit a member.
	r = completeReport(owners, nil, "a>b", "b>a", "b>c", "c>b")
	if len(r.Cycles) != 1 || cycleText(r.Cycles[0]) != "a,b,c by a>b b>a" {
		t.Errorf("joined cycle = %+v", r.Cycles)
	}
	if r = completeReport(owners, nil, "a>b", "a>x"); r.Cycles == nil || len(r.Cycles) != 0 {
		t.Errorf("no cycle = %+v", r.Cycles)
	}

	// The filter keeps only the cycles of the component and does not change their paths.
	r = completeReport(owners, nil, "a>b", "b>c", "c>a", "d>e", "e>d")
	r.selectComponent("a")
	if len(r.Cycles) != 1 || cycleText(r.Cycles[0]) != "a,b,c by a>b b>c c>a" {
		t.Errorf("filtered cycles = %+v", r.Cycles)
	}
}

func TestCompareCycles(t *testing.T) {
	owners := map[string]string{"a": "a", "b": "b", "c": "c", "d": "d", "e": "e"}
	for name, tc := range map[string]struct {
		base, current string
		want          []string
	}{
		"none":     {"a>b", "a>b b>c", []string{}},
		"existing": {"a>b b>a", "a>b b>a a>c", []string{"existing | base a,b by a>b b>a | current a,b by a>b b>a"}},
		"new edge between old members": {
			"a>b b>c c>a", "a>b b>c c>a b>a",
			[]string{"existing | base a,b,c by a>b b>c c>a | current a,b,c by a>b b>a"},
		},
		"independent new": {"a>b b>a c>d", "a>b b>a c>d d>c", []string{
			"existing | base a,b by a>b b>a | current a,b by a>b b>a",
			"new code | current c,d by d>c c>d",
		}},
		"expanded": {"a>b b>a", "a>b b>a b>c c>b", []string{"expanded code | base a,b by a>b b>a | current a,b,c by b>c c>b"}},
		"joined": {
			"a>b b>a c>d d>c", "a>b b>a c>d d>c b>c c>a",
			[]string{"expanded code | base a,b by a>b b>a | base c,d by c>d d>c | current a,b,c,d by b>c c>a a>b"},
		},
		"divided": {"a>b b>a c>d d>c b>c d>a", "a>b b>a c>d d>c b>c", []string{
			"split | base a,b,c,d by a>b b>a | current a,b by a>b b>a",
			"split | base a,b,c,d by a>b b>a | current c,d by c>d d>c",
		}},
		"smaller": {"a>b b>a b>c c>b", "a>b b>a b>c", []string{"split | base a,b,c by a>b b>a | current a,b by a>b b>a"}},
		"divided with a new member": {
			"a>b b>a b>c c>b", "a>b b>a b>d d>b",
			[]string{"expanded code | base a,b,c by a>b b>a | current a,b,d by b>d d>b"},
		},
		"resolved": {"a>b b>c c>a d>e", "a>b b>c d>e e>d", []string{
			"new code | current d,e by e>d d>e",
			"resolved | base a,b,c by a>b b>c c>a",
		}},
	} {
		base, current := completeReport(owners, nil, strings.Fields(tc.base)...), completeReport(owners, nil, strings.Fields(tc.current)...)
		wantDiff(t, name, tc.want, cycleTexts(compareReports(t, base, current)))
	}

	// A resolved cycle keeps the sites of the base report.
	r := compareReports(t, completeReport(owners, nil, "a>b", "b>a"), completeReport(owners, nil, "a>b"))
	wantDiff(t, "resolved cycle", []CycleChange{{Change: "resolved", Base: []ComponentCycle{{
		Members: []string{"a", "b"},
		Path:    []ComponentEdge{testEdge("a", "b", testImport("a", "b", 1)), testEdge("b", "a", testImport("b", "a", 2))},
	}}}}, r.Cycles)
}

// TestCompareCyclePath has a new edge between two old members before the edge that adds a member.
func TestCompareCyclePath(t *testing.T) {
	owners := map[string]string{"a": "a", "b": "b", "c": "c", "d": "d"}
	base := completeReport(owners, nil, "a>b", "b>c", "c>a")
	current := completeReport(owners, nil, "a>b", "b>c", "c>a", "a>c", "c>d", "d>a")
	wantDiff(t, "path", []string{"expanded code | base a,b,c by a>b b>c c>a | current a,b,c,d by c>d d>a a>c"}, cycleTexts(compareReports(t, base, current)))
}

func TestCompareCycleCause(t *testing.T) {
	for name, tc := range map[string]struct {
		baseOwners, owners map[string]string
		base, current      string
		want               []string
	}{
		"ownership only": {
			map[string]string{"a": "a", "s": "a", "b": "b"}, map[string]string{"a": "a", "s": "b", "b": "b"},
			"s>a a>b", "s>a a>b",
			[]string{"new ownership | current a,b by b>a a>b"},
		},
		"ownership and a necessary import": {
			map[string]string{"a": "a", "s": "a", "b": "b"}, map[string]string{"a": "a", "s": "b", "b": "b"},
			"a>b", "a>b s>a",
			[]string{"new code | current a,b by b>a a>b"},
		},
		"ownership and a further import": {
			map[string]string{"a": "a", "s": "a", "b": "b"}, map[string]string{"a": "a", "s": "b", "b": "b"},
			"s>a a>b", "s>a a>b b>a",
			[]string{"new ownership | current a,b by b>a a>b"},
		},
		"renamed component": {
			map[string]string{"a": "a", "b": "old"}, map[string]string{"a": "a", "b": "renamed"},
			"a>b b>a", "a>b b>a",
			[]string{"expanded ownership | base a,old by a>old old>a | current a,renamed by a>renamed renamed>a"},
		},
		"import in place of a removed package": {
			map[string]string{"a1": "c", "a2": "a", "p": "a", "b": "b"}, map[string]string{"a1": "a", "a2": "a", "b": "b"},
			"a1>b b>p", "a1>b b>a2",
			[]string{"new code | current a,b by a>b b>a"},
		},
	} {
		base, current := completeReport(tc.baseOwners, []string{"c"}, strings.Fields(tc.base)...), completeReport(tc.owners, []string{"c"}, strings.Fields(tc.current)...)
		wantDiff(t, name, tc.want, cycleTexts(compareReports(t, base, current)))
	}
}

func TestCycleRegressed(t *testing.T) {
	for change, want := range map[string]bool{"existing": false, "new": true, "expanded": true, "split": false, "resolved": false} {
		r := ComponentComparison{Cycles: []CycleChange{{Change: "existing"}, {Change: change}}}
		if r.Regressed() != want {
			t.Errorf("%s = %t", change, !want)
		}
	}
	if r := (ComponentComparison{}); r.Regressed() {
		t.Error("no cycle is a regression")
	}
}

func TestComponentBaseCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r, err := parseComponentBase(ctx, encodeReport(t, sampleReport()))
	if !errors.Is(err, context.Canceled) || !cmp.Equal(r, ComponentInspection{}) {
		t.Errorf("canceled base = %+v, %v", r, err)
	}
}
