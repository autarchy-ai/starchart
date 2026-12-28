package code

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/autarchy-ai/starchart/internal/model"
)

func TestGroupDifferencesDirectory(t *testing.T) {
	// 1. Group spans two directories (orders -> pricing).
	span := suggest(t, groupInventory(
		map[string]string{"orders": "orders", "pricing": "pricing"},
		groupImportSpec{from: "orders", to: "pricing", file: "orders/o.go", line: 3, col: 8},
	), nil)
	wantSpan := []BoundaryDifference{{
		Basis: "directory",
		Kind:  "group-spans",
		ID:    suggestModule + "/orders",
		Parts: []string{"orders", "pricing"},
		Imports: []ComponentImport{{
			From:  suggestModule + "/orders",
			To:    suggestModule + "/pricing",
			Sites: []InspectionSite{{File: "orders/o.go", Line: 3, Column: 8}},
		}},
	}}
	if diff := cmp.Diff(wantSpan, span.Differences); diff != "" {
		t.Fatal(diff)
	}

	// 2. Directory splits into two independent groups (no imports between them).
	split := suggest(t, groupInventory(
		map[string]string{"internal/shop/orders": "orders", "internal/shop/tax": "tax", "internal/shop/mail": "mail", "internal/shop/smtp": "smtp"},
		groupImportSpec{from: "internal/shop/orders", to: "internal/shop/tax"},
		groupImportSpec{from: "internal/shop/mail", to: "internal/shop/smtp"},
	), nil)
	wantSplit := []BoundaryDifference{{
		Basis:   "directory",
		Kind:    "boundary-splits",
		ID:      "internal/shop",
		Parts:   []string{suggestModule + "/internal/shop/mail", suggestModule + "/internal/shop/orders"},
		Imports: []ComponentImport{},
	}}
	if diff := cmp.Diff(wantSplit, split.Differences); diff != "" {
		t.Fatal(diff)
	}
}

func TestGroupDifferencesOwners(t *testing.T) {
	m := &model.Model{
		Module: suggestModule,
		Layers: []model.Layer{{ID: "core", Directory: "internal/core"}},
		Components: []model.Component{
			{ID: "one", Packages: suggestPackages("internal/core/one")},
			{ID: "two", Packages: suggestPackages("internal/core/two")},
		},
	}
	got := suggest(t, groupInventory(
		map[string]string{"internal/core/one": "one", "internal/core/two": "two"},
		groupImportSpec{from: "internal/core/one", to: "internal/core/two", file: "internal/core/one/o.go", line: 3, col: 8},
	), m)
	// Declared assignments stay unchanged.
	wantAssign := []OwnershipAssignment{
		{Path: suggestModule + "/internal/core/one", Layer: "core", Component: "one"},
		{Path: suggestModule + "/internal/core/two", Layer: "core", Component: "two"},
	}
	if diff := cmp.Diff(wantAssign, got.Assignments); diff != "" {
		t.Fatal(diff)
	}
	wantDiff := []BoundaryDifference{{
		Basis: "component",
		Kind:  "group-spans",
		ID:    suggestModule + "/internal/core/one",
		Parts: []string{"one", "two"},
		Imports: []ComponentImport{{
			From:  suggestModule + "/internal/core/one",
			To:    suggestModule + "/internal/core/two",
			Sites: []InspectionSite{{File: "internal/core/one/o.go", Line: 3, Column: 8}},
		}},
	}}
	if diff := cmp.Diff(wantDiff, got.Differences); diff != "" {
		t.Fatal(diff)
	}
}

func TestGroupCyclesDirectory(t *testing.T) {
	got := suggest(t, groupInventory(
		map[string]string{"a/x": "x", "a/w": "w", "b/y": "y", "b/z": "z"},
		groupImportSpec{from: "a/x", to: "b/y", file: "a/x/x.go", line: 3, col: 8},
		groupImportSpec{from: "b/z", to: "a/w", file: "b/z/z.go", line: 4, col: 8},
	), nil)
	want := []BoundaryCycle{{
		Basis:      "directory",
		Join:       []string{"a", "b"},
		JoinLimits: []string{"no-common-layer"},
		Divide:     []string{suggestModule + "/a/x", suggestModule + "/b/z"},
		Connections: []ComponentEdge{
			{From: "a", To: "b", Imports: []ComponentImport{{From: suggestModule + "/a/x", To: suggestModule + "/b/y", Sites: []InspectionSite{{File: "a/x/x.go", Line: 3, Column: 8}}}}},
			{From: "b", To: "a", Imports: []ComponentImport{{From: suggestModule + "/b/z", To: suggestModule + "/a/w", Sites: []InspectionSite{{File: "b/z/z.go", Line: 4, Column: 8}}}}},
		},
	}}
	if diff := cmp.Diff(want, got.Cycles); diff != "" {
		t.Fatal(diff)
	}

	// A cycle involving the root package reports no-common-layer because layer "." owns only the root package.
	rootCycle := suggest(t, groupInventory(
		map[string]string{"": "root", "a/x": "x", "a/y": "y"},
		groupImportSpec{from: "", to: "a/x"},
		groupImportSpec{from: "a/y", to: ""},
	), nil)
	if len(rootCycle.Cycles) != 1 || !cmp.Equal([]string{"no-common-layer"}, rootCycle.Cycles[0].JoinLimits) {
		t.Fatalf("root cycle = %+v", rootCycle.Cycles)
	}

	// A cycle between unowned internal/a and internal/b can join under layer internal with no limit.
	cleanCycle := suggest(t, groupInventory(
		map[string]string{"internal/a/x": "x", "internal/a/w": "w", "internal/b/y": "y", "internal/b/z": "z"},
		groupImportSpec{from: "internal/a/x", to: "internal/b/y"},
		groupImportSpec{from: "internal/b/z", to: "internal/a/w"},
	), nil)
	if len(cleanCycle.Cycles) != 1 || len(cleanCycle.Cycles[0].JoinLimits) != 0 {
		t.Fatalf("clean cycle = %+v", cleanCycle.Cycles)
	}
}

