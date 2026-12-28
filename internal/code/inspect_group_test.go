package code

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/autarchy-ai/starchart/internal/model"
)

type groupImportSpec struct {
	from, to, file string
	line, col      int
	kind           string
}

func groupPkgPath(rel string) string {
	if rel == "" {
		return suggestModule
	}
	return suggestModule + "/" + rel
}

func groupInventory(pkgs map[string]string, imports ...groupImportSpec) Inspection {
	r := Inspection{Version: "1", Scope: InspectionScope{Module: suggestModule}, Gaps: []string{}, Packages: []InspectionPackage{}}
	rels := slices.Sorted(func(yield func(string) bool) {
		for k := range pkgs {
			if !yield(k) {
				return
			}
		}
	})
	for _, rel := range rels {
		r.Packages = append(r.Packages, InspectionPackage{Path: groupPkgPath(rel), Name: pkgs[rel], Variant: productionVariant, Files: []InspectionFile{}})
	}
	byPath := make(map[string]*InspectionPackage, len(r.Packages))
	for i := range r.Packages {
		byPath[r.Packages[i].Path] = &r.Packages[i]
	}
	for _, imp := range imports {
		addTestGroupImport(byPath[groupPkgPath(imp.from)], imp)
	}
	return r
}

func addTestGroupImport(pkg *InspectionPackage, imp groupImportSpec) {
	kind := imp.kind
	if kind == "" {
		kind = inspectionMain
	}
	file := imp.file
	if file == "" {
		file = "p.go"
	}
	line, col := imp.line, imp.col
	if line == 0 {
		line, col = 3, 8
	}
	var mod *string
	if kind == inspectionMain {
		mod = new(suggestModule)
	}
	entry := InspectionImport{Path: groupPkgPath(imp.to), Kind: kind, Module: mod, Replacement: new("none"), Line: new(line), Column: new(col)}
	idx := slices.IndexFunc(pkg.Files, func(f InspectionFile) bool { return f.Path != nil && *f.Path == file })
	if idx < 0 {
		pkg.Files = append(pkg.Files, InspectionFile{Path: new(file), Imports: []InspectionImport{entry}})
		return
	}
	pkg.Files[idx].Imports = append(pkg.Files[idx].Imports, entry)
}

func groupByID(t *testing.T, groups []PackageGroup, id string) PackageGroup {
	t.Helper()
	for _, g := range groups {
		if g.ID == id {
			return g
		}
	}
	t.Fatalf("group %q not found in %+v", id, groups)
	return PackageGroup{}
}

func TestImportGroupsSpanDirectories(t *testing.T) {
	pkgs := map[string]string{"orders": "orders", "pricing": "pricing", "shipping": "shipping"}
	first := suggest(t, groupInventory(pkgs, groupImportSpec{from: "orders", to: "pricing", file: "orders/o.go", line: 3, col: 8}), nil)
	if len(first.Groups) != 2 {
		t.Fatalf("first groups = %+v", first.Groups)
	}
	orders := groupByID(t, first.Groups, suggestModule+"/orders")
	wantMembers := []GroupMember{
		{Path: suggestModule + "/orders", Directory: "orders", Reason: "no-importer"},
		{Path: suggestModule + "/pricing", Directory: "pricing", Reason: "one-importer-group"},
	}
	if diff := cmp.Diff(wantMembers, orders.Packages); diff != "" {
		t.Fatal(diff)
	}

	second := suggest(t, groupInventory(pkgs, groupImportSpec{from: "shipping", to: "pricing", file: "shipping/s.go", line: 3, col: 8}), nil)
	shipping := groupByID(t, second.Groups, suggestModule+"/shipping")
	wantSecond := []GroupMember{
		{Path: suggestModule + "/pricing", Directory: "pricing", Reason: "one-importer-group"},
		{Path: suggestModule + "/shipping", Directory: "shipping", Reason: "no-importer"},
	}
	if diff := cmp.Diff(wantSecond, shipping.Packages); diff != "" {
		t.Fatal(diff)
	}
}

