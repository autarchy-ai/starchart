package code

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

const generateDecisions = `version: 1
system: {id: shop, name: Shop, description: Sells items.}
containers:
  - {id: program, name: Program, technology: Go, description: The shop program.}
layers:
  - {id: root, directory: ., description: The public package.}
  - {id: store, directory: internal/store, description: Keeps the items.}
components:
  - {id: library, containers: [program], description: The public package., candidate: .}
  - {id: items, containers: [program], description: Keeps the items., group: example.com/shop/internal/store}
`

// allGrants approve each import of generateFixture.
const allGrants = `permissions:
  - {field: layers.uses, id: root, value: store}
  - {field: components.depends_on, id: library, value: items}
  - {field: layers.external, id: root, value: example.com/log, reason: Writes the log.}
  - {field: components.modules, id: library, value: example.com/log}
  - {field: test_modules, value: example.com/assert}
`

// generateFixture writes a module whose root package imports a package of the
// module and two local modules.
func generateFixture(t *testing.T) string {
	t.Helper()
	return moduleFixture(t, map[string]string{
		"go.mod": "module example.com/shop\n\ngo 1.27.0\n\nrequire (\n\texample.com/assert v0.0.0\n\texample.com/log v0.0.0\n)\n\n" +
			"replace (\n\texample.com/assert => ./modules/assert\n\texample.com/log => ./modules/log\n)\n",
		"shop.go":                  "package shop\n\nimport (\n\t_ \"example.com/log\"\n\t_ \"example.com/shop/internal/store\"\n)\n",
		"shop_test.go":             "package shop_test\n\nimport _ \"example.com/assert\"\n",
		"internal/store/store.go":  "package store\n",
		"modules/log/go.mod":       "module example.com/log\n\ngo 1.27.0\n",
		"modules/log/log.go":       "package log\n",
		"modules/assert/go.mod":    "module example.com/assert\n\ngo 1.27.0\n",
		"modules/assert/assert.go": "package assert\n",
	})
}

func generate(t *testing.T, dir, decisions, document string) (Generation, []finding.Finding, error) {
	t.Helper()
	d, findings, err := model.ParseDecisions([]byte(decisions), "decisions.yaml")
	if err != nil || len(findings) > 0 {
		t.Fatalf("decisions: %v %v", findings, err)
	}
	in := GenerateInput{Decisions: d, Location: "decisions.yaml"}
	if document != "" {
		in.Document = []byte(document)
		if in.Model, _, err = model.Parse(in.Document, "model.yaml"); err != nil || in.Model == nil {
			t.Fatalf("model: %v", err)
		}
	}
	return InspectGenerate(t.Context(), dir, in)
}

// mustGenerate returns an accepted generation with its model.
func mustGenerate(t *testing.T, dir, decisions string) (Generation, *model.Model) {
	t.Helper()
	g, findings, err := generate(t, dir, decisions, "")
	if err != nil || len(findings) > 0 {
		t.Fatalf("generate: %v %v", findings, err)
	}
	m, findings, err := model.Parse(g.Document, "model.yaml")
	if err != nil || len(findings) > 0 {
		t.Fatalf("generated model: %v %v\n%s", findings, err, g.Document)
	}
	if findings = model.Validate(m, "model.yaml"); len(findings) > 0 {
		t.Fatalf("generated model: %v\n%s", findings, g.Document)
	}
	return g, m
}