func TestGroupCyclesComponent(t *testing.T) {
	m := &model.Model{
		Module: suggestModule,
		Layers: []model.Layer{{ID: "core", Directory: "internal/core"}},
		Components: []model.Component{
			{ID: "alpha", Packages: suggestPackages("internal/core/p1", "internal/core/p2")},
		},
	}

	t.Run("sole-owner-group", func(t *testing.T) {
		got := suggest(t, groupInventory(
			map[string]string{"cmd/app": "main", "internal/core/p1": "p1", "internal/core/mid": "mid", "internal/core/p2": "p2"},
			groupImportSpec{from: "cmd/app", to: "internal/core/mid"},
			groupImportSpec{from: "internal/core/p1", to: "internal/core/mid", file: "p1.go", line: 3, col: 8},
			groupImportSpec{from: "internal/core/mid", to: "internal/core/p2", file: "mid.go", line: 4, col: 8},
		), m)
		if len(got.Cycles) != 0 {
			t.Fatalf("sole-owner group should produce no component cycle, got %+v", got.Cycles)
		}
	})

	t.Run("unowned-group", func(t *testing.T) {
		got := suggest(t, groupInventory(
			map[string]string{"cmd/app": "main", "internal/core/p1": "p1", "internal/core/mid": "mid", "internal/core/p2": "p2"},
			groupImportSpec{from: "cmd/app", to: "internal/core/mid"},
			groupImportSpec{from: "cmd/app", to: "internal/core/p2"},
			groupImportSpec{from: "internal/core/p1", to: "internal/core/mid", file: "p1.go", line: 3, col: 8},
			groupImportSpec{from: "internal/core/mid", to: "internal/core/p2", file: "mid.go", line: 4, col: 8},
		), m)
		want := []BoundaryCycle{{
			Basis:      "component",
			Join:       []string{"alpha", suggestModule + "/internal/core/mid"},
			JoinLimits: []string{},
			Divide:     []string{suggestModule + "/internal/core/mid", suggestModule + "/internal/core/p1", suggestModule + "/internal/core/p2"},
			Connections: []ComponentEdge{
				{From: "alpha", To: suggestModule + "/internal/core/mid", Imports: []ComponentImport{{From: suggestModule + "/internal/core/p1", To: suggestModule + "/internal/core/mid", Sites: []InspectionSite{{File: "p1.go", Line: 3, Column: 8}}}}},
				{From: suggestModule + "/internal/core/mid", To: "alpha", Imports: []ComponentImport{{From: suggestModule + "/internal/core/mid", To: suggestModule + "/internal/core/p2", Sites: []InspectionSite{{File: "mid.go", Line: 4, Column: 8}}}}},
			},
		}}
		if diff := cmp.Diff(want, got.Cycles); diff != "" {
			t.Fatal(diff)
		}
	})

	t.Run("isolated-layer-cycle", func(t *testing.T) {
		isoModel := &model.Model{
			Module: suggestModule,
			Layers: []model.Layer{{ID: "core", Directory: "internal/core", Isolated: true}},
			Components: []model.Component{
				{ID: "alpha", Packages: suggestPackages("internal/core/p1", "internal/core/p2")},
				{ID: "beta", Packages: suggestPackages("internal/core/q")},
			},
		}
		got := suggest(t, groupInventory(
			map[string]string{"cmd/app": "main", "internal/core/p1": "p1", "internal/core/mid": "mid", "internal/core/p2": "p2", "internal/core/q": "q"},
			groupImportSpec{from: "cmd/app", to: "internal/core/mid"},
			groupImportSpec{from: "cmd/app", to: "internal/core/p2"},
			groupImportSpec{from: "internal/core/p1", to: "internal/core/mid"},
			groupImportSpec{from: "internal/core/mid", to: "internal/core/p2"},
			groupImportSpec{from: "internal/core/q", to: "internal/core/p2"},
		), isoModel)
		if len(got.Cycles) != 1 || !cmp.Equal([]string{"isolated-layer"}, got.Cycles[0].JoinLimits) {
			t.Fatalf("isolated cycle = %+v", got.Cycles)
		}
	})
}

func TestGroupCyclesSeparate(t *testing.T) {
	got := suggest(t, groupInventory(
		map[string]string{"a/x": "x", "a/w": "w", "b/y": "y", "b/z": "z", "c/x": "x", "c/w": "w", "d/y": "y", "d/z": "z"},
		groupImportSpec{from: "a/x", to: "b/y"},
		groupImportSpec{from: "b/z", to: "a/w"},
		groupImportSpec{from: "c/x", to: "d/y"},
		groupImportSpec{from: "d/z", to: "c/w"},
	), nil)
	if len(got.Cycles) != 2 {
		t.Fatalf("cycles = %+v", got.Cycles)
	}
	if diff := cmp.Diff([]string{"a", "b"}, got.Cycles[0].Join); diff != "" {
		t.Fatal(diff)
	}
	if diff := cmp.Diff([]string{"c", "d"}, got.Cycles[1].Join); diff != "" {
		t.Fatal(diff)
	}
}