func TestImportGroupsSplitDirectory(t *testing.T) {
	pkgs := map[string]string{
		"internal/shop/orders": "orders",
		"internal/shop/tax":    "tax",
		"internal/shop/mail":   "mail",
		"internal/shop/smtp":   "smtp",
	}
	first := suggest(t, groupInventory(pkgs,
		groupImportSpec{from: "internal/shop/orders", to: "internal/shop/tax"},
		groupImportSpec{from: "internal/shop/mail", to: "internal/shop/smtp"},
	), nil)
	if len(first.Groups) != 2 {
		t.Fatalf("split groups = %+v", first.Groups)
	}
	if len(first.Connections) != 0 {
		t.Fatalf("split connections = %+v", first.Connections)
	}

	second := suggest(t, groupInventory(pkgs,
		groupImportSpec{from: "internal/shop/orders", to: "internal/shop/tax"},
		groupImportSpec{from: "internal/shop/mail", to: "internal/shop/smtp"},
		groupImportSpec{from: "internal/shop/mail", to: "internal/shop/tax"},
	), nil)
	if len(second.Groups) != 3 {
		t.Fatalf("shared groups = %+v", second.Groups)
	}
	tax := groupByID(t, second.Groups, suggestModule+"/internal/shop/tax")
	if tax.Packages[0].Reason != "several-importer-groups" {
		t.Fatalf("tax = %+v", tax)
	}
}

func TestImportGroupsDirection(t *testing.T) {
	pkgs := map[string]string{"cmd/app": "main", "internal/a": "a", "internal/b": "b"}
	forward := suggest(t, groupInventory(pkgs,
		groupImportSpec{from: "cmd/app", to: "internal/a"},
		groupImportSpec{from: "cmd/app", to: "internal/b"},
		groupImportSpec{from: "internal/a", to: "internal/b"},
	), nil)
	reversed := suggest(t, groupInventory(pkgs,
		groupImportSpec{from: "cmd/app", to: "internal/a"},
		groupImportSpec{from: "cmd/app", to: "internal/b"},
		groupImportSpec{from: "internal/b", to: "internal/a"},
	), nil)
	aID, bID := suggestModule+"/internal/a", suggestModule+"/internal/b"
	if !slices.Contains(groupByID(t, forward.Groups, aID).Uses, bID) {
		t.Fatalf("forward a.Uses = %+v", forward.Groups)
	}
	if !slices.Contains(groupByID(t, reversed.Groups, bID).Uses, aID) {
		t.Fatalf("reversed b.Uses = %+v", reversed.Groups)
	}
}

func TestImportGroupsReasons(t *testing.T) {
	pkgs := map[string]string{
		"":         "root",
		"cmd/app":  "main",
		"solo":     "solo",
		"frommain": "frommain",
		"child":    "child",
		"shared":   "shared",
		"other":    "other",
	}
	got := suggest(t, groupInventory(pkgs,
		groupImportSpec{from: "cmd/app", to: "frommain"},
		groupImportSpec{from: "frommain", to: "child"},
		groupImportSpec{from: "frommain", to: "shared"},
		groupImportSpec{from: "other", to: "shared"},
	), nil)
	wantReasons := map[string]string{
		suggestModule:               "root-package",
		suggestModule + "/cmd/app":  "main-package",
		suggestModule + "/solo":     "no-importer",
		suggestModule + "/frommain": "program-importer",
		suggestModule + "/child":    "one-importer-group",
		suggestModule + "/shared":   "several-importer-groups",
		suggestModule + "/other":    "no-importer",
	}
	for _, g := range got.Groups {
		for _, m := range g.Packages {
			if m.Reason != wantReasons[m.Path] {
				t.Errorf("%s reason = %q, want %q", m.Path, m.Reason, wantReasons[m.Path])
			}
		}
	}
	solo := groupByID(t, got.Groups, suggestModule+"/solo")
	if solo.Owners == nil || solo.UsedBy == nil || solo.Uses == nil || solo.Imports == nil || solo.Limits == nil || solo.Alternatives == nil {
		t.Fatalf("nil slices on isolated group: %+v", solo)
	}
}

