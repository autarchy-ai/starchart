package code

import (
	"context"
	"errors"
	"os"
	"runtime"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/autarchy-ai/starchart/internal/model"
)

func componentModel() *model.Model {
	return &model.Model{
		Module:      "example.com/m",
		TestSupport: []string{"example.com/m/testkit/...", "example.com/m/kit"},
		Components: []model.Component{
			{ID: "e", Packages: []string{"example.com/m/e"}},
			{ID: "d", Packages: []string{"example.com/m/d"}},
			{ID: "c", Packages: []string{"example.com/m/c"}},
			{ID: "b", Packages: []string{"example.com/m/b/..."}},
			{ID: "a", Packages: []string{"example.com/m/a/..."}},
		},
	}
}

func componentFixture(t *testing.T) string {
	t.Helper()
	return inspectFixture(t, map[string]string{
		"go.mod":       "module example.com/m\n\ngo 1.27.0\n",
		"a/a.go":       "package a\nimport ( _ \"example.com/m/b\"; _ \"example.com/m/b\"; _ \"fmt\"; _ \"example.com/m/a/x\" )\n",
		"a/a2.go":      "package a\nimport _ \"example.com/m/b\"\n",
		"a/a_test.go":  "package a\nimport _ \"example.com/m/d\"\nvar _ = missing\n",
		"a/x/x.go":     "package x\nimport _ \"example.com/m/b\"\nimport _ \"example.com/m/c\"\n",
		"a/z/z.go":     "package z\n",
		"b/b.go":       "package b\nimport _ \"example.com/m/c\"\nimport _ \"example.com/m/testkit\"\n",
		"b/y/y.go":     "package y\nimport _ \"example.com/m/a/z\"\n",
		"c/c.go":       "package c\n",
		"d/d.go":       "package d\n",
		"testkit/t.go": "package testkit\nimport _ \"example.com/m/d\"\n",
	})
}

