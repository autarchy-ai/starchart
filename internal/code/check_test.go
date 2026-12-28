package code

import (
	"slices"
	"strings"
	"testing"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

// testModel is a model with three layers, two components, test support and
// two rules.
func testModel() *model.Model {
	return &model.Model{
		Version: 1,
		Module:  "example.com/shop",
		Layers: []model.Layer{
			{ID: "command", Directory: "cmd/shop", Uses: []string{"core", "adapter"}},
			{ID: "core", Directory: "internal/core", External: []model.External{
				{Path: "example.com/money/...", Reason: "Money."},
				{Path: "example.com/clock", Reason: "Clock."},
			}},
			{ID: "adapter", Directory: "internal/adapter", Uses: []string{"core"}},
		},
		Components: []model.Component{
			{ID: "cart", Packages: []string{"example.com/shop/internal/core/cart"}, Modules: []string{"example.com/money"}},
			{ID: "pay", Packages: []string{"example.com/shop/internal/core/pay"}, Modules: []string{"example.com/money"}},
			{ID: "store", Packages: []string{"example.com/shop/internal/adapter/..."}, DependsOn: []string{"cart"}},
			{ID: "app", Packages: []string{"example.com/shop/cmd/shop"}, DependsOn: []string{"cart", "store"}},
			{ID: "ghost", Packages: []string{"example.com/shop/internal/core/ghost"}},
			{ID: "support", Packages: []string{"example.com/shop/internal/core/coretest"}},
		},
		TestModules: []string{"github.com/google/go-cmp"},
		TestSupport: []string{"example.com/shop/internal/core/coretest"},
		Rules: []model.Rule{
			{ID: "no-env", Description: "No environment.", Fix: "Pass values.", Scope: model.Scope{Layers: []string{"core", "adapter"}}, ForbidSymbols: []string{"os.Getenv"}},
			{ID: "no-exec", Description: "No processes.", Fix: "Use a job.", Scope: model.Scope{Layers: []string{"core"}, TestFiles: true}, ForbidImports: []string{"os/exec"}, ExceptComponents: []string{"pay"}},
		},
	}
}

func imp(path, mod string, line int) Import {
	return Import{Path: path, Module: mod, Line: line}
}

const shop = "example.com/shop"

func TestCheck(t *testing.T) {
	g := Graph{
		Module: shop,
		Unread: []string{"internal/core/cart/linux.go"},
		Packages: []Package{
			{Path: shop + "/cmd/shop", Files: []File{{Name: "cmd/shop/main.go", Imports: []Import{
				imp(shop+"/internal/core/cart", shop, 3),
				imp(shop+"/internal/adapter/db", shop, 4),
				imp("os", "", 5),
			}}}},
			{Path: shop + "/internal/core/cart", Files: []File{
				{Name: "internal/core/cart/cart.go", Imports: []Import{
					imp("example.com/money/units", "example.com/money", 3),
					imp("example.com/money/v2/units", "example.com/money/v2", 4),
					imp("example.com/clock/zone", "example.com/clock", 5),
					imp(shop+"/internal/adapter/db", shop, 6),
					imp(shop+"/internal/core/pay", shop, 7),
					imp(shop+"/internal/core/coretest", shop, 8),
					imp("os/exec", "", 9),
				}, Symbols: []Symbol{{Name: "os.Getenv", Line: 10}}},
				{Name: "internal/core/cart/cart_test.go", Test: true, Imports: []Import{
					imp("github.com/google/go-cmp/cmp", "github.com/google/go-cmp", 3),
					imp(shop+"/internal/core/coretest", shop, 4),
					imp("os/exec", "", 5),
				}, Symbols: []Symbol{{Name: "os.Getenv", Line: 6}}},
			}},
			{Path: shop + "/internal/core/pay", Files: []File{{Name: "internal/core/pay/pay.go", Imports: []Import{
				imp("os/exec", "", 3),
				imp("example.com/other/x", "example.com/other", 4),
			}}}},
			{Path: shop + "/internal/core/coretest", Files: []File{{Name: "internal/core/coretest/coretest.go", Symbols: []Symbol{{Name: "os.Getenv", Line: 3}}}}},
			{Path: shop + "/internal/adapter/db", Files: []File{{Name: "internal/adapter/db/db.go", Imports: []Import{
				imp(shop+"/internal/core/cart", shop, 3),
			}}}},
			{Path: shop + "/internal/orphan", Files: []File{{Name: "internal/orphan/orphan.go"}}},
		},
	}
	got := Check(testModel(), "model.yaml", g)
	want := []struct {
		location, rule, message string
	}{
		{"internal/core/cart/linux.go", finding.UnreadPath, "cannot read this path"},
		{"model.yaml", finding.Owner, `package "example.com/shop/internal/orphan" has no component`},
		{"model.yaml", finding.UnknownPackage, `component "ghost" owns "example.com/shop/internal/core/ghost"`},
		{"internal/orphan/orphan.go", finding.Layer, "sits in no layer directory"},
		{"internal/core/cart/cart.go:4", finding.External, `imports "example.com/money/v2/units" from module "example.com/money/v2"`},
		{"internal/core/cart/cart.go:5", finding.External, `imports "example.com/clock/zone"`},
		{"internal/core/cart/cart.go:6", finding.ComponentDependency, `component "cart" imports "example.com/shop/internal/adapter/db" of component "store"`},
		{"internal/core/cart/cart.go:6", finding.LayerUse, `layer "core" imports "example.com/shop/internal/adapter/db" of layer "adapter"`},
		{"internal/core/cart/cart.go:7", finding.ComponentDependency, `component "cart" imports "example.com/shop/internal/core/pay" of component "pay"`},
		{"internal/core/cart/cart.go:8", finding.TestSupport, "test support package"},
		{"internal/core/cart/cart.go:8", finding.ComponentDependency, `of component "support"`},
		{"internal/core/cart/cart.go:9", "no-exec", `import of "os/exec" breaks the rule: No processes.`},
		{"internal/core/cart/cart.go:10", "no-env", "use of os.Getenv breaks the rule: No environment."},
		{"internal/core/cart/cart_test.go:5", "no-exec", `import of "os/exec"`},
		{"internal/core/pay/pay.go:4", finding.External, `imports "example.com/other/x"`},
	}
	for _, w := range want {
		if !hasFinding(got, w.location, w.rule, w.message) {
			t.Errorf("Check() has no %s finding at %s with %q", w.rule, w.location, w.message)
		}
	}
	if len(got) != len(want) {
		t.Errorf("Check() returned %d findings, want %d:\n%v", len(got), len(want), got)
	}
}

func TestCheckComponentModule(t *testing.T) {
	m := testModel()
	m.Components = m.Components[:4]
	m.Components[0].Modules = nil
	m.Components[2].DependsOn, m.Components[3].DependsOn = nil, nil
	m.Layers[1].External = m.Layers[1].External[:1]
	g := Graph{Module: shop, Packages: []Package{
		{Path: shop + "/internal/core/cart", Files: []File{{Name: "internal/core/cart/cart.go", Imports: []Import{
			imp("example.com/money/units", "example.com/money", 3),
		}}}},
		{Path: shop + "/internal/core/pay", Files: []File{{Name: "internal/core/pay/pay.go"}}},
		{Path: shop + "/internal/adapter/db", Files: []File{{Name: "internal/adapter/db/db.go"}}},
		{Path: shop + "/cmd/shop", Files: []File{{Name: "cmd/shop/main.go"}}},
	}}
	got := Check(m, "model.yaml", g)
	if len(got) != 1 || !hasFinding(got, "internal/core/cart/cart.go:3", finding.ComponentModule, `module "example.com/money"`) {
		t.Errorf("Check() = %v, want one component-module finding", got)
	}
}

func TestCheckModulePath(t *testing.T) {
	m := testModel()
	m.Components = nil
	got := Check(m, "model.yaml", Graph{Module: "example.com/other"})
	if len(got) != 1 || got[0].Rule != finding.ModulePath {
		t.Errorf("Check() = %v, want one module-path finding", got)
	}
}

func TestCheckWithoutComponents(t *testing.T) {
	m := testModel()
	m.Components = nil
	m.Layers[1].External = m.Layers[1].External[:1]
	g := Graph{Module: shop, Packages: []Package{
		{Path: shop + "/internal/core/cart", Files: []File{{Name: "internal/core/cart/cart.go", Imports: []Import{
			imp("example.com/money/units", "example.com/money", 3),
			imp(shop+"/internal/core/pay", shop, 4),
		}}}},
	}}
	if got := Check(m, "model.yaml", g); len(got) != 0 {
		t.Errorf("Check() = %v, want no findings", got)
	}
}

func TestCheckPackageWithoutFilesOutsideLayers(t *testing.T) {
	m := testModel()
	m.Components = nil
	m.Layers[1].External = nil
	g := Graph{Module: shop, Packages: []Package{{Path: shop + "/tools"}}}
	if got := Check(m, "model.yaml", g); len(got) != 0 {
		t.Errorf("Check() = %v, want no findings", got)
	}
}

// dependencyModel has one layer with the component app, which can import the
// component store, and the test support component kit.
func dependencyModel() *model.Model {
	return &model.Model{
		Version: 1,
		Module:  shop,
		Layers:  []model.Layer{{ID: "core", Directory: "core"}, {ID: "other", Directory: "other"}},
		Components: []model.Component{
			{ID: "app", Packages: []string{shop + "/core/app"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{shop + "/core/store/..."}},
			{ID: "kit", Packages: []string{shop + "/core/kit"}},
			{ID: "far", Packages: []string{shop + "/other/far"}},
		},
		TestSupport: []string{shop + "/core/kit"},
	}
}

// dependencyGraph has every package of dependencyModel. The files belong to
// the package with the path pkg.
func dependencyGraph(pkg string, files ...File) Graph {
	g := Graph{Module: shop}
	for _, path := range []string{"/core/app", "/core/store", "/core/kit", "/other/far"} {
		p := Package{Path: shop + path}
		if path == pkg {
			p.Files = files
		}
		g.Packages = append(g.Packages, p)
	}
	return g
}

func unusedFinding(message string) []finding.Finding {
	return []finding.Finding{{
		Location: "model.yaml", Rule: finding.UnusedDependency, Message: message,
		Fix: "Remove the entry in a design step, or add the import that it permits.",
	}}
}

func TestCheckUnusedDependsOn(t *testing.T) {
	unused := unusedFinding(`component "app" lists "store" in depends_on, but no production file of the component imports it`)
	store := []Import{imp(shop+"/core/store/db", shop, 3)}
	kit := dependencyModel()
	kit.Components[0].DependsOn, kit.Components[2].DependsOn = nil, []string{"store"}
	for _, tc := range []struct {
		name  string
		model *model.Model
		graph Graph
		want  []finding.Finding
	}{
		{"no import", dependencyModel(), dependencyGraph(""), unused},
		{"production import", dependencyModel(), dependencyGraph("/core/app", File{Name: "app.go", Imports: store}), nil},
		{"test import only", dependencyModel(), dependencyGraph("/core/app", File{Name: "app_test.go", Test: true, Imports: store}), unused},
		{"import of a different component", dependencyModel(), dependencyGraph("/core/store", File{Name: "db.go", Imports: store}), unused},
		{"test support source", kit, dependencyGraph("/core/kit", File{Name: "kit.go", Imports: store}), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantDiff(t, "findings", tc.want, Check(tc.model, "model.yaml", tc.graph))
		})
	}
}

func TestCheckUnusedDependsOnNestedModule(t *testing.T) {
	m := dependencyModel()
	nested := shop + "/core/store/nested"
	m.Layers[0].External = []model.External{{Path: nested, Reason: "Text."}}
	m.Components[0].Modules = []string{nested}
	g := dependencyGraph("/core/app", File{Name: "app.go", Imports: []Import{imp(nested, nested, 3)}})
	want := unusedFinding(`component "app" lists "store" in depends_on, but no production file of the component imports it`)
	wantDiff(t, "findings", want, Check(m, "model.yaml", g))
}

func TestCheckUnusedExternal(t *testing.T) {
	const money = "example.org/money"
	file := func(test bool, imports ...Import) File { return File{Name: "app.go", Test: test, Imports: imports} }
	for _, tc := range []struct {
		name  string
		paths []string
		pkg   string
		file  File
		want  []string
	}{
		{"no import", []string{money}, "/core/app", file(false), []string{money}},
		{"exact path", []string{money}, "/core/app", file(false, imp(money, money, 3)), nil},
		{"exact path without a match", []string{money, money + "/unit"}, "/core/app", file(false, imp(money, money, 3)), []string{money + "/unit"}},
		{"subtree", []string{money + "/..."}, "/core/app", file(false, imp(money+"/unit", money, 3)), nil},
		{"two entries for one import", []string{money + "/unit", money + "/..."}, "/core/app", file(false, imp(money+"/unit", money, 3)), nil},
		{"test import", []string{money}, "/core/app", file(true, imp(money, money, 3)), nil},
		{"test module", []string{"example.org/diff"}, "/core/app", file(true, imp("example.org/diff", "example.org/diff", 3)), nil},
		{"different layer", []string{money}, "/other/far", file(true, imp(money, money, 3)), []string{money}},
		{"nested module", []string{money + "/...", money + "/v2"}, "/core/app", file(false, imp(money+"/v2", money+"/v2", 3)), []string{money + "/..."}},
		{"checked module", []string{shop + "/..."}, "/core/app", file(false, imp(shop+"/core/app/sub", shop, 3)), []string{shop + "/..."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := dependencyModel()
			m.Components = nil
			m.TestModules = []string{"example.org/diff"}
			for _, path := range tc.paths {
				m.Layers[0].External = append(m.Layers[0].External, model.External{Path: path, Reason: "Text."})
			}
			if tc.pkg == "/other/far" {
				m.TestModules = append(m.TestModules, money)
			}
			var want []finding.Finding
			for _, path := range tc.want {
				want = append(want, unusedFinding(`layer "core" lists "`+path+`" in external, but no package of the layer imports it`)...)
			}
			wantDiff(t, "findings", want, Check(m, "model.yaml", dependencyGraph(tc.pkg, tc.file)))
		})
	}
}

func TestCheckUnusedIncompleteEvidence(t *testing.T) {
	g := dependencyGraph("")
	g.Unread = []string{"core/app/app_plan9.go"}
	if got := Check(dependencyModel(), "model.yaml", g); len(got) != 1 || got[0].Rule != finding.UnreadPath {
		t.Errorf("Check() with an unread path = %v, want one unread-path finding", got)
	}
}

func TestCheckTestFileComponents(t *testing.T) {
	imports := []Import{imp(shop+"/core/store", shop, 3), imp(shop+"/other/far", shop, 4)}
	for _, tc := range []struct {
		name, pkg string
		test      bool
		want      []string
	}{
		{"test file", "/core/app", true, []string{finding.LayerUse}},
		{"production file", "/core/app", false, []string{finding.ComponentDependency, finding.ComponentDependency, finding.LayerUse}},
		{"test support file", "/core/kit", false, []string{finding.ComponentDependency, finding.ComponentDependency, finding.LayerUse}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := dependencyModel()
			m.Components[0].DependsOn = nil
			m.Layers[0].Isolated = true
			var rules []string
			for _, f := range Check(m, "model.yaml", dependencyGraph(tc.pkg, File{Name: "file.go", Test: tc.test, Imports: imports})) {
				rules = append(rules, f.Rule)
			}
			wantDiff(t, "rules", tc.want, rules)
		})
	}
}

func hasFinding(findings []finding.Finding, location, rule, message string) bool {
	return slices.ContainsFunc(findings, func(f finding.Finding) bool {
		return f.Location == location && f.Rule == rule && strings.Contains(f.Message, message)
	})
}