func ordinaryFindings(t *testing.T, dir string, m *model.Model) []finding.Finding {
	t.Helper()
	g, err := Load(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return Check(m, "model.yaml", g)
}

func TestGenerateSelections(t *testing.T) {
	dir := generateFixture(t)
	_, m := mustGenerate(t, dir, generateDecisions)
	if m.Version != 2 || m.Module != "example.com/shop" {
		t.Errorf("model = %+v", m)
	}
	want := [][]string{{"example.com/shop"}, {"example.com/shop/internal/store"}}
	if diff := cmp.Diff(want, [][]string{m.Components[0].Packages, m.Components[1].Packages}); diff != "" {
		t.Error(diff)
	}
	for from, to := range map[string]string{"candidate: .": "candidate: internal", "group: example.com/shop/internal/store": "group: example.com/shop/internal"} {
		g, findings, err := generate(t, dir, strings.Replace(generateDecisions, from, to, 1), "")
		if err != nil || len(g.Document) != 0 || len(findings) != 1 || !strings.Contains(findings[0].Message, "example.com/shop/internal") && !strings.Contains(findings[0].Message, `"internal"`) {
			t.Errorf("selection %q = %s, %v, %v", to, g.Document, findings, err)
		}
	}
}

func TestGenerateProposals(t *testing.T) {
	dir := generateFixture(t)
	g, m := mustGenerate(t, dir, generateDecisions)
	logImport := []ImportSite{{Path: "example.com/log", File: "shop.go", Line: 4}}
	storeImport := []ImportSite{{Path: "example.com/shop/internal/store", File: "shop.go", Line: 5}}
	assertImport := []ImportSite{{Path: "example.com/assert", File: "shop_test.go", Line: 3, Test: true}}
	want := []Proposal{
		{PolicyEntry{"components.depends_on", "library", "items"}, storeImport},
		{PolicyEntry{"components.modules", "library", "example.com/assert"}, assertImport},
		{PolicyEntry{"components.modules", "library", "example.com/log"}, logImport},
		{PolicyEntry{"layers.external", "root", "example.com/assert"}, assertImport},
		{PolicyEntry{"layers.external", "root", "example.com/log"}, logImport},
		{PolicyEntry{"layers.uses", "root", "store"}, storeImport},
		{PolicyEntry{"test_modules", "", "example.com/assert"}, assertImport},
	}
	if diff := cmp.Diff(want, g.Proposals); diff != "" {
		t.Error(diff)
	}
	if len(g.Unresolved) != 0 {
		t.Errorf("unresolved = %v", g.Unresolved)
	}
	// The ordinary check finds each proposed import at the same line.
	findings := ordinaryFindings(t, dir, m)
	for _, p := range g.Proposals {
		for _, site := range p.Imports {
			if !slices.ContainsFunc(findings, func(f finding.Finding) bool { return f.Location == location(File{Name: site.File}, site.Line) }) {
				t.Errorf("no ordinary finding for %v in %v", site, findings)
			}
		}
	}
}

func TestGenerateApprovals(t *testing.T) {
	dir := generateFixture(t)
	_, m := mustGenerate(t, dir, generateDecisions)
	if diff := cmp.Diff(permissions(m, m), []PolicyEntry{{"layers.directory", "root", "."}, {"layers.directory", "store", "internal/store"}}); diff != "" {
		t.Errorf("permissions without an approval: %s", diff)
	}
	g, m := mustGenerate(t, dir, generateDecisions+allGrants)
	if findings := ordinaryFindings(t, dir, m); len(g.Proposals)+len(g.Unresolved)+len(findings) != 0 {
		t.Errorf("proposals = %v, unresolved = %v, findings = %v", g.Proposals, g.Unresolved, findings)
	}
	if m.Layers[0].External[0].Reason != "Writes the log." {
		t.Errorf("external = %v", m.Layers[0].External)
	}
	uses := "permissions:\n  - {field: layers.uses, id: root, value: store}\n"
	for name, tc := range map[string]struct{ grants, want string }{
		"unknown value":       {"permissions:\n  - {field: layers.uses, id: store, value: root}\n", "no import gives a proposal"},
		"incorrect ID":        {"permissions:\n  - {field: test_modules, id: root, value: example.com/assert}\n", "no import gives a proposal"},
		"repeated":            {uses + "  - {field: layers.uses, id: root, value: store}\n", "more than once"},
		"no reason":           {"permissions:\n  - {field: layers.external, id: root, value: example.com/log}\n", "needs a reason"},
		"incorrect reason":    {strings.Replace(uses, "store}", "store, reason: Needed.}", 1), "cannot have a reason"},
		"dependent component": {"permissions:\n  - {field: components.depends_on, id: library, value: items}\n", "does not use layer"},
	} {
		t.Run(name, func(t *testing.T) {
			g, findings, err := generate(t, dir, generateDecisions+tc.grants, "")
			if err != nil || len(g.Document) != 0 || len(findings) != 1 || !strings.Contains(findings[0].Message, tc.want) || findings[0].Fix != model.DecisionsFix {
				t.Errorf("generate() = %s, %v, %v, want %q", g.Document, findings, err, tc.want)
			}
		})
	}
	// The existing model already has the permission.
	first, _ := mustGenerate(t, dir, generateDecisions+uses)
	if _, findings, err := generate(t, dir, "version: 1\n"+uses, string(first.Document)); err != nil || len(findings) != 1 {
		t.Errorf("existing permission = %v, %v", findings, err)
	}
}

// Each permission that the ordinary check accepts for a test import is a proposal.
func TestGenerateTestImport(t *testing.T) {
	dir := generateFixture(t)
	writeFiles(t, dir, map[string]string{"internal/store/a_test.go": "package store\n\nimport _ \"example.com/log\"\n"})
	external := "  - {field: layers.external, id: store, value: example.com/log, reason: Tests only.}\n"
	module := "  - {field: components.modules, id: items, value: example.com/log}\n"
	shared := "  - {field: test_modules, value: example.com/log}\n"
	fields := []string{"components.modules", "layers.external", "test_modules"}
	for name, tc := range map[string]struct {
		grants string
		want   []string
	}{
		"none":          {"", fields},
		"layer only":    {external, []string{"components.modules", "test_modules"}},
		"module only":   {module, []string{"layers.external", "test_modules"}},
		"narrow":        {external + module, nil},
		"shared":        {shared, nil},
		"each approval": {external + module + shared, nil},
	} {
		t.Run(name, func(t *testing.T) {
			g, m := mustGenerate(t, dir, generateDecisions+allGrants+tc.grants)
			var got []string
			for _, p := range g.Proposals {
				got = append(got, p.Field)
				if len(p.Imports) != 1 || p.Imports[0].File != "internal/store/a_test.go" || !p.Imports[0].Test {
					t.Errorf("imports = %v", p.Imports)
				}
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Error(diff)
			}
			if findings := ordinaryFindings(t, dir, m); (len(findings) == 0) != (len(tc.want) == 0) {
				t.Errorf("ordinary findings = %v", findings)
			}
		})
	}
}

func TestGenerateConflicts(t *testing.T) {
	dir := generateFixture(t)
	first, _ := mustGenerate(t, dir, generateDecisions+"relationships:\n  - {from: shop, to: program, description: Runs.}\n")
	for name, tc := range map[string]struct{ decisions, document, want string }{
		"no system":             {strings.Replace(generateDecisions, "system:", "people: []\n#", 1), "", "needs a system"},
		"second system":         {"version: 1\nsystem: {id: other, name: Other, description: Other.}\n", string(first.Document), "already has a system"},
		"repeated relationship": {"version: 1\nrelationships:\n  - {from: shop, to: program, description: Other.}\n", string(first.Document), "more than once"},
		"same relationship":     {generateDecisions + "relationships:\n  - {from: shop, to: program, description: A.}\n  - {from: shop, to: program, description: B.}\n", "", "more than once"},
		"repeated ID":           {"version: 1\npeople:\n  - {id: items, name: A, description: A.}\n", string(first.Document), `"items" is used more than once`},
		"owned packages":        {"version: 1\ncomponents:\n  - {id: other, containers: [program], description: A., group: example.com/shop}\n", string(first.Document), "overlap"},
		"overlapping layer":     {"version: 1\nlayers:\n  - {id: other, directory: internal, description: A.}\n", string(first.Document), "overlap"},
		"no container":          {strings.Replace(generateDecisions, "containers:\n  - {id: program, name: Program, technology: Go, description: The shop program.}\n", "", 1), "", "/containers"},
	} {
		t.Run(name, func(t *testing.T) {
			g, findings, err := generate(t, dir, tc.decisions, tc.document)
			if err != nil || len(g.Document) != 0 || !slices.ContainsFunc(findings, func(f finding.Finding) bool { return strings.Contains(f.Message, tc.want) }) {
				t.Errorf("generate() = %s, %v, %v, want %q", g.Document, findings, err, tc.want)
			}
		})
	}
	aliased := strings.Replace(string(first.Document), "uses: []", "uses: &none []", 1)
	aliased = strings.Replace(aliased, "uses: []", "uses: *none", 1)
	if g, _, err := generate(t, dir, "version: 1\npeople:\n  - {id: buyer, name: A, description: A.}\n", aliased); !errors.Is(err, model.ErrAlias) || len(g.Document) != 0 {
		t.Errorf("alias = %s, %v", g.Document, err)
	}
}

func TestGenerateUnresolved(t *testing.T) {
	dir := generateFixture(t)
	writeFiles(t, dir, map[string]string{"tool/tool.go": "package tool\n", "ignored.go": "//go:build ignore\n\npackage shop\n"})
	g, _ := mustGenerate(t, dir, generateDecisions+allGrants)
	var rules []string
	for _, f := range g.Unresolved {
		rules = append(rules, f.Rule+" "+f.Location)
	}
	want := []string{finding.Owner + " generated model", finding.UnreadPath + " ignored.go", finding.Layer + " tool/tool.go"}
	if diff := cmp.Diff(want, rules); diff != "" {
		t.Error(diff)
	}
}

func TestGenerateIncompleteBuild(t *testing.T) {
	dir := generateFixture(t)
	first, _ := mustGenerate(t, dir, generateDecisions)
	other := strings.ReplaceAll(string(first.Document), "example.com/shop", "example.com/other")
	if g, _, err := generate(t, dir, "version: 1\n", other); !errors.Is(err, ErrComponentModule) || len(g.Document) != 0 {
		t.Errorf("module mismatch = %s, %v", g.Document, err)
	}
	writeFiles(t, dir, map[string]string{"broken.go": "package shop\n\nvar x int = \"a\"\n"})
	if g, findings, err := generate(t, dir, generateDecisions, ""); err == nil || findings != nil || len(g.Document) != 0 {
		t.Errorf("type error = %s, %v, %v", g.Document, findings, err)
	}
}