func TestImportGroupsConnections(t *testing.T) {
	pkgs := map[string]string{"a": "a", "a/sub": "sub", "b": "b", "c": "c"}
	got := suggest(t, groupInventory(pkgs,
		groupImportSpec{from: "a", to: "a/sub", file: "a/one.go", line: 3, col: 8},
		groupImportSpec{from: "a", to: "a/sub", file: "a/two.go", line: 4, col: 8},
		groupImportSpec{from: "a/sub", to: "c", file: "a/sub/s.go", line: 5, col: 8},
		groupImportSpec{from: "b", to: "c", file: "b/b.go", line: 6, col: 8},
	), nil)
	aGroup := groupByID(t, got.Groups, suggestModule+"/a")
	wantInternal := []ComponentImport{{
		From: suggestModule + "/a", To: suggestModule + "/a/sub",
		Sites: []InspectionSite{{File: "a/one.go", Line: 3, Column: 8}, {File: "a/two.go", Line: 4, Column: 8}},
	}}
	if diff := cmp.Diff(wantInternal, aGroup.Imports); diff != "" {
		t.Fatal(diff)
	}
	wantConnections := []ComponentEdge{
		{From: suggestModule + "/a", To: suggestModule + "/c", Imports: []ComponentImport{{From: suggestModule + "/a/sub", To: suggestModule + "/c", Sites: []InspectionSite{{File: "a/sub/s.go", Line: 5, Column: 8}}}}},
		{From: suggestModule + "/b", To: suggestModule + "/c", Imports: []ComponentImport{{From: suggestModule + "/b", To: suggestModule + "/c", Sites: []InspectionSite{{File: "b/b.go", Line: 6, Column: 8}}}}},
	}
	if diff := cmp.Diff(wantConnections, got.Connections); diff != "" {
		t.Fatal(diff)
	}
}

