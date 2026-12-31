package code

import (
	"slices"
	"strings"
	"testing"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

// importRule forbids the import of the store and gives the scope of change.
func importRule(id string, change func(*model.Rule)) model.Rule {
	r := model.Rule{ID: id, Description: "Keep out.", Fix: "Use the facade.", ForbidImports: []string{policyModule + "/store/..."}}
	change(&r)
	return r
}

// storeGraph has one import of target in the file of each source package. A
// source that ends in "/x_test" gives a test file of the package before it.
func storeGraph(target string, sources ...string) Graph {
	g := Graph{Module: policyModule}
	for _, source := range sources {
		pkg, test := strings.CutSuffix(source, "/x_test")
		g.Packages = append(g.Packages, Package{Path: policyModule + "/" + pkg, Files: []File{
			{Name: source + ".go", Test: test, Imports: []Import{imp(policyModule+"/"+target, policyModule, 3)}},
		}})
	}
	return g
}

// requireRules compares the files that each rule reports.
func requireRules(t *testing.T, m *model.Model, g Graph, want ...string) {
	t.Helper()
	var got []string
	for _, f := range Check(m, "model.yaml", g) {
		if slices.ContainsFunc(m.Rules, func(r model.Rule) bool { return r.ID == f.Rule }) {
			got = append(got, f.Location+" "+f.Rule)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("Check() = %q, want %q", got, want)
	}
}

func TestCheckRuleSelectors(t *testing.T) {
	g := storeGraph("store", "facade", "outside", "service", "service/a", "service/b")
	for name, tc := range map[string]struct {
		change func(*model.Rule)
		want   []string
	}{
		"one layer":     {func(r *model.Rule) { r.Scope.Layers = []string{"facade"} }, []string{"facade.go:3 r"}},
		"any component": {func(r *model.Rule) { r.Scope.Components = []string{"split", "facade"} }, []string{"facade.go:3 r", "service/a.go:3 r"}},
		"any package": {func(r *model.Rule) {
			r.Scope.Packages = []string{policyModule + "/service/b", policyModule + "/facade/..."}
		}, []string{"facade.go:3 r", "service/b.go:3 r"}},
		"layer and package": {func(r *model.Rule) {
			r.Scope.Layers, r.Scope.Packages = []string{"service"}, []string{policyModule + "/service/a", policyModule + "/facade"}
		}, []string{"service/a.go:3 r"}},
		"layer and component": {func(r *model.Rule) {
			r.Scope.Layers, r.Scope.Components = []string{"service"}, []string{"split", "facade"}
		}, []string{"service/a.go:3 r"}},
		"excluded package": {func(r *model.Rule) {
			r.Scope.Layers, r.ExceptPackages = []string{"service"}, []string{policyModule + "/service/a"}
		}, []string{"service.go:3 r", "service/b.go:3 r"}},
		"excluded component": {func(r *model.Rule) {
			r.Scope.Packages, r.ExceptComponents = []string{policyModule + "/..."}, []string{"service", "split"}
		}, []string{"facade.go:3 r", "service/b.go:3 r"}},
		"no owner": {func(r *model.Rule) { r.Scope.Components = []string{"service"} }, []string{"service.go:3 r"}},
	} {
		t.Run(name, func(t *testing.T) {
			m := policyModel(importRule("r", tc.change))
			// The package service/b has a layer and no component. The package
			// outside has neither, so no rule applies to it.
			m.Components[0].Packages = []string{policyModule + "/service"}
			m.Components = append(m.Components, model.Component{ID: "split", Packages: []string{policyModule + "/service/a"}})
			requireRules(t, m, g, tc.want...)
		})
	}
}

// TestCheckTestException checks that a test exception removes one rule from the
// test files and the test support of one component, and nothing else.
func TestCheckTestException(t *testing.T) {
	scope := func(r *model.Rule) { r.Scope.Layers, r.Scope.TestFiles = []string{"service", "facade"}, true }
	m := policyModel(
		importRule("excepted", func(r *model.Rule) { scope(r); r.ExceptTestComponents = []string{"service"} }),
		importRule("other", scope),
	)
	m.TestSupport = append(m.TestSupport, policyModule+"/service/kit")
	requireRules(t, m, storeGraph("store", "facade/x_test", "service", "service/kit", "service/x_test"),
		"facade/x_test.go:3 excepted", "facade/x_test.go:3 other",
		"service.go:3 excepted", "service.go:3 other",
		"service/kit.go:3 other",
		"service/x_test.go:3 other",
	)
}

func TestCheckSeveralRules(t *testing.T) {
	first := importRule("first", func(r *model.Rule) { r.Scope.Components = []string{"service"} })
	second := importRule("second", func(r *model.Rule) { r.Scope.Layers = []string{"service"} })
	permits := importRule("permits", func(r *model.Rule) {
		r.Scope.Layers, r.PermitPackages = []string{"service"}, []string{policyModule + "/store"}
	})
	for _, rules := range [][]model.Rule{{first, second, permits}, {permits, second, first}} {
		requireRules(t, policyModel(rules...), storeGraph("store", "service"), "service.go:3 first", "service.go:3 second")
	}
}

func TestCheckPermittedImports(t *testing.T) {
	m := policyModel(importRule("r", func(r *model.Rule) {
		r.Scope.Components, r.PermitPackages = []string{"service"}, []string{policyModule + "/store/api"}
	}))
	requireRules(t, m, storeGraph("store/api", "service"))
	requireRules(t, m, storeGraph("store/disk", "service"), "service.go:3 r")
	requireRules(t, m, storeGraph("store/api/inner", "service"), "service.go:3 r")
	// The permission does not replace the uses entry of the layer.
	if got := Check(m, "model.yaml", storeGraph("store/api", "service")); !slices.ContainsFunc(got, func(f finding.Finding) bool { return f.Rule == "layer-use" }) {
		t.Errorf("Check() = %v, want a layer-use finding", got)
	}
	m.Layers[0].Uses = []string{"store"}
	if got := Check(m, "model.yaml", storeGraph("store/api", "service")); slices.ContainsFunc(got, func(f finding.Finding) bool { return f.Rule == "layer-use" }) {
		t.Errorf("Check() = %v, want no layer-use finding", got)
	}
}

// TestCheckActiveSelectors checks the selectors for paths and methods, with
// the package under test as the source of an external test.
func TestCheckActiveSelectors(t *testing.T) {
	use := "import \"" + policyModule + "/store\"\nfunc use(c store.Client) { c.Delete() }\n"
	dir := pathFixture(t, map[string]string{
		"service/s.go":       "package service\n" + use,
		"service/s_test.go":  "package service\nimport \"" + policyModule + "/store\"\nvar _ = store.Client.Delete\n",
		"service/x_test.go":  "package service_test\n" + use,
		"service/kit/kit.go": "package kit\n" + use,
		"service/a/a.go":     "package a\n" + use,
		"facade/f.go":        "package facade\n" + use,
		"store/s.go":         "package store\ntype Client struct{}\nfunc (Client) Delete() {}\n",
	})
	rule := func(change func(*model.Rule)) model.Rule {
		return policyRule("r", true, func(r *model.Rule) {
			r.Scope.Layers = nil
			r.ForbidReachable = []string{policyModule + "/store"}
			r.ForbidMethods = []model.Method{{Package: policyModule + "/store", Receiver: "Client", Name: "Delete"}}
			change(r)
		})
	}
	both := func(pkg, file string) []string {
		return []string{
			file + ":2 r path example.com/m/" + pkg + " -> example.com/m/store at " + file + ":2:8",
			file + ":3 r use of example.com/m/store.Client.Delete at " + file + ":3:30",
		}
	}
	production := both("service", "service/s.go")
	internal := []string{"service/s_test.go:3 r use of example.com/m/store.Client.Delete at service/s_test.go:3:22"}
	external := both("service_test", "service/x_test.go")
	for name, tc := range map[string]struct {
		change func(*model.Rule)
		want   []string
	}{
		"package and its tests": {func(r *model.Rule) { r.Scope.Packages = []string{policyModule + "/service"} }, slices.Concat(production, internal, external)},
		"component and package": {func(r *model.Rule) {
			r.Scope.Components, r.Scope.Packages = []string{"service"}, []string{policyModule + "/service/a", policyModule + "/facade"}
		}, both("service/a", "service/a/a.go")},
		"excluded packages": {func(r *model.Rule) {
			r.Scope.Components, r.ExceptPackages = []string{"service", "facade"}, []string{policyModule + "/service/..."}
		}, both("facade", "facade/f.go")},
		"test exception": {func(r *model.Rule) {
			r.Scope.Layers, r.ExceptTestComponents = []string{"service"}, []string{"service"}
		}, slices.Concat(both("service/a", "service/a/a.go"), production)},
	} {
		t.Run(name, func(t *testing.T) {
			m := policyModel(rule(tc.change))
			m.TestSupport = append(m.TestSupport, policyModule+"/service/kit")
			requireActive(t, dir, m, tc.want...)
		})
	}
}

// TestPolicyPermittedPackages checks that a path stops at a permitted package,
// and that a longer path around that package still gives a finding.
func TestPolicyPermittedPackages(t *testing.T) {
	const store = policyModule + "/store"
	dir := pathFixture(t, map[string]string{
		"service/s.go":           importing("service", "store/api"),
		"service/around/a.go":    importing("around", "store/api", "facade"),
		"facade/f.go":            importing("facade", "facade/inner"),
		"facade/inner/i.go":      importing("inner", "store/disk"),
		"store/api/a.go":         importing("api", "store/disk"),
		"store/disk/d.go":        "package disk\n",
		"service/direct/d.go":    importing("direct", "store/disk"),
		"service/unrelated/u.go": "package unrelated\n",
	})
	permitted := func(id string, change func(*model.Rule)) model.Rule {
		return policyRule(id, false, func(r *model.Rule) {
			r.ForbidReachable, r.PermitPackages = []string{store + "/..."}, []string{store + "/api"}
			change(r)
		})
	}
	around := "service/around/a.go:3 r path example.com/m/service/around -> example.com/m/facade at service/around/a.go:3:10 -> example.com/m/facade/inner at facade/f.go:2:10 -> example.com/m/store/disk at facade/inner/i.go:2:10"
	direct := "service/direct/d.go:2 r path example.com/m/service/direct -> example.com/m/store/disk at service/direct/d.go:2:10"
	requireActive(t, dir, policyModel(permitted("r", func(*model.Rule) {})), around, direct)
	// The permission of one rule does not change another rule.
	requireActive(t, dir, policyModel(permitted("r", func(*model.Rule) {}), permitted("strict", func(r *model.Rule) {
		r.Scope.Packages, r.ForbidReachable, r.PermitPackages = []string{policyModule + "/service"}, []string{store + "/disk"}, nil
	})),
		around, direct,
		"service/s.go:2 strict path example.com/m/service -> example.com/m/store/api at service/s.go:2:10 -> example.com/m/store/disk at store/api/a.go:2:10",
	)
	// A permitted package that is the source of a path keeps its own imports.
	requireActive(t, dir, policyModel(permitted("r", func(r *model.Rule) { r.Scope.Layers = []string{"store"} })),
		"store/api/a.go:2 r path example.com/m/store/api -> example.com/m/store/disk at store/api/a.go:2:10")
}

// TestPolicyReachableTwoIntermediaries checks that a path through either
// permitted package is accepted while a third route is rejected.
func TestPolicyReachableTwoIntermediaries(t *testing.T) {
	const store = policyModule + "/store"
	dir := pathFixture(t, map[string]string{
		"service/a/a.go":     importing("a", "facade/one", "facade/two"),
		"service/b/b.go":     importing("b", "facade/one", "facade/bypass"),
		"facade/one/o.go":    importing("one", "store/disk"),
		"facade/two/t.go":    importing("two", "store/disk"),
		"facade/bypass/b.go": importing("bypass", "store/disk"),
		"store/disk/d.go":    "package disk\n",
	})
	rule := policyRule("r", false, func(r *model.Rule) {
		r.ForbidReachable = []string{store + "/..."}
		r.PermitPackages = []string{policyModule + "/facade/one", policyModule + "/facade/two"}
	})
	requireActive(t, dir, policyModel(rule),
		"service/b/b.go:3 r path example.com/m/service/b -> example.com/m/facade/bypass at service/b/b.go:3:10 -> example.com/m/store/disk at facade/bypass/b.go:2:10")
}
