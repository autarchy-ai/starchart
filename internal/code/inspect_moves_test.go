package code

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

// movesExample returns the model, production build, and full graph from the
// component-moves design example:
//   - layer "core" (internal): api (client, format, types), store (store), queue (queue)
//   - layer "web" (web, uses core): web (web)
//   - api depends_on [store, queue]; web depends_on [api]
//   - imports: client->store, client->queue, types->format, store->types, web->client
func movesExample() (*model.Model, Inspection, Graph) {
	m := &model.Model{
		Version: 2,
		Module:  "example.com/m",
		Layers: []model.Layer{
			{ID: "core", Directory: "internal"},
			{ID: "web", Directory: "web", Uses: []string{"core"}},
		},
		Components: []model.Component{
			{
				ID:        "api",
				Packages:  []string{"example.com/m/internal/client", "example.com/m/internal/format", "example.com/m/internal/types"},
				DependsOn: []string{"store", "queue"},
			},
			{ID: "store", Packages: []string{"example.com/m/internal/store"}},
			{ID: "queue", Packages: []string{"example.com/m/internal/queue"}},
			{ID: "web", Packages: []string{"example.com/m/web"}, DependsOn: []string{"api"}},
		},
	}
	imports := []string{
		"internal/client>internal/store",
		"internal/client>internal/queue",
		"internal/types>internal/format",
		"internal/store>internal/types",
		"web>internal/client",
	}
	build := trialBuild(imports...)
	// Replace "example.com/m/web" path (trialBuild adds "example.com/m/" prefix).
	graph := graphFromBuild(build)
	return m, build, graph
}

func graphFromBuild(build Inspection) Graph {
	g := Graph{Module: build.Scope.Module}
	for _, p := range build.Packages {
		pkg := Package{Path: p.Path}
		for _, f := range p.Files {
			file := File{Name: *f.Path}
			for _, imp := range f.Imports {
				mod := ""
				if imp.Module != nil {
					mod = *imp.Module
				}
				file.Imports = append(file.Imports, Import{Path: imp.Path, Module: mod, Line: *imp.Line})
			}
			pkg.Files = append(pkg.Files, file)
		}
		g.Packages = append(g.Packages, pkg)
	}
	return g
}

func findMove(t *testing.T, moves []ComponentMove, id string) ComponentMove {
	t.Helper()
	i := slices.IndexFunc(moves, func(m ComponentMove) bool { return m.ID == id })
	if i < 0 {
		t.Fatalf("move %q not found in %v", id, moves)
	}
	return moves[i]
}

func findRejected(t *testing.T, rejected []RejectedMove, id string) RejectedMove {
	t.Helper()
	i := slices.IndexFunc(rejected, func(r RejectedMove) bool { return r.ID == id })
	if i < 0 {
		t.Fatalf("rejected move %q not found in %v", id, rejected)
	}
	return rejected[i]
}

func TestMovesRemoveCycleAndAddViolation(t *testing.T) {
	m, build, graph := movesExample()
	r, err := proposeMoves(t.Context(), graph, build, m, "api")
	if err != nil {
		t.Fatal(err)
	}
	wantDiff(t, "header", []string{"component-moves", "1", "api"}, []string{r.Query, r.Version, r.Component})
	if r.Useful != 1 {
		t.Errorf("useful = %d, want 1", r.Useful)
	}

	// Moving connected group {format, types} to store resolves the api<->store cycle with no grants.
	good := findMove(t, r.Moves, "group:example.com/m/internal/format:store")
	if !good.Useful {
		t.Errorf("group format->store useful = false, want true (grants=%+v findings=%+v cycles=%+v)", good.Grants, good.Findings, good.Cycles)
	}
	if len(good.Grants) != 0 || len(good.Findings.Added) != 0 || len(good.Findings.Removed) != 1 {
		t.Errorf("group format->store grants=%+v findings=%+v", good.Grants, good.Findings)
	}
	if len(good.Cycles) != 1 || good.Cycles[0].Change != cycleResolved {
		t.Errorf("group format->store cycles = %+v, want 1 resolved", good.Cycles)
	}

	// Moving only types to store keeps the cycle (types->format in api).
	partial := findMove(t, r.Moves, "package:example.com/m/internal/types:store")
	if partial.Useful {
		t.Errorf("package types->store useful = true, want false")
	}

	// Moving client to queue removes the cycle but introduces component-dependency violations and grants.
	bad := findMove(t, r.Moves, "package:example.com/m/internal/client:queue")
	if bad.Useful {
		t.Errorf("package client->queue useful = true, want false")
	}
	if len(bad.Findings.Added) != 2 {
		t.Errorf("client->queue added findings = %d, want 2 (%+v)", len(bad.Findings.Added), bad.Findings.Added)
	}
	wantGrants := []PolicyEntry{
		{Field: model.FieldDependsOn, ID: "queue", Value: "store"},
		{Field: model.FieldDependsOn, ID: "web", Value: "queue"},
	}
	gotGrants := make([]PolicyEntry, len(bad.Grants))
	for i, g := range bad.Grants {
		gotGrants[i] = g.PolicyEntry
		if len(g.Imports) == 0 {
			t.Errorf("grant %+v has no import sites", g)
		}
	}
	wantDiff(t, "client->queue grants", wantGrants, gotGrants)
}