func TestImportGroupsAlternatives(t *testing.T) {
	pkgs := map[string]string{"cmd/app": "main", "a": "a", "b": "b", "s": "s"}
	got := suggest(t, groupInventory(pkgs,
		groupImportSpec{from: "cmd/app", to: "a"},
		groupImportSpec{from: "cmd/app", to: "b"},
		groupImportSpec{from: "a", to: "b"},
		groupImportSpec{from: "a", to: "s"},
		groupImportSpec{from: "b", to: "s"},
	), nil)
	sGroup := groupByID(t, got.Groups, suggestModule+"/s")
	want := []GroupAlternative{
		{Join: suggestModule + "/a", Cycle: []string{suggestModule + "/a", suggestModule + "/b", suggestModule + "/s"}, Limits: []string{"no-common-layer"}},
		{Join: suggestModule + "/b", Cycle: []string{}, Limits: []string{"no-common-layer"}},
	}
	if diff := cmp.Diff(want, sGroup.Alternatives); diff != "" {
		t.Fatal(diff)
	}

	// Joining the root package with a child package reports no-common-layer
	// because layer "." owns only the root package.
	rootJoin := suggest(t, groupInventory(
		map[string]string{"": "root", "internal/a": "a"},
		groupImportSpec{from: "", to: "internal/a"},
	), nil)
	wantRootAlt := []GroupAlternative{
		{Join: suggestModule, Cycle: []string{}, Limits: []string{"no-common-layer"}},
	}
	if diff := cmp.Diff(wantRootAlt, groupByID(t, rootJoin.Groups, suggestModule+"/internal/a").Alternatives); diff != "" {
		t.Fatal(diff)
	}

	// Joining two unowned packages under internal/shop has no model limit.
	cleanJoin := suggest(t, groupInventory(
		map[string]string{"internal/shop/a": "a", "internal/shop/b": "b", "internal/shop/s": "s"},
		groupImportSpec{from: "internal/shop/a", to: "internal/shop/s"},
		groupImportSpec{from: "internal/shop/b", to: "internal/shop/s"},
	), nil)
	wantCleanAlt := []GroupAlternative{
		{Join: suggestModule + "/internal/shop/a", Cycle: []string{}, Limits: []string{}},
		{Join: suggestModule + "/internal/shop/b", Cycle: []string{}, Limits: []string{}},
	}
	if diff := cmp.Diff(wantCleanAlt, groupByID(t, cleanJoin.Groups, suggestModule+"/internal/shop/s").Alternatives); diff != "" {
		t.Fatal(diff)
	}

	// In an isolated layer, joining a shared package with one importer keeps the
	// isolated-layer limit when another importer stays in that layer.
	isoModel := &model.Model{
		Module: suggestModule,
		Layers: []model.Layer{{ID: "shop", Directory: "internal/shop", Isolated: true}},
	}
	isoKeep := suggest(t, groupInventory(
		map[string]string{"internal/shop/a": "a", "internal/shop/b": "b", "internal/shop/s": "s"},
		groupImportSpec{from: "internal/shop/a", to: "internal/shop/s"},
		groupImportSpec{from: "internal/shop/b", to: "internal/shop/s"},
	), isoModel)
	wantIsoKeep := []GroupAlternative{
		{Join: suggestModule + "/internal/shop/a", Cycle: []string{}, Limits: []string{"isolated-layer"}},
		{Join: suggestModule + "/internal/shop/b", Cycle: []string{}, Limits: []string{"isolated-layer"}},
	}
	if diff := cmp.Diff(wantIsoKeep, groupByID(t, isoKeep.Groups, suggestModule+"/internal/shop/s").Alternatives); diff != "" {
		t.Fatal(diff)
	}

	// Joining the only two connected packages in an isolated layer removes the
	// last neighbor in that layer, so isolated-layer is absent on that alternative.
	isoClear := suggest(t, groupInventory(
		map[string]string{"cmd/app": "main", "internal/shop/a": "a", "internal/shop/b": "b"},
		groupImportSpec{from: "cmd/app", to: "internal/shop/a"},
		groupImportSpec{from: "cmd/app", to: "internal/shop/b"},
		groupImportSpec{from: "internal/shop/a", to: "internal/shop/b"},
	), isoModel)
	bGroup := groupByID(t, isoClear.Groups, suggestModule+"/internal/shop/b")
	if diff := cmp.Diff([]string{"isolated-layer"}, bGroup.Limits); diff != "" {
		t.Fatal(diff)
	}
	wantIsoClear := []GroupAlternative{
		{Join: suggestModule + "/cmd/app", Cycle: []string{suggestModule + "/cmd/app", suggestModule + "/internal/shop/a", suggestModule + "/internal/shop/b"}, Limits: []string{"no-common-layer"}},
		{Join: suggestModule + "/internal/shop/a", Cycle: []string{}, Limits: []string{}},
	}
	if diff := cmp.Diff(wantIsoClear, bGroup.Alternatives); diff != "" {
		t.Fatal(diff)
	}

	// A shared head with a declared owner keeps its owner and has no alternatives.
	ownedModel := &model.Model{
		Module:     suggestModule,
		Layers:     []model.Layer{{ID: "s", Directory: "s"}},
		Components: []model.Component{{ID: "scomp", Packages: suggestPackages("s")}},
	}
	owned := suggest(t, groupInventory(pkgs,
		groupImportSpec{from: "cmd/app", to: "a"},
		groupImportSpec{from: "cmd/app", to: "b"},
		groupImportSpec{from: "a", to: "b"},
		groupImportSpec{from: "a", to: "s"},
		groupImportSpec{from: "b", to: "s"},
	), ownedModel)
	if len(groupByID(t, owned.Groups, suggestModule+"/s").Alternatives) != 0 {
		t.Fatalf("owned alternatives = %+v", owned.Groups)
	}
}