// eachTarget runs check without and with GOOS and GOARCH, for any values that the caller gives them.
// It gives check the exact target scope and gaps of componentFixture.
func eachTarget(t *testing.T, check func(t *testing.T, scope InspectionScope, gaps []string)) {
	t.Helper()
	scope := InspectionScope{Module: "example.com/m", GoVersion: new(runtime.Version()), Tags: []string{}, Cgo: new(false)}
	t.Run("target absent", func(t *testing.T) {
		for _, key := range []string{"GOOS", "GOARCH"} {
			// Setenv restores the value of the caller after the test.
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
		check(t, scope, []string{"goarch", "goos"})
	})
	t.Run("target present", func(t *testing.T) {
		t.Setenv("GOOS", "linux")
		t.Setenv("GOARCH", "amd64")
		scope.GOOS, scope.GOARCH = new("linux"), new("amd64")
		check(t, scope, []string{})
	})
}

func componentSites(file string, positions ...[2]int) []InspectionSite {
	var sites []InspectionSite
	for _, p := range positions {
		sites = append(sites, InspectionSite{File: file, Line: p[0], Column: p[1]})
	}
	return sites
}

// wantComponents is the hand-counted result of componentFixture.
func wantComponents() ([]ComponentAssignment, []ComponentCoupling, []ComponentEdge) {
	const m = "example.com/m/"
	assignments := []ComponentAssignment{
		{m + "a", "a"}, {m + "a/x", "a"}, {m + "a/z", "a"}, {m + "b", "b"}, {m + "b/y", "b"}, {m + "c", "c"}, {m + "d", "d"},
	}
	rows := []ComponentCoupling{
		{ID: "a", Incoming: 1, Outgoing: 2, OutgoingRatio: new(2.0 / 3), IncomingFrom: []string{"b"}, OutgoingTo: []string{"b", "c"}, Groups: [][]string{{m + "a", m + "a/x"}, {m + "a/z"}}},
		{ID: "b", Incoming: 1, Outgoing: 2, OutgoingRatio: new(2.0 / 3), IncomingFrom: []string{"a"}, OutgoingTo: []string{"a", "c"}, Groups: [][]string{{m + "b"}, {m + "b/y"}}},
		{ID: "c", Incoming: 2, Outgoing: 0, OutgoingRatio: new(0.0), IncomingFrom: []string{"a", "b"}, OutgoingTo: []string{}, Groups: [][]string{{m + "c"}}},
		{ID: "d", IncomingFrom: []string{}, OutgoingTo: []string{}, Groups: [][]string{{m + "d"}}},
		{ID: "e", IncomingFrom: []string{}, OutgoingTo: []string{}, Groups: [][]string{}},
	}
	edges := []ComponentEdge{
		{From: "a", To: "b", Imports: []ComponentImport{
			{From: m + "a", To: m + "b", Sites: append(componentSites("a/a.go", [2]int{2, 12}, [2]int{2, 33}), componentSites("a/a2.go", [2]int{2, 10})...)},
			{From: m + "a/x", To: m + "b", Sites: componentSites("a/x/x.go", [2]int{2, 10})},
		}},
		{From: "a", To: "c", Imports: []ComponentImport{{From: m + "a/x", To: m + "c", Sites: componentSites("a/x/x.go", [2]int{3, 10})}}},
		{From: "b", To: "a", Imports: []ComponentImport{{From: m + "b/y", To: m + "a/z", Sites: componentSites("b/y/y.go", [2]int{2, 10})}}},
		{From: "b", To: "c", Imports: []ComponentImport{{From: m + "b", To: m + "c", Sites: componentSites("b/b.go", [2]int{2, 10})}}},
	}
	return assignments, rows, edges
}

// wantInternal is the hand-counted list of imports within one component of componentFixture.
func wantInternal() []ComponentEdge {
	const m = "example.com/m/"
	return []ComponentEdge{{From: "a", To: "a", Imports: []ComponentImport{{From: m + "a", To: m + "a/x", Sites: componentSites("a/a.go", [2]int{2, 63})}}}}
}

func TestComponentMeasurement(t *testing.T) {
	dir, m := componentFixture(t), componentModel()
	t.Setenv("GOOS", "linux")
	t.Setenv("GOARCH", "amd64")
	assignments, rows, edges := wantComponents()
	r, err := InspectComponents(t.Context(), dir, m, "")
	if err != nil {
		t.Fatal(err)
	}
	want := ComponentInspection{
		Query: "components", Version: "4",
		Scope:       InspectionScope{Module: "example.com/m", GoVersion: new(runtime.Version()), GOOS: new("linux"), GOARCH: new("amd64"), Tags: []string{}, Cgo: new(false)},
		Gaps:        []string{},
		TestSupport: []string{"example.com/m/kit", "example.com/m/testkit/..."},
		Assignments: assignments, Components: rows, Edges: edges, Internal: wantInternal(),
		Cycles: []ComponentCycle{{Members: []string{"a", "b"}, Path: []ComponentEdge{edges[0], edges[2]}}},
	}
	if diff := cmp.Diff(want, r); diff != "" {
		t.Error(diff)
	}
	if diff := cmp.Diff(componentModel(), m); diff != "" {
		t.Errorf("measurement changed the model: %s", diff)
	}

	// The filter keeps the full counts, the edges in both directions and every assignment.
	want.Component = new("b")
	want.Components = rows[1:2]
	want.Edges = []ComponentEdge{edges[0], edges[2], edges[3]}
	want.Internal = []ComponentEdge{}
	r, err = InspectComponents(t.Context(), dir, m, "b")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, r); diff != "" {
		t.Error(diff)
	}
	r, err = InspectComponents(t.Context(), dir, m, "d")
	if err != nil || len(r.Edges) != 0 || r.Edges == nil || len(r.Components) != 1 || r.Cycles == nil || len(r.Cycles) != 0 || r.Components[0].Incoming+r.Components[0].Outgoing != 0 {
		t.Errorf("isolated component = %+v, %v", r, err)
	}
}

func componentInventory(imports ...InspectionImport) Inspection {
	return Inspection{Scope: InspectionScope{Module: "example.com/m"}, Gaps: []string{"goVersion", "tags"}, Packages: []InspectionPackage{
		{Path: "example.com/m/a", Files: []InspectionFile{{Path: new("a.go"), Imports: imports}}},
		{Path: "example.com/m/b"},
	}}
}

func componentImport(path, kind string) InspectionImport {
	return InspectionImport{Path: path, Kind: kind, Line: new(2), Column: new(8)}
}