func TestMovesComparison(t *testing.T) {
	m, build, graph := movesExample()
	r, err := proposeMoves(t.Context(), graph, build, m, "api")
	if err != nil {
		t.Fatal(err)
	}
	good := findMove(t, r.Moves, "group:example.com/m/internal/format:store")
	wantReassigned := []ComponentReassignment{
		{Package: "example.com/m/internal/format", From: "api", To: "store"},
		{Package: "example.com/m/internal/types", From: "api", To: "store"},
	}
	wantDiff(t, "reassigned", wantReassigned, good.Packages)
	if len(good.Edges.Removed) != 1 || good.Edges.Removed[0].From != "store" || good.Edges.Removed[0].To != "api" {
		t.Errorf("edges.removed = %+v, want store->api", good.Edges.Removed)
	}
	apiRow := slices.IndexFunc(good.Components, func(c ComponentChange) bool { return c.ID == "api" })
	storeRow := slices.IndexFunc(good.Components, func(c ComponentChange) bool { return c.ID == "store" })
	if apiRow < 0 || storeRow < 0 || !good.Components[apiRow].OwnershipChanged || !good.Components[storeRow].OwnershipChanged {
		t.Errorf("components = %+v", good.Components)
	}
	if diff := cmp.Diff([]string{"store"}, good.Components[apiRow].Incoming.Removed); diff != "" {
		t.Errorf("api incoming removed diff:\n%s", diff)
	}
	if diff := cmp.Diff([][]string{{"example.com/m/internal/format", "example.com/m/internal/types"}}, good.Components[apiRow].Groups.Removed); diff != "" {
		t.Errorf("api groups removed diff:\n%s", diff)
	}
}