func TestImportGroupsLimits(t *testing.T) {
	// 1. Unowned internal/orders + internal/pricing share valid common layer "internal" -> no limit.
	unowned := suggest(t, groupInventory(
		map[string]string{"internal/orders": "orders", "internal/pricing": "pricing"},
		groupImportSpec{from: "internal/orders", to: "internal/pricing"},
	), nil)
	if limits := groupByID(t, unowned.Groups, suggestModule+"/internal/orders").Limits; len(limits) != 0 {
		t.Fatalf("unowned internal pair limits = %v, want empty", limits)
	}

	// 2. Root-level orders + pricing have no common layer -> no-common-layer.
	rootSpan := suggest(t, groupInventory(
		map[string]string{"orders": "orders", "pricing": "pricing"},
		groupImportSpec{from: "orders", to: "pricing"},
	), nil)
	if diff := cmp.Diff([]string{"no-common-layer"}, groupByID(t, rootSpan.Groups, suggestModule+"/orders").Limits); diff != "" {
		t.Fatal(diff)
	}

	// 2b. Two declared layers in one group -> no-common-layer.
	twoLayerModel := &model.Model{
		Module: suggestModule,
		Layers: []model.Layer{
			{ID: "orders", Directory: "internal/orders"},
			{ID: "pricing", Directory: "internal/pricing"},
		},
	}
	twoLayer := suggest(t, groupInventory(
		map[string]string{"internal/orders": "orders", "internal/pricing": "pricing"},
		groupImportSpec{from: "internal/orders", to: "internal/pricing"},
	), twoLayerModel)
	if diff := cmp.Diff([]string{"no-common-layer"}, groupByID(t, twoLayer.Groups, suggestModule+"/internal/orders").Limits); diff != "" {
		t.Fatal(diff)
	}

	// 2c. Common directory overlaps a declared layer -> no-common-layer.
	overlapModel := &model.Model{
		Module: suggestModule,
		Layers: []model.Layer{{ID: "core", Directory: "internal/core"}},
	}
	overlap := suggest(t, groupInventory(
		map[string]string{"internal/orders": "orders", "internal/pricing": "pricing"},
		groupImportSpec{from: "internal/orders", to: "internal/pricing"},
	), overlapModel)
	if diff := cmp.Diff([]string{"no-common-layer"}, groupByID(t, overlap.Groups, suggestModule+"/internal/orders").Limits); diff != "" {
		t.Fatal(diff)
	}

	// 2d. Common directory fails layer directory schema -> no-common-layer.
	badCommon := suggest(t, groupInventory(
		map[string]string{"Upper/a": "a", "Upper/b": "b"},
		groupImportSpec{from: "Upper/a", to: "Upper/b"},
	), nil)
	if diff := cmp.Diff([]string{"invalid-directory", "no-common-layer"}, groupByID(t, badCommon.Groups, suggestModule+"/Upper/a").Limits); diff != "" {
		t.Fatal(diff)
	}

	// 3. Isolated layer with two connected groups -> isolated-layer on both groups.
	isoModel := &model.Model{
		Module: suggestModule,
		Layers: []model.Layer{{ID: "shop", Directory: "internal/shop", Isolated: true}},
	}
	iso := suggest(t, groupInventory(
		map[string]string{"cmd/app": "main", "internal/shop/a": "a", "internal/shop/b": "b"},
		groupImportSpec{from: "cmd/app", to: "internal/shop/a"},
		groupImportSpec{from: "cmd/app", to: "internal/shop/b"},
		groupImportSpec{from: "internal/shop/a", to: "internal/shop/b"},
	), isoModel)
	if diff := cmp.Diff([]string{"isolated-layer"}, groupByID(t, iso.Groups, suggestModule+"/internal/shop/a").Limits); diff != "" {
		t.Fatal(diff)
	}
	if diff := cmp.Diff([]string{"isolated-layer"}, groupByID(t, iso.Groups, suggestModule+"/internal/shop/b").Limits); diff != "" {
		t.Fatal(diff)
	}

	// 4. Two declared components in one group -> several-components.
	twoCompModel := &model.Model{
		Module: suggestModule,
		Layers: []model.Layer{{ID: "core", Directory: "internal/core"}},
		Components: []model.Component{
			{ID: "one", Packages: suggestPackages("internal/core/one")},
			{ID: "two", Packages: suggestPackages("internal/core/two")},
		},
	}
	twoComp := suggest(t, groupInventory(
		map[string]string{"internal/core/one": "one", "internal/core/two": "two"},
		groupImportSpec{from: "internal/core/one", to: "internal/core/two"},
	), twoCompModel)
	if diff := cmp.Diff([]string{"several-components"}, groupByID(t, twoComp.Groups, suggestModule+"/internal/core/one").Limits); diff != "" {
		t.Fatal(diff)
	}

	// 5. Unresolved reasons surface on group limits (version 1 rejects "." and "api/a+b").
	v1Model := suggestModel()
	v1Model.Version = 1
	unresolved := suggest(t, groupInventory(map[string]string{"": "root", "Upper": "upper", "api/a+b": "ab"}), v1Model)
	if diff := cmp.Diff([]string{"invalid-directory"}, groupByID(t, unresolved.Groups, suggestModule).Limits); diff != "" {
		t.Fatal(diff)
	}
	if diff := cmp.Diff([]string{"invalid-directory"}, groupByID(t, unresolved.Groups, suggestModule+"/Upper").Limits); diff != "" {
		t.Fatal(diff)
	}
	if diff := cmp.Diff([]string{"invalid-package"}, groupByID(t, unresolved.Groups, suggestModule+"/api/a+b").Limits); diff != "" {
		t.Fatal(diff)
	}
}