func TestComponentEvidence(t *testing.T) {
	noLine, noColumn := componentImport("example.com/m/b", "main"), componentImport("example.com/m/b", "main")
	noLine.Line, noColumn.Column = nil, nil
	noFile := componentInventory(componentImport("example.com/m/b", "main"))
	noFile.Packages[0].Files[0].Path = nil
	noOwner := componentInventory()
	noOwner.Packages = append(noOwner.Packages, InspectionPackage{Path: "example.com/m/other"})
	foreign := componentInventory()
	foreign.Scope.Module = "example.com/other"
	for name, tc := range map[string]struct {
		inventory Inspection
		want      error
	}{
		"missing owner":  {noOwner, ErrComponentNoOwner},
		"foreign module": {foreign, ErrComponentModule},
		"unknown import": {componentInventory(componentImport("example.com/x", "unknown")), ErrInspectionIncomplete},
		"absent target":  {componentInventory(componentImport("example.com/m/c", "main")), ErrInspectionIncomplete},
		"missing file":   {noFile, ErrInspectionIncomplete},
		"missing line":   {componentInventory(noLine), ErrInspectionIncomplete},
		"missing column": {componentInventory(noColumn), ErrInspectionIncomplete},
	} {
		// Component d is outside the incomplete evidence, but the filter cannot hide it.
		for _, id := range []string{"", "d"} {
			r, err := measureComponents(t.Context(), tc.inventory, componentModel(), id)
			if !errors.Is(err, tc.want) || r.Query != "" {
				t.Errorf("%s with filter %q = %+v, %v; want %v", name, id, r, err, tc.want)
			}
		}
	}
}

func TestComponentExcludedImports(t *testing.T) {
	r, err := measureComponents(t.Context(), componentInventory(
		componentImport("fmt", "standard"), componentImport("example.com/x", "dependency"), componentImport("C", "cgo"),
		componentImport("example.com/m/testkit/sub", "main"),
	), componentModel(), "")
	if err != nil || r.Query != "components" || len(r.Edges) != 0 {
		t.Fatalf("excluded imports = %+v, %v", r, err)
	}
	// Two records of one physical site are one site.
	b := componentImport("example.com/m/b", "main")
	r, err = measureComponents(t.Context(), componentInventory(b, b), componentModel(), "")
	if err != nil || len(r.Edges) != 1 || len(r.Edges[0].Imports) != 1 || len(r.Edges[0].Imports[0].Sites) != 1 {
		t.Fatalf("duplicate site = %+v, %v", r, err)
	}
	checkMeasures(t, r.Components[0], 1, 1)
	m := componentModel()
	m.TestSupport = nil
	if r, err = measureComponents(t.Context(), componentInventory(), m, ""); err != nil || r.TestSupport == nil {
		t.Fatalf("absent test support = %+v, %v", r, err)
	}
}

// checkMeasures requires a defined ratio and a number of groups.
func checkMeasures(t *testing.T, c ComponentCoupling, ratio float64, groups int) {
	t.Helper()
	if c.OutgoingRatio == nil || *c.OutgoingRatio != ratio || len(c.Groups) != groups {
		t.Errorf("measures = %+v, want ratio %v and %d groups", c, ratio, groups)
	}
}

// TestComponentSupportGroups shows that a test support package joins no groups.
func TestComponentSupportGroups(t *testing.T) {
	file := func(name string, imports ...InspectionImport) []InspectionFile {
		return []InspectionFile{{Path: new(name), Imports: imports}}
	}
	inventory := Inspection{Scope: InspectionScope{Module: "example.com/m"}, Packages: []InspectionPackage{
		{Path: testModule + "a/x", Files: file("a/x/x.go", componentImport(testModule+"kit", "main"))},
		{Path: testModule + "a/y"},
		{Path: testModule + "kit", Files: file("kit/kit.go", componentImport(testModule+"a/y", "main"), componentImport(testModule+"a/x", "main"))},
	}}
	groups := func(m *model.Model) [][]string {
		r, err := measureComponents(t.Context(), inventory, m, "a")
		if err != nil {
			t.Fatal(err)
		}
		return r.Components[0].Groups
	}
	wantDiff(t, "test support", [][]string{{testModule + "a/x"}, {testModule + "a/y"}}, groups(componentModel()))
	// The same package joins the groups if it is production code of the component.
	production := componentModel()
	production.TestSupport = nil
	production.Components[4].Packages = append(production.Components[4].Packages, testModule+"kit")
	wantDiff(t, "production", [][]string{{testModule + "a/x", testModule + "a/y", testModule + "kit"}}, groups(production))
}

func componentRow(t *testing.T, r ComponentInspection, id string) ComponentCoupling {
	t.Helper()
	i := slices.IndexFunc(r.Components, func(c ComponentCoupling) bool { return c.ID == id })
	if i < 0 {
		t.Fatalf("no component %q", id)
	}
	return r.Components[i]
}