func TestMovesRejected(t *testing.T) {
	m, build, graph := movesExample()
	r, err := proposeMoves(t.Context(), graph, build, m, "api")
	if err != nil {
		t.Fatal(err)
	}
	diffLayer := findRejected(t, r.Rejected, "group:example.com/m/internal/format:web")
	wantDiff(t, "different-layer", RejectedMove{
		ID: "group:example.com/m/internal/format:web", Reason: "different-layer",
		FromLayer: "core", ToLayer: "web", Grants: []Proposal{},
	}, diffLayer)

	// Empty component rejection: store has only one package.
	rStore, err := proposeMoves(t.Context(), graph, build, m, "store")
	if err != nil {
		t.Fatal(err)
	}
	empty := findRejected(t, rStore.Rejected, "package:example.com/m/internal/store:api")
	wantDiff(t, "empty-component", RejectedMove{
		ID: "package:example.com/m/internal/store:api", Reason: "empty-component",
		FromLayer: "core", ToLayer: "core", Grants: []Proposal{},
	}, empty)

	// Isolated layer rejection: moving a package that still imports the old owner needs a same-layer dependency.
	isoModel := &model.Model{
		Version: 2, Module: "example.com/m",
		Layers: []model.Layer{{ID: "core", Directory: "internal", Isolated: true}},
		Components: []model.Component{
			{ID: "alpha", Packages: []string{"example.com/m/internal/a", "example.com/m/internal/b"}},
			{ID: "beta", Packages: []string{"example.com/m/internal/c"}},
		},
	}
	isoBuild := trialBuild("internal/a>internal/b", "internal/c>internal/c")
	isoBuild.Packages[2].Files[0].Imports = nil
	isoGraph := graphFromBuild(isoBuild)
	rIso, err := proposeMoves(t.Context(), isoGraph, isoBuild, isoModel, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	isoRej := findRejected(t, rIso.Rejected, "package:example.com/m/internal/a:beta")
	if isoRej.Reason != "isolated-layer" || isoRej.FromLayer != "core" || isoRej.ToLayer != "core" || len(isoRej.Grants) != 1 {
		t.Errorf("isolated-layer rejection = %+v", isoRej)
	}
}

func TestMovesNoneUseful(t *testing.T) {
	m, build, graph := movesExample()
	r, err := proposeMoves(t.Context(), graph, build, m, "queue")
	if err != nil {
		t.Fatal(err)
	}
	if r.Useful != 0 || len(r.Moves) != 0 {
		t.Errorf("queue useful=%d moves=%d, want 0, 0", r.Useful, len(r.Moves))
	}

	// Component with multiple packages where moves are evaluated, but none is useful.
	cleanModel := &model.Model{
		Version: 2, Module: "example.com/m",
		Layers: []model.Layer{{ID: "core", Directory: "internal"}},
		Components: []model.Component{
			{ID: "alpha", Packages: []string{"example.com/m/internal/a", "example.com/m/internal/b"}, DependsOn: []string{"beta"}},
			{ID: "beta", Packages: []string{"example.com/m/internal/c"}},
		},
	}
	cleanBuild := trialBuild("internal/a>internal/c", "internal/b>internal/c")
	cleanGraph := graphFromBuild(cleanBuild)
	rClean, err := proposeMoves(t.Context(), cleanGraph, cleanBuild, cleanModel, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if rClean.Useful != 0 || len(rClean.Moves) == 0 {
		t.Errorf("clean alpha useful=%d moves=%d, want 0 and >0 evaluated moves", rClean.Useful, len(rClean.Moves))
	}
}

func TestMovesOtherPortBaselineViolation(t *testing.T) {
	// Baseline already has store->queue denied at internal/store/q.go:3.
	// format has a Windows-only file importing queue (allowed under api, denied under store).
	// Moving {format, types} to store must report the new Windows-only grant site and set useful=false.
	m, build, graph := movesExample()
	for i := range graph.Packages {
		switch graph.Packages[i].Path {
		case "example.com/m/internal/store":
			graph.Packages[i].Files = append(graph.Packages[i].Files, File{
				Name:    "internal/store/q.go",
				Imports: []Import{{Path: "example.com/m/internal/queue", Module: "example.com/m", Line: 3}},
			})
		case "example.com/m/internal/format":
			graph.Packages[i].Files = append(graph.Packages[i].Files, File{
				Name:    "internal/format/w_windows.go",
				Imports: []Import{{Path: "example.com/m/internal/queue", Module: "example.com/m", Line: 3}},
			})
		}
	}
	r, err := proposeMoves(t.Context(), graph, build, m, "api")
	if err != nil {
		t.Fatal(err)
	}
	mv := findMove(t, r.Moves, "group:example.com/m/internal/format:store")
	if mv.Useful {
		t.Errorf("move adding other-port denied site has useful=true, want false")
	}
	wantGrants := []Proposal{{
		PolicyEntry{Field: model.FieldDependsOn, ID: "store", Value: "queue"},
		[]ImportSite{{Path: "example.com/m/internal/queue", File: "internal/format/w_windows.go", Line: 3, Test: false}},
	}}
	wantDiff(t, "other-port new site grant", wantGrants, mv.Grants)
}

func TestMovesCycleWithRuleExceptionNotUseful(t *testing.T) {
	// Moving {format, types} to store resolves the api<->store cycle without grants,
	// but store is exempt from a forbid_imports rule that covers api.
	// The move loses rule coverage on moved packages and must not be marked useful.
	m, build, _ := movesExample()
	m.Rules = []model.Rule{{
		ID:               "no-http",
		Description:      "No net/http.",
		ForbidImports:    []string{"net/http"},
		ExceptComponents: []string{"store"},
	}}
	for i := range build.Packages {
		if build.Packages[i].Path == "example.com/m/internal/format" {
			build.Packages[i].Files[0].Imports = append(build.Packages[i].Files[0].Imports, InspectionImport{
				Path: "net/http", Kind: standardImportKind, Line: new(9), Column: new(8),
			})
		}
	}
	graph := graphFromBuild(build)
	r, err := proposeMoves(t.Context(), graph, build, m, "api")
	if err != nil {
		t.Fatal(err)
	}
	mv := findMove(t, r.Moves, "group:example.com/m/internal/format:store")
	if mv.Useful {
		t.Errorf("cycle-resolving move that drops rule coverage has useful=true, want false")
	}
}

func TestMovesNewOwnerRuleInPortAndTest(t *testing.T) {
	// A rule scoped to store forbids net/http in both production and test files.
	// Moving {format, types} to store resolves the cycle, but format has net/http
	// in a Windows-only file or in a _test.go file. Both must add the rule finding
	// to findings.added and set useful=false.
	for name, extra := range map[string]File{
		"other-port": {
			Name:    "internal/format/w_windows.go",
			Imports: []Import{{Path: "net/http", Line: 3}},
		},
		"test-file": {
			Name:    "internal/format/format_test.go",
			Test:    true,
			Imports: []Import{{Path: "net/http", Line: 4}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			assertNewOwnerRuleFinding(t, extra)
		})
	}
}

func assertNewOwnerRuleFinding(t *testing.T, extra File) {
	t.Helper()
	m, build, graph := movesExample()
	m.Rules = []model.Rule{{
		ID:            "store-no-http",
		Description:   "Store cannot import net/http.",
		Scope:         model.Scope{Components: []string{"store"}, TestFiles: true},
		ForbidImports: []string{"net/http"},
	}}
	for i := range graph.Packages {
		if graph.Packages[i].Path == "example.com/m/internal/format" {
			graph.Packages[i].Files = append(graph.Packages[i].Files, extra)
		}
	}
	r, err := proposeMoves(t.Context(), graph, build, m, "api")
	if err != nil {
		t.Fatal(err)
	}
	mv := findMove(t, r.Moves, "group:example.com/m/internal/format:store")
	if mv.Useful {
		t.Errorf("useful=true, want false")
	}
	if !slices.ContainsFunc(mv.Findings.Added, func(f finding.Finding) bool { return f.Rule == "store-no-http" }) {
		t.Errorf("findings.added = %+v, want store-no-http", mv.Findings.Added)
	}
}

func TestMovesWildcardDoesNotTransferToDestination(t *testing.T) {
	// api owns example.com/m/internal/pub/... (currently matching only pub/a) plus internal/client.
	// Moving pub/a to store must emit the exact path example.com/m/internal/pub/a in store,
	// NOT the wildcard example.com/m/internal/pub/..., so a future package pub/private is not
	// silently assigned to store outside api's rule scope.
	doc := []byte(`version: 2
module: example.com/m
system: {id: m, name: M, description: M.}
people: []
external_systems: []
relationships: []
containers:
  - {id: c, name: C, technology: Go, description: C.}
layers:
  - {id: core, directory: internal, description: Core., uses: [], external: []}
components:
  - id: api
    containers: [c]
    description: API.
    packages:
      - example.com/m/internal/client
      - example.com/m/internal/pub/...
    depends_on: [store]
  - id: store
    containers: [c]
    description: Store.
    packages: [example.com/m/internal/store]
test_modules: []
rules:
  - id: api-no-http
    description: API cannot import net/http.
    fix: Use another package.
    scope:
      components: [api]
      test_files: false
    forbid_imports: [net/http]
    except_packages: [example.com/m/internal/pub/a]
`)
	m, findings, err := model.Parse(doc, "model.yaml")
	if err != nil || len(findings) != 0 {
		t.Fatalf("Parse() = %v, %v", findings, err)
	}
	build := trialBuild("internal/client>internal/store", "internal/store>internal/pub/a")
	graph := graphFromBuild(build)
	out, err := selectMove(t.Context(), graph, build, m, doc, "api", MoveSelection{
		Kind: "package", Path: "example.com/m/internal/pub/a", Owner: "store",
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, findings, err := model.Parse(out, "proposed.yaml")
	if err != nil || len(findings) != 0 {
		t.Fatalf("Parse() = %v, %v", findings, err)
	}
	wantStore := []string{"example.com/m/internal/store", "example.com/m/internal/pub/a"}
	wantDiff(t, "store packages", wantStore, parsed.Components[1].Packages)
	if _, owned := componentOwner(parsed, "example.com/m/internal/pub/private"); owned {
		t.Errorf("future package internal/pub/private was silently owned by destination wildcard")
	}
}

func TestMovesGrantsTestAndPort(t *testing.T) {
	// Moving group {format, types} to store resolves the cycle in the production build,
	// but format has:
	//  1. a Windows-only file importing queue (store does not depend_on queue)
	//  2. a test file importing external module example.com/ext (allowed by layer & api.modules, not store.modules)
	// Both must appear in grants and prevent useful == true.
	m, build, graph := movesExample()
	m.Layers[0].External = []model.External{{Path: "example.com/ext", Reason: "Test helper."}}
	m.Components[0].Modules = []string{"example.com/ext"}
	for i := range graph.Packages {
		if graph.Packages[i].Path == "example.com/m/internal/format" {
			graph.Packages[i].Files = append(graph.Packages[i].Files,
				File{
					Name:    "internal/format/win_windows.go",
					Imports: []Import{{Path: "example.com/m/internal/queue", Module: "example.com/m", Line: 5}},
				},
				File{
					Name:    "internal/format/format_test.go",
					Test:    true,
					Imports: []Import{{Path: "example.com/ext", Module: "example.com/ext", Line: 7}},
				},
			)
		}
	}
	r, err := proposeMoves(t.Context(), graph, build, m, "api")
	if err != nil {
		t.Fatal(err)
	}
	mv := findMove(t, r.Moves, "group:example.com/m/internal/format:store")
	if mv.Useful {
		t.Errorf("move needing port/test grants has useful=true, want false")
	}
	wantGrants := []Proposal{
		{
			PolicyEntry{Field: model.FieldDependsOn, ID: "store", Value: "queue"},
			[]ImportSite{{Path: "example.com/m/internal/queue", File: "internal/format/win_windows.go", Line: 5, Test: false}},
		},
		{
			PolicyEntry{Field: model.FieldModules, ID: "store", Value: "example.com/ext"},
			[]ImportSite{{Path: "example.com/ext", File: "internal/format/format_test.go", Line: 7, Test: true}},
		},
	}
	wantDiff(t, "port and test grants", wantGrants, mv.Grants)
}

func TestMovesSameLineFinding(t *testing.T) {
	// api owns a and b; b already has one denied import of store on line 3.
	// Moving a to store also causes b's other import of a on line 3 to become a second
	// component-dependency finding on the exact same file:line. Multiset comparison must
	// detect the new violation and keep useful == false.
	m := &model.Model{
		Version: 2, Module: "example.com/m",
		Layers: []model.Layer{{ID: "core", Directory: "internal"}},
		Components: []model.Component{
			{ID: "api", Packages: []string{"example.com/m/internal/a", "example.com/m/internal/b"}},
			{ID: "store", Packages: []string{"example.com/m/internal/s"}, DependsOn: []string{"api"}},
		},
	}
	build := Inspection{
		Version: "1", Scope: completeReport(nil, nil).Scope, Gaps: []string{},
		Packages: []InspectionPackage{
			{
				Path: "example.com/m/internal/a", Name: "a", Variant: productionVariant,
				Files: []InspectionFile{{Path: new("internal/a/a.go"), Imports: []InspectionImport{}}},
			},
			{
				Path: "example.com/m/internal/b", Name: "b", Variant: productionVariant,
				Files: []InspectionFile{{
					Path: new("internal/b/b.go"),
					Imports: []InspectionImport{
						{Path: "example.com/m/internal/s", Kind: inspectionMain, Module: new("example.com/m"), Line: new(3), Column: new(8)},
						{Path: "example.com/m/internal/a", Kind: inspectionMain, Module: new("example.com/m"), Line: new(3), Column: new(30)},
					},
				}},
			},
			{
				Path: "example.com/m/internal/s", Name: "s", Variant: productionVariant,
				Files: []InspectionFile{{
					Path: new("internal/s/s.go"),
					Imports: []InspectionImport{
						{Path: "example.com/m/internal/a", Kind: inspectionMain, Module: new("example.com/m"), Line: new(4), Column: new(8)},
					},
				}},
			},
		},
	}
	graph := graphFromBuild(build)
	r, err := proposeMoves(t.Context(), graph, build, m, "api")
	if err != nil {
		t.Fatal(err)
	}
	mv := findMove(t, r.Moves, "package:example.com/m/internal/a:store")
	if mv.Useful {
		t.Errorf("same-line second violation has useful=true, want false")
	}
}

func TestMovesRuleExceptionNotUseful(t *testing.T) {
	// A rule forbids importing "net/http" in api, with except_components: [store].
	// Moving pkg to store removes the rule finding, but useful must stay false.
	m := &model.Model{
		Version: 2, Module: "example.com/m",
		Layers: []model.Layer{{ID: "core", Directory: "internal"}},
		Components: []model.Component{
			{ID: "api", Packages: []string{"example.com/m/internal/a", "example.com/m/internal/b"}},
			{ID: "store", Packages: []string{"example.com/m/internal/s"}},
		},
		Rules: []model.Rule{{
			ID:               "no-http",
			Description:      "No net/http.",
			ForbidImports:    []string{"net/http"},
			ExceptComponents: []string{"store"},
		}},
	}
	build := Inspection{
		Version: "1", Scope: completeReport(nil, nil).Scope, Gaps: []string{},
		Packages: []InspectionPackage{
			{
				Path: "example.com/m/internal/a", Name: "a", Variant: productionVariant,
				Files: []InspectionFile{{
					Path: new("internal/a/a.go"),
					Imports: []InspectionImport{
						{Path: "net/http", Kind: standardImportKind, Line: new(3), Column: new(8)},
					},
				}},
			},
			{Path: "example.com/m/internal/b", Name: "b", Variant: productionVariant, Files: []InspectionFile{{Path: new("internal/b/b.go")}}},
			{Path: "example.com/m/internal/s", Name: "s", Variant: productionVariant, Files: []InspectionFile{{Path: new("internal/s/s.go")}}},
		},
	}
	graph := graphFromBuild(build)
	r, err := proposeMoves(t.Context(), graph, build, m, "api")
	if err != nil {
		t.Fatal(err)
	}
	mv := findMove(t, r.Moves, "package:example.com/m/internal/a:store")
	if len(mv.Findings.Removed) != 1 || mv.Findings.Removed[0].Rule != "no-http" {
		t.Fatalf("expected no-http finding removed, got %+v", mv.Findings)
	}
	if mv.Useful {
		t.Errorf("rule exception move has useful=true, want false")
	}
}

func TestMovesPatternPreservesOtherPortPackages(t *testing.T) {
	// api owns example.com/m/internal/api/... matching active packages a, b AND
	// a Windows-only package winonly present only in graph.Packages.
	// Moving a to store splits the pattern into exact paths, and api must keep winonly.
	build := Inspection{
		Version: "1", Scope: completeReport(nil, nil).Scope, Gaps: []string{},
		Packages: []InspectionPackage{
			{Path: "example.com/m/internal/api/a", Name: "a", Variant: productionVariant, Files: []InspectionFile{{Path: new("internal/api/a/a.go")}}},
			{Path: "example.com/m/internal/api/b", Name: "b", Variant: productionVariant, Files: []InspectionFile{{Path: new("internal/api/b/b.go")}}},
			{Path: "example.com/m/internal/store", Name: "store", Variant: productionVariant, Files: []InspectionFile{{Path: new("internal/store/s.go")}}},
		},
	}
	graph := graphFromBuild(build)
	graph.Packages = append(graph.Packages, Package{
		Path:  "example.com/m/internal/api/winonly",
		Files: []File{{Name: "internal/api/winonly/w_windows.go"}},
	})
	doc := []byte(`version: 2
module: example.com/m
system: {id: m, name: M, description: M.}
people: []
external_systems: []
relationships: []
containers:
  - {id: c, name: C, technology: Go, description: C.}
layers:
  - {id: core, directory: internal, description: Core., uses: [], external: []}
components:
  - id: api
    containers: [c]
    description: API.
    packages: [example.com/m/internal/api/...]
  - id: store
    containers: [c]
    description: Store.
    packages: [example.com/m/internal/store]
test_modules: []
rules: []
`)
	m, findings, err := model.Parse(doc, "model.yaml")
	if err != nil || len(findings) != 0 {
		t.Fatalf("Parse() = %v, %v", findings, err)
	}
	out, err := selectMove(t.Context(), graph, build, m, doc, "api", MoveSelection{
		Kind: "package", Path: "example.com/m/internal/api/a", Owner: "store",
	})
	if err != nil {
		t.Fatal(err)
	}
	parsed, findings, err := model.Parse(out, "proposed.yaml")
	if err != nil || len(findings) != 0 {
		t.Fatalf("Parse() = %v, %v", findings, err)
	}
	wantAPI := []string{"example.com/m/internal/api/b", "example.com/m/internal/api/winonly"}
	wantStore := []string{"example.com/m/internal/store", "example.com/m/internal/api/a"}
	wantDiff(t, "api packages", wantAPI, parsed.Components[0].Packages)
	wantDiff(t, "store packages", wantStore, parsed.Components[1].Packages)
}

func TestMovesIncompleteAndUnread(t *testing.T) {
	m, build, graph := movesExample()
	incomplete := build
	incomplete.Scope.GOOS = nil
	if _, err := proposeMoves(t.Context(), graph, incomplete, m, "api"); err == nil || !strings.Contains(err.Error(), "current report is incomplete:") {
		t.Errorf("incomplete build err = %v, want incomplete error", err)
	}

	unread := graph
	unread.Unread = []string{"internal/cgo/c.go"}
	if _, err := proposeMoves(t.Context(), unread, build, m, "api"); err == nil || !strings.Contains(err.Error(), "current report is incomplete: unread files") {
		t.Errorf("unread graph err = %v, want unread files error", err)
	}
}

func TestSelectMoveAndErrors(t *testing.T) {
	_, build, graph := movesExample()
	doc := []byte(`version: 2
module: example.com/m
system: {id: m, name: M, description: M.}
people: []
external_systems: []
relationships: []
containers:
  - {id: c, name: C, technology: Go, description: C.}
layers:
  - {id: core, directory: internal, description: Core., uses: [], external: []}
  - {id: web, directory: web, description: Web., uses: [core], external: []}
components:
  - id: api
    containers: [c]
    description: API.
    packages:
      - example.com/m/internal/client
      - example.com/m/internal/format
      - example.com/m/internal/types
    depends_on: [store, queue]
  - id: store
    containers: [c]
    description: Store.
    packages: [example.com/m/internal/store]
  - id: queue
    containers: [c]
    description: Queue.
    packages: [example.com/m/internal/queue]
  - id: web
    containers: [c]
    description: Web.
    packages: [example.com/m/web]
    depends_on: [api]
test_modules: []
rules: []
`)
	m, findings, err := model.Parse(doc, "model.yaml")
	if err != nil || len(findings) != 0 {
		t.Fatalf("Parse() = %v, %v", findings, err)
	}
	sel := MoveSelection{Kind: "group", Path: "example.com/m/internal/format", Owner: "store"}
	assertSelectMoveIncomplete(t, graph, build, m, doc, sel)

	out1, err := selectMove(t.Context(), graph, build, m, doc, "api", sel)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := selectMove(t.Context(), graph, build, m, doc, "api", sel)
	if err != nil {
		t.Fatal(err)
	}
	if string(out1) != string(out2) {
		t.Errorf("SelectMove is not deterministic")
	}

	// Absent move.
	if _, err := selectMove(t.Context(), graph, build, m, doc, "api", MoveSelection{Kind: "package", Path: "example.com/m/internal/missing", Owner: "store"}); !errors.Is(err, ErrMoveNotFound) {
		t.Errorf("absent move err = %v, want ErrMoveNotFound", err)
	}

	// Rejected move.
	if _, err := selectMove(t.Context(), graph, build, m, doc, "api", MoveSelection{Kind: "group", Path: "example.com/m/internal/format", Owner: "web"}); err == nil || !strings.Contains(err.Error(), "component move is not permitted: different-layer") {
		t.Errorf("rejected move err = %v, want different-layer error", err)
	}

	// Document differs from evaluated model (e.g. extra permission in document).
	changedDoc := []byte(strings.Replace(string(doc), "depends_on: [store, queue]", "depends_on: [store]", 1))
	if _, err := selectMove(t.Context(), graph, build, m, changedDoc, "api", sel); !errors.Is(err, ErrProposedModelChanged) {
		t.Errorf("changed document err = %v, want ErrProposedModelChanged", err)
	}

	for _, invalidDoc := range []string{
		strings.Replace(string(doc), "version: 2", "version: 200", 1),
		strings.Replace(string(doc), "containers: [c]", "containers: [missing]", 1),
	} {
		if out, err := selectMove(t.Context(), graph, build, m, []byte(invalidDoc), "api", sel); !errors.Is(err, ErrProposedModelInvalid) || out != nil {
			t.Errorf("invalid document = %s, %v, want no output and ErrProposedModelInvalid", out, err)
		}
	}
}

func assertSelectMoveIncomplete(t *testing.T, graph Graph, build Inspection, m *model.Model, doc []byte, sel MoveSelection) {
	t.Helper()
	for reason, change := range map[string]func(*Inspection){
		"unknown goVersion": func(b *Inspection) { b.Scope.GoVersion = nil },
		"unknown goos":      func(b *Inspection) { b.Scope.GOOS = nil },
		"unknown goarch":    func(b *Inspection) { b.Scope.GOARCH = nil },
		"unknown tags":      func(b *Inspection) { b.Scope.Tags = nil },
		"unknown cgo":       func(b *Inspection) { b.Scope.Cgo = nil },
		"evidence gap":      func(b *Inspection) { b.Gaps = []string{"module"} },
	} {
		t.Run(reason, func(t *testing.T) {
			incomplete := build
			change(&incomplete)
			out, err := selectMove(t.Context(), graph, incomplete, m, doc, "api", sel)
			if !errors.Is(err, ComparisonError("current report is incomplete: "+reason)) || out != nil {
				t.Errorf("incomplete selection = %s, %v, want no output and incomplete error", out, err)
			}
		})
	}
	unread := graph
	unread.Unread = []string{"internal/cgo/c.go"}
	if out, err := selectMove(t.Context(), unread, build, m, doc, "api", sel); !errors.Is(err, ComparisonError("current report is incomplete: unread files")) || out != nil {
		t.Errorf("unread selection = %s, %v, want no output and unread files error", out, err)
	}
}

func TestMovesCanceled(t *testing.T) {
	m, build, graph := movesExample()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := proposeMoves(ctx, graph, build, m, "api"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled err = %v, want context.Canceled", err)
	}
}

func TestMovesJSONEmptySlices(t *testing.T) {
	m, build, graph := movesExample()
	r, err := proposeMoves(t.Context(), graph, build, m, "api")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, listField := range []string{`"gaps":null`, `"testSupport":null`, `"unevaluated":null`, `"moves":null`, `"rejected":null`, `"packages":null`, `"cycles":null`, `"components":null`, `"grants":null`, `"imports":null`, `"added":null`, `"removed":null`} {
		if strings.Contains(string(data), listField) {
			t.Errorf("JSON contains %s where [] is required", listField)
		}
	}
}

func TestMovesReadOnly(t *testing.T) {
	t.Setenv("GOOS", runtime.GOOS)
	t.Setenv("GOARCH", runtime.GOARCH)
	t.Setenv("CGO_ENABLED", "0")
	dir := t.TempDir()
	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("go.mod", "module example.com/m\n\ngo 1.24\n")
	writeFile("internal/client/client.go", "package client\nimport (\n\t_ \"example.com/m/internal/store\"\n\t_ \"example.com/m/internal/queue\"\n)\n")
	writeFile("internal/format/format.go", "package format\n")
	writeFile("internal/types/types.go", "package types\nimport _ \"example.com/m/internal/format\"\n")
	writeFile("internal/store/store.go", "package store\nimport _ \"example.com/m/internal/types\"\n")
	writeFile("internal/queue/queue.go", "package queue\n")
	writeFile("web/web.go", "package web\nimport _ \"example.com/m/internal/client\"\n")

	m, _, _ := movesExample()
	beforeModel, _, _ := movesExample()
	beforeTree := snapshotTree(t, dir)

	r, err := ProposeMoves(t.Context(), dir, m, "api")
	if err != nil {
		t.Fatal(err)
	}
	if r.Useful != 1 {
		t.Errorf("ProposeMoves useful = %d, want 1", r.Useful)
	}
	if diff := cmp.Diff(beforeModel, m); diff != "" {
		t.Errorf("input model mutated:\n%s", diff)
	}
	if diff := cmp.Diff(beforeTree, snapshotTree(t, dir)); diff != "" {
		t.Errorf("module files changed:\n%s", diff)
	}
	if _, err := ProposeMoves(t.Context(), dir, m, "unknown"); !errors.Is(err, ErrComponentUnknown) {
		t.Errorf("unknown component err = %v, want ErrComponentUnknown", err)
	}
	if diff := cmp.Diff(beforeTree, snapshotTree(t, dir)); diff != "" {
		t.Errorf("module files changed after error:\n%s", diff)
	}
}

func TestMovesUnevaluated(t *testing.T) {
	want := []string{
		"compilation", "tests", "runtime behavior",
		"symbol rules", "import path rules", "call path rules", "method rules",
		"exported APIs", "test files", "files outside this build",
		"component patterns without a package", "unused dependencies", "owners of test support packages", "design records",
	}
	build := trialBuild("p/client>p/store")
	r, err := proposeMoves(t.Context(), graphFromBuild(build), build, apiAndStore(), "api")
	if err != nil {
		t.Fatal(err)
	}
	wantDiff(t, "version", "1", r.Version)
	wantDiff(t, "unevaluated", want, r.Unevaluated)
	data := encodeReport(t, r)
	if strings.Contains(string(data), `"changed"`) {
		t.Errorf("moves JSON contains changed field: %s", data)
	}
}

func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	fsys := os.DirFS(root)
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		files[p] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
