package code

import (
	"slices"
	"testing"

	"github.com/autarchy-ai/starchart/internal/model"
)

func goScope() model.BuildScope {
	cgo := false
	return model.BuildScope{Language: "go", GoVersion: "go1.27.5", GOOS: "linux", GOARCH: "amd64", Tags: []string{"a", "b"}, Cgo: &cgo, Tests: true}
}

func pythonScope() model.BuildScope {
	return model.BuildScope{Language: model.Python, Interpreter: "3.14.0", Platform: "linux", Tests: true}
}

// checkScoped adds an independent Python unit to the inputs, then compares each unit with its expected scope.
func checkScoped(t *testing.T, change func(reports []model.ImportReport, scopes map[string]*model.BuildScope)) SystemResult {
	t.Helper()
	s, r, e, b := systemInputs()
	s.Units = append(s.Units, model.Unit{ID: "tool", Repo: "team/tool", Language: model.Python, Root: "tool"})
	e["tool"] = e["shop"]
	r = append(r, model.ImportReport{Version: "2", Unit: "tool", Root: "tool", Revision: e["tool"], Coverage: r[0].Coverage})
	r[0].Scope, r[1].Scope, r[2].Scope = goScope(), goScope(), pythonScope()
	shop, stock, tool := goScope(), goScope(), pythonScope()
	scopes := map[string]*model.BuildScope{"shop": &shop, "stock": &stock, "tool": &tool}
	change(r, scopes)
	return CheckSystem(t.Context(), s, r, Expected{Revisions: e, Scopes: scopes}, b, nil)
}

func gapRules(r SystemResult) []string {
	rules := []string{}
	for _, g := range r.Gaps {
		rules = append(rules, g.Rule+" "+g.Unit)
	}
	return rules
}

func reportUnits(r SystemResult) []string {
	units := []string{}
	for _, report := range r.Reports {
		units = append(units, report.Unit)
	}
	return units
}

func TestSystemMixedScopes(t *testing.T) {
	got := checkScoped(t, func([]model.ImportReport, map[string]*model.BuildScope) {})
	if !got.OK() || len(got.Imports) != 1 || len(got.Reports) != 3 {
		t.Fatalf("valid scopes rejected: %+v", got)
	}
	for _, r := range got.Reports {
		if r.ExpectedScope == nil || !sameScope(*r.ExpectedScope, r.Scope) {
			t.Fatalf("report without its expected scope: %+v", r)
		}
	}
}

// A report of a different build is no evidence for the operation decisions of its unit.
func TestSystemScopeBlocksOperations(t *testing.T) {
	for _, unit := range []string{"", "shop", "stock"} {
		s, r, e, b, contracts := operationInputs()
		r[0].Scope, r[1].Scope = goScope(), goScope()
		shop, stock := goScope(), goScope()
		scopes := map[string]*model.BuildScope{"shop": &shop, "stock": &stock}
		want, rules := 1, []string{}
		if unit != "" {
			scopes[unit].GOOS = "windows"
			want, rules = 0, []string{"scope-mismatch " + unit}
		}
		got := CheckSystem(t.Context(), s, r, Expected{Revisions: e, Scopes: scopes}, b, contracts)
		if len(got.Requirements) != want || len(got.Findings) != 0 || !slices.Equal(gapRules(got), rules) {
			t.Errorf("mismatch of %q: %+v", unit, got)
		}
	}
}

func TestSystemScopeSettings(t *testing.T) {
	cgo := true
	for _, tc := range []struct {
		name, unit string
		change     func(*model.BuildScope)
	}{
		{"go version", "shop", func(s *model.BuildScope) { s.GoVersion = "go1.26.0" }},
		{"goos", "shop", func(s *model.BuildScope) { s.GOOS = "windows" }},
		{"goarch", "shop", func(s *model.BuildScope) { s.GOARCH = "arm64" }},
		{"other tag", "shop", func(s *model.BuildScope) { s.Tags = []string{"a", "c"} }},
		{"additional tag", "shop", func(s *model.BuildScope) { s.Tags = []string{"a", "b", "c"} }},
		{"no tags", "shop", func(s *model.BuildScope) { s.Tags = nil }},
		{"cgo", "shop", func(s *model.BuildScope) { s.Cgo = &cgo }},
		{"go tests", "shop", func(s *model.BuildScope) { s.Tests = false }},
		{"interpreter", "tool", func(s *model.BuildScope) { s.Interpreter = "3.14.1" }},
		{"platform", "tool", func(s *model.BuildScope) { s.Platform = "darwin" }},
		{"python tests", "tool", func(s *model.BuildScope) { s.Tests = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkScoped(t, func(_ []model.ImportReport, scopes map[string]*model.BuildScope) { tc.change(scopes[tc.unit]) })
			if !slices.Equal(gapRules(got), []string{"scope-mismatch " + tc.unit}) {
				t.Fatalf("gaps: %+v", got.Gaps)
			}
			g := got.Gaps[0]
			if g.ExpectedScope == nil || g.ActualScope == nil || sameScope(*g.ExpectedScope, *g.ActualScope) {
				t.Fatalf("gap without the two scopes: %+v", g)
			}
			if g.Fix != "Create the report again with the expected build scope." {
				t.Fatal(g.Fix)
			}
		})
	}
}