func TestComponentGroups(t *testing.T) {
	owners := map[string]string{
		"joined/a": "joined", "joined/b": "joined", "joined/c": "joined", "joined/d": "joined",
		"split/a": "split", "split/b": "split", "split/c": "split", "split/d": "split", "top": "top", "base": "base",
	}
	neighbors := []string{"top>joined/a", "top>split/a", "joined/d>base", "split/d>base"}
	joined := [][]string{{testModule + "joined/a", testModule + "joined/b", testModule + "joined/c", testModule + "joined/d"}}
	split := [][]string{{testModule + "split/a", testModule + "split/c"}, {testModule + "split/b", testModule + "split/d"}}
	// The second list reverses each internal import and the order.
	for _, internal := range [][]string{
		{"joined/a>joined/b", "joined/b>joined/c", "joined/c>joined/d", "split/a>split/c", "split/b>split/d"},
		{"split/d>split/b", "split/c>split/a", "joined/d>joined/c", "joined/c>joined/b", "joined/b>joined/a"},
	} {
		r := completeReport(owners, []string{"idle"}, slices.Concat(neighbors, internal)...)
		for id, want := range map[string][][]string{
			"joined": joined, "split": split, "top": {{testModule + "top"}}, "idle": {},
		} {
			wantDiff(t, id, want, componentRow(t, r, id).Groups)
		}
		a, b := componentRow(t, r, "joined"), componentRow(t, r, "split")
		if a.Incoming != 1 || a.Outgoing != 1 || b.Incoming != 1 || b.Outgoing != 1 {
			t.Errorf("neighbor counts = %+v and %+v", a, b)
		}
	}
	// A connection through a different component does not join packages.
	r := completeReport(map[string]string{"a/x": "a", "a/y": "a", "b": "b"}, nil, "a/x>b", "b>a/y")
	wantDiff(t, "indirect connection", [][]string{{testModule + "a/x"}, {testModule + "a/y"}}, componentRow(t, r, "a").Groups)
}

func TestComponentOutgoingRatio(t *testing.T) {
	owners := map[string]string{"source": "source", "sink": "sink", "both": "both", "other/a": "other", "other/b": "other", "alone": "alone"}
	ratios := func(imports ...string) map[string]*float64 {
		result := map[string]*float64{}
		for _, c := range completeReport(owners, []string{"idle"}, imports...).Components {
			result[c.ID] = c.OutgoingRatio
		}
		return result
	}
	// Component both has other in each direction and also uses sink: 2 / (1 + 2).
	wantDiff(t, "ratios", map[string]*float64{
		"source": new(1.0), "sink": new(0.0), "both": new(2.0 / 3), "other": new(0.5), "alone": nil, "idle": nil,
	}, ratios("source>sink", "source>sink", "both>other/a", "other/b>both", "both>sink"))
	wantDiff(t, "reversed edge", map[string]*float64{
		"source": new(0.0), "sink": new(1.0), "both": nil, "other": nil, "alone": nil, "idle": nil,
	}, ratios("sink>source"))
}

func TestComponentSelection(t *testing.T) {
	// The directory does not exist, so each error precedes the load.
	if _, err := InspectComponents(t.Context(), "/no/such/dir", componentModel(), "x"); !errors.Is(err, ErrComponentUnknown) {
		t.Errorf("unknown component = %v", err)
	}
	if _, err := InspectComponents(t.Context(), "/no/such/dir", &model.Model{}, ""); !errors.Is(err, ErrComponentsEmpty) {
		t.Errorf("no components = %v", err)
	}
	if _, err := InspectComponents(t.Context(), "/no/such/dir", componentModel(), "a"); !errors.Is(err, ErrInspectionRoot) {
		t.Errorf("load error = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := measureComponents(ctx, componentInventory(), componentModel(), ""); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled measurement = %v", err)
	}
}

func TestComponentOrder(t *testing.T) {
	r := componentInventory(componentImport("example.com/m/b", "main"), componentImport("example.com/m/b", "main"))
	r.Packages[0].Files[0].Imports[0].Line = new(10)
	r.Packages[1].Files = []InspectionFile{{Path: new("b.go"), Imports: []InspectionImport{componentImport("example.com/m/a", "main")}}}
	want, err := measureComponents(t.Context(), r, componentModel(), "")
	if err != nil || len(want.Edges) != 2 {
		t.Fatalf("measurement = %+v, %v", want, err)
	}
	if sites := want.Edges[0].Imports[0].Sites; len(sites) != 2 || sites[0].Line != 2 || sites[1].Line != 10 {
		t.Errorf("sites = %+v", sites)
	}
	slices.Reverse(r.Packages)
	got, err := measureComponents(t.Context(), r, componentModel(), "")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
}