func TestImportGroupsIgnoreTests(t *testing.T) {
	dir := inspectFixture(t, map[string]string{
		"go.mod":                "module example.com/m\n\ngo 1.27.0\n",
		"internal/only_test.go": "package internal\n",
		"internal/a/a.go":       "package a\n",
		"internal/a/a_test.go":  "package a_test\nimport _ \"example.com/m/internal/b\"\n",
		"internal/b/b.go":       "package b\n",
	})
	without, err := InspectSuggest(t.Context(), dir, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	with, err := InspectSuggest(t.Context(), dir, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(without.Groups, with.Groups); diff != "" {
		t.Fatalf("groups differ with -tests:\n%s", diff)
	}
	if diff := cmp.Diff(without.Connections, with.Connections); diff != "" {
		t.Fatalf("connections differ with -tests:\n%s", diff)
	}
	if diff := cmp.Diff(without.Differences, with.Differences); diff != "" {
		t.Fatalf("differences differ with -tests:\n%s", diff)
	}
	if diff := cmp.Diff(without.Cycles, with.Cycles); diff != "" {
		t.Fatalf("cycles differ with -tests:\n%s", diff)
	}
}

func TestImportGroupsTestSupport(t *testing.T) {
	m := &model.Model{
		Module:      suggestModule,
		Layers:      []model.Layer{{ID: "core", Directory: "internal/core"}},
		TestSupport: suggestPackages("internal/testutil"),
	}
	got := suggest(t, groupInventory(
		map[string]string{"internal/core/a": "a", "internal/core/b": "b", "internal/testutil": "testutil"},
		groupImportSpec{from: "internal/testutil", to: "internal/core/a"},
		groupImportSpec{from: "internal/core/b", to: "internal/core/a"},
	), m)
	if len(got.Groups) != 1 || got.Groups[0].ID != suggestModule+"/internal/core/b" {
		t.Fatalf("groups = %+v", got.Groups)
	}
}

func TestImportGroupsIncompleteEvidence(t *testing.T) {
	// Unknown import kind.
	unknown := groupInventory(map[string]string{"a": "a"}, groupImportSpec{from: "a", to: "b", kind: unknownImportKind})
	if r, err := suggestOwners(t.Context(), unknown, nil); !errors.Is(err, ErrInspectionIncomplete) || r.Query != "" {
		t.Fatalf("unknown kind = %+v, %v", r, err)
	}
	// Missing main target.
	missing := groupInventory(map[string]string{"a": "a"}, groupImportSpec{from: "a", to: "missing"})
	if r, err := suggestOwners(t.Context(), missing, nil); !errors.Is(err, ErrInspectionIncomplete) || r.Query != "" {
		t.Fatalf("missing target = %+v, %v", r, err)
	}
	// Cycle in inventory.
	cyclic := groupInventory(map[string]string{"a": "a", "b": "b"},
		groupImportSpec{from: "a", to: "b"},
		groupImportSpec{from: "b", to: "a"},
	)
	if r, err := suggestOwners(t.Context(), cyclic, nil); !errors.Is(err, ErrInspectionIncomplete) || r.Query != "" {
		t.Fatalf("cycle = %+v, %v", r, err)
	}
}

func TestImportGroupsOrder(t *testing.T) {
	inv := groupInventory(map[string]string{"a": "a", "b": "b", "c": "c"},
		groupImportSpec{from: "a", to: "b"},
		groupImportSpec{from: "b", to: "c"},
	)
	first := suggest(t, inv, nil)
	slices.Reverse(inv.Packages)
	second := suggest(t, inv, nil)
	if diff := cmp.Diff(first.Groups, second.Groups); diff != "" {
		t.Fatal(diff)
	}
	if diff := cmp.Diff(first.Connections, second.Connections); diff != "" {
		t.Fatal(diff)
	}
}

func TestImportGroupsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	inv := groupInventory(map[string]string{"a": "a", "b": "b"}, groupImportSpec{from: "a", to: "b"})
	if r, err := suggestOwners(ctx, inv, nil); !errors.Is(err, context.Canceled) || r.Query != "" {
		t.Fatalf("canceled = %+v, %v", r, err)
	}
}