// An older report has no Go release, so it is no evidence of the expected build.
func TestSystemScopeOlderReport(t *testing.T) {
	got := checkScoped(t, func(r []model.ImportReport, _ map[string]*model.BuildScope) { r[0].Scope.GoVersion = "" })
	if !slices.Equal(gapRules(got), []string{"scope-mismatch shop"}) || len(got.Imports) != 0 {
		t.Fatalf("report without a Go release: %+v", got)
	}
}

func TestSystemScopeTagOrder(t *testing.T) {
	got := checkScoped(t, func(_ []model.ImportReport, scopes map[string]*model.BuildScope) {
		scopes["shop"].Tags = []string{"b", "a"}
	})
	if !got.OK() || !slices.Equal(got.Reports[0].Scope.Tags, []string{"a", "b"}) || !slices.Equal(got.Reports[0].ExpectedScope.Tags, []string{"b", "a"}) {
		t.Fatalf("tag order changed the result or the output: %+v", got)
	}
}

func TestSystemScopeMismatchBlocksDecisions(t *testing.T) {
	for unit, want := range map[string][]string{"shop": {"stock", "tool"}, "stock": {"shop", "tool"}} {
		t.Run(unit, func(t *testing.T) {
			got := checkScoped(t, func(_ []model.ImportReport, scopes map[string]*model.BuildScope) { scopes[unit].GOOS = "windows" })
			if len(got.Imports) != 0 || !slices.Equal(gapRules(got), []string{"scope-mismatch " + unit}) || !slices.Equal(reportUnits(got), want) {
				t.Fatalf("a different build supports a decision: %+v", got)
			}
		})
	}
	got := checkScoped(t, func(_ []model.ImportReport, scopes map[string]*model.BuildScope) { scopes["tool"].Platform = "darwin" })
	if len(got.Imports) != 1 || got.Imports[0].Decision != "allow" {
		t.Fatalf("independent decision lost: %+v", got)
	}
}

func TestSystemMissingScope(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func([]model.ImportReport, map[string]*model.BuildScope)
		want   []string
	}{
		{"one unit", func(_ []model.ImportReport, s map[string]*model.BuildScope) { delete(s, "tool") }, []string{"missing-scope tool"}},
		{"each unit", func(_ []model.ImportReport, s map[string]*model.BuildScope) { clear(s) }, []string{"missing-scope shop", "missing-scope stock", "missing-scope tool"}},
		{"rejected value", func(_ []model.ImportReport, s map[string]*model.BuildScope) { s["tool"] = nil }, []string{"invalid-scope tool"}},
		{"undeclared unit", func(_ []model.ImportReport, s map[string]*model.BuildScope) { s["absent"] = s["tool"] }, []string{"unknown-unit "}},
		{"no report", func(r []model.ImportReport, _ map[string]*model.BuildScope) { r[2] = r[1]; r[2].Unit = "absent" }, []string{"missing-report tool", "unknown-unit "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := gapRules(checkScoped(t, tc.change)); !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	got := checkScoped(t, func(_ []model.ImportReport, s map[string]*model.BuildScope) { delete(s, "tool") })
	if got.Gaps[0].Fix != "Supply -expect-scope tool=JSON." {
		t.Fatal(got.Gaps[0].Fix)
	}
}

func TestSystemScopeLanguage(t *testing.T) {
	got := checkScoped(t, func(_ []model.ImportReport, scopes map[string]*model.BuildScope) { *scopes["tool"] = goScope() })
	if !slices.Equal(gapRules(got), []string{"invalid-scope tool"}) || got.Gaps[0].Fix != "Supply all build settings for the language of the unit." {
		t.Fatalf("scope of another language: %+v", got.Gaps)
	}
}

func TestSystemScopeLimit(t *testing.T) {
	got := checkScoped(t, func(_ []model.ImportReport, scopes map[string]*model.BuildScope) {
		for i := range model.ResultLimit {
			scopes[string(rune('A'+i))] = nil
		}
	})
	if !slices.Equal(gapRules(got), []string{"resource-limit "}) {
		t.Fatalf("scope inputs are not bounded: %d gaps", len(got.Gaps))
	}
}
