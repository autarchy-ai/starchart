package model

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/autarchy-ai/starchart/internal/finding"
)

func TestValidateValidModel(t *testing.T) {
	if got := Validate(mustParse(t, validYAML), "model.yaml"); len(got) != 0 {
		t.Errorf("Validate() = %v, want no findings", got)
	}
}

func TestValidateExceptFirstComponent(t *testing.T) {
	m := mustParse(t, validYAML)
	m.Rules[0].ExceptComponents = []string{m.Components[0].ID}
	if got := Validate(m, "model.yaml"); len(got) != 0 {
		t.Errorf("Validate() = %v, want no findings", got)
	}
}

func TestOverlap(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"example.com/a", "example.com/a", true},
		{"example.com/a", "example.com/b", false},
		{"example.com/a/...", "example.com/a/b", true},
		{"example.com/a/b", "example.com/a/...", true},
		{"example.com/a/...", "example.com/a", true},
		{"example.com/a/b/...", "example.com/a", false},
		{"example.com/a/...", "example.com/ab", false},
	}
	for _, tc := range tests {
		if got := overlap(tc.a, tc.b); got != tc.want {
			t.Errorf("overlap(%q, %q) = %t, want %t", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestValidateDefects(t *testing.T) {
	tests := []struct {
		name    string
		old     string
		new     string
		message string
	}{
		{"module path", "module: example.com/shop", "module: example.com/.shop", "module path is not valid"},
		{"duplicate id", "id: bank", "id: buyer", `identifier "buyer" is used more than once`},
		{"relationship end", "to: server", "to: nowhere", `relationship "buyer" -> "nowhere"`},
		{"layer overlap", "directory: internal/adapter", "directory: internal/core/adapter", "overlap"},
		{"layer uses unknown", "uses: [core, adapter]", "uses: [core, ghost]", `uses "ghost", which is not another layer`},
		{"layer uses itself", "uses: [core]\n    isolated", "uses: [adapter]\n    isolated", `uses "adapter", which is not another layer`},
		{"layer cycle", "    uses: []\n    external:\n      - path: example.com/money", "    uses: [adapter]\n    external:\n      - path: example.com/money", "use each other in a cycle"},
		{"external standard", "path: example.com/money/...", "path: net/http", "outside the standard library"},
		{"external import path", "path: example.com/money/...", "path: example.com/money./...", "not an import path outside the standard library"},
		{"component container", "containers: [server]", "containers: [ghost]", `unknown container "ghost"`},
		{"component package outside", "packages: [example.com/shop/internal/core/cart]", "packages: [example.com/other/cart]", "is not an import path in module"},
		{"component two layers", "packages: [example.com/shop/internal/core/cart]", "packages: [example.com/shop/internal/core/cart, example.com/shop/internal/adapter/db]", "exactly one layer"},
		{"component dependency", "depends_on: []", "depends_on: [ghost]", `unknown component "ghost"`},
		{"component self dependency", "depends_on: []", "depends_on: [cart]", "depends on itself"},
		{"component module", "modules: [example.com/money]", "modules: [example.com/.money]", "is not valid"},
		{"test module", "test_modules: [github.com/google/go-cmp]", "test_modules: [example.com/.cmp]", `test module "example.com/.cmp" is not valid`},
		{"test support outside", "test_support: [example.com/shop/internal/core/coretest]", "test_support: [example.com/other/coretest]", "is not an import path in module"},
		{"rule layer", "layers: [core, adapter]", "layers: [core, ghost]", `unknown layer "ghost"`},
		{"rule import", "forbid_imports: [os/exec]", "forbid_imports: [os/exec.]", "invalid import pattern"},
		{"rule symbol", "forbid_symbols: [os.StartProcess, panic]", "forbid_symbols: [os.startProcess]", "invalid symbol"},
		{"rule builtin", "forbid_symbols: [os.StartProcess, panic]", "forbid_symbols: [nothing]", "invalid symbol"},
		{"rule except", "    fix: Use an adapter job.\n", "    fix: Use an adapter job.\n    except_components: [ghost]\n", `unknown component "ghost"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(validYAML, tc.old) {
				t.Fatalf("validYAML does not contain %q", tc.old)
			}
			m := mustParse(t, strings.Replace(validYAML, tc.old, tc.new, 1))
			got := Validate(m, "model.yaml")
			if !hasMessage(got, tc.message) {
				t.Errorf("Validate() = %v, want a finding that contains %q", got, tc.message)
			}
		})
	}
}

func TestValidateComponentGraph(t *testing.T) {
	m := mustParse(t, validYAML)
	m.Components = append(m.Components,
		Component{ID: "db", Containers: []string{"server"}, Description: "The store.", Packages: []string{"example.com/shop/internal/adapter/db"}, DependsOn: []string{"queue"}},
		Component{ID: "queue", Containers: []string{"server"}, Description: "The queue.", Packages: []string{"example.com/shop/internal/adapter/queue/..."}, DependsOn: []string{"db"}},
		Component{ID: "overlap", Containers: []string{"server"}, Description: "Overlaps.", Packages: []string{"example.com/shop/internal/adapter/queue/sub"}},
	)
	got := Validate(m, "model.yaml")
	for _, want := range []string{
		"depend on each other in a cycle",
		`component "db" depends on "queue" in isolated layer "adapter"`,
		"overlap",
	} {
		if !hasMessage(got, want) {
			t.Errorf("Validate() = %v, want a finding that contains %q", got, want)
		}
	}
}

func TestValidateLayerPermissions(t *testing.T) {
	const prohibited = `component "%s" depends on "%s", but layer "%s" does not use layer "%s"`
	db := Component{ID: "db", Packages: []string{"example.com/shop/internal/adapter/db"}}
	command := Component{ID: "command", Packages: []string{"example.com/shop/cmd/shop"}}
	basket := Component{ID: "basket", Packages: []string{"example.com/shop/internal/core/basket"}}
	lost := Component{ID: "lost", Packages: []string{"example.com/shop/lost"}}
	for _, tc := range []struct {
		name      string
		from      Component
		to        []Component
		dependsOn []string
		want      []string
	}{
		{"allowed crossing", db, nil, []string{"cart"}, nil},
		{"prohibited crossing", basket, []Component{db}, []string{"db"}, []string{fmt.Sprintf(prohibited, "basket", "db", "core", "adapter")}},
		{"prohibited after allowed", db, []Component{command}, []string{"cart", "command"}, []string{fmt.Sprintf(prohibited, "db", "command", "adapter", "command")}},
		{"same layer", basket, nil, []string{"cart"}, nil},
		{"unknown component", basket, nil, []string{"ghost"}, []string{`component "basket" depends on unknown component "ghost"`}},
		{"unknown source layer", lost, nil, []string{"cart"}, []string{`the packages of component "lost" must sit in exactly one layer`}},
		{"unknown target layer", basket, []Component{lost}, []string{"lost"}, []string{`the packages of component "lost" must sit in exactly one layer`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := mustParse(t, validYAML)
			tc.from.DependsOn = tc.dependsOn
			m.Components = append(append(m.Components, tc.from), tc.to...)
			var got []string
			for _, f := range Validate(m, "model.yaml") {
				got = append(got, f.Message)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("Validate() messages = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidateDuplicates(t *testing.T) {
	m := mustParse(t, validYAML)
	m.Layers = append(m.Layers, Layer{ID: "core", Directory: "internal/extra", Description: "Again."})
	m.Layers[1].External = append(m.Layers[1].External, m.Layers[1].External[0])
	m.Rules = append(m.Rules, m.Rules[0])
	got := Validate(m, "model.yaml")
	for _, want := range []string{
		`layer identifier "core" is used more than once`,
		`lists external path "example.com/money/..." more than once`,
		`rule identifier "no-exec" is used more than once`,
	} {
		if !hasMessage(got, want) {
			t.Errorf("Validate() = %v, want a finding that contains %q", got, want)
		}
	}
}

func hasMessage(findings []finding.Finding, part string) bool {
	for _, f := range findings {
		if f.Rule == finding.Model && f.Location == "model.yaml" && strings.Contains(f.Message, part) {
			return true
		}
	}
	return false
}

func TestComponentLayer(t *testing.T) {
	m := &Model{Module: "example.com/m", Layers: []Layer{{ID: "root", Directory: "."}, {ID: "a", Directory: "a"}, {ID: "b", Directory: "b"}}}
	for _, tc := range []struct {
		packages []string
		want     string
		ok       bool
	}{
		{[]string{"example.com/m"}, "root", true},
		{[]string{"example.com/m/..."}, "", false},
		{[]string{"example.com/m", "example.com/m/a"}, "", false},
		{[]string{"example.com/m/a/...", "example.com/m/a/sub"}, "a", true},
		{nil, "", false}, {[]string{"example.com/m/missing"}, "", false},
		{[]string{"example.com/m/a", "example.com/m/b"}, "", false},
	} {
		got, ok := ComponentLayer(m, Component{Packages: tc.packages})
		if got.ID != tc.want || ok != tc.ok {
			t.Errorf("ComponentLayer(%v)=%q,%v", tc.packages, got.ID, ok)
		}
	}
}

func TestValidateRootOwnership(t *testing.T) {
	withRoot := func() *Model {
		m := mustParse(t, versionTwoYAML())
		m.Layers = append(m.Layers, Layer{ID: "root", Directory: ".", Description: "The root package."})
		m.Components = append(m.Components, Component{
			ID:          "root",
			Containers:  []string{"server"},
			Description: "The root package.",
			Packages:    []string{m.Module},
		})
		return m
	}
	if got := Validate(withRoot(), "model.yaml"); len(got) != 0 {
		t.Fatalf("Validate(valid root model) = %v, want no findings", got)
	}
	dupLayer := withRoot()
	dupLayer.Layers = append(dupLayer.Layers, Layer{ID: "root-two", Directory: ".", Description: "A second root layer."})
	if got := Validate(dupLayer, "model.yaml"); !hasMessage(got, `layers "root" and "root-two" overlap`) {
		t.Errorf("Validate(duplicate root layers) = %v, want layer overlap finding", got)
	}
	dupOwner := withRoot()
	dupOwner.Components = append(dupOwner.Components, Component{
		ID:          "root-two",
		Containers:  []string{"server"},
		Description: "A second root owner.",
		Packages:    []string{dupOwner.Module},
	})
	if got := Validate(dupOwner, "model.yaml"); !hasMessage(got, `package patterns "example.com/shop" and "example.com/shop" overlap`) {
		t.Errorf("Validate(duplicate root owners) = %v, want component overlap finding", got)
	}
	wildcard := withRoot()
	wildcard.Components[len(wildcard.Components)-1].Packages = []string{wildcard.Module + "/..."}
	if got := Validate(wildcard, "model.yaml"); !hasMessage(got, `the packages of component "root" must sit in exactly one layer`) {
		t.Errorf("Validate(module wildcard) = %v, want single-layer finding", got)
	}
}

func TestValidateReachablePatterns(t *testing.T) {
	const module = "example.com/shop"
	for _, tc := range []struct {
		pattern string
		valid   bool
	}{
		{module, true}, {module + "/...", true}, {module + "/internal/core", true}, {module + "/internal/core/...", true},
		{"", false}, {"...", false}, {"./...", false}, {"../store", false}, {"/" + module, false}, {"-tags=x", false},
		{module + "/../other", false}, {module + "/.../core", false}, {module + "/.../...", false}, {module + "/core...", false},
		{module + "/st...ore", false}, {module + "/st...ore/...", false}, {module + "/v1..2/...", true},
		{module + "/", false}, {module + "/a b", false}, {module + "/a\n", false}, {module + `\a`, false},
		{module + "s/core", false}, {"example.com/other", false}, {"net/http", false},
	} {
		m := mustParse(t, versionTwoYAML())
		m.Rules[0].ForbidReachable = []string{tc.pattern}
		got := Validate(m, "model.yaml")
		if tc.valid != (len(got) == 0) || !tc.valid && !hasMessage(got, `of rule "no-exec" is not an import path in module`) {
			t.Errorf("Validate() of pattern %q = %v, want valid = %t", tc.pattern, got, tc.valid)
		}
	}
}

func TestValidateMethodSelectors(t *testing.T) {
	valid := Method{Package: "net/http", Receiver: "Client", Name: "Do"}
	for _, tc := range []struct {
		change func(*Method)
		field  string
	}{
		{func(*Method) {}, ""},
		{func(m *Method) { m.Package = "example.com/api.v2" }, ""},
		{func(m *Method) { m.Receiver = "client" }, ""},
		{func(m *Method) { m.Package = "net/..." }, "package"},
		{func(m *Method) { m.Package = "example.com/st...ore" }, "package"},
		{func(m *Method) { m.Package = "../http" }, "package"},
		{func(m *Method) { m.Package = "-toolexec=x" }, "package"},
		{func(m *Method) { m.Package = "" }, "package"},
		{func(m *Method) { m.Receiver = "*Client" }, "receiver"},
		{func(m *Method) { m.Receiver = "Client[int]" }, "receiver"},
		{func(m *Method) { m.Receiver = "http.Client" }, "receiver"},
		{func(m *Method) { m.Receiver = "_" }, "receiver"},
		{func(m *Method) { m.Receiver = "type" }, "receiver"},
		{func(m *Method) { m.Receiver = "" }, "receiver"},
		{func(m *Method) { m.Name = "do" }, "method"},
		{func(m *Method) { m.Name = "Do()" }, "method"},
		{func(m *Method) { m.Name = "Client.Do" }, "method"},
		{func(m *Method) { m.Name = "" }, "method"},
	} {
		method := valid
		tc.change(&method)
		m := mustParse(t, versionTwoYAML())
		m.Rules[0].ForbidMethods = []Method{method}
		got := Validate(m, "model.yaml")
		if tc.field == "" {
			if len(got) != 0 {
				t.Errorf("Validate() of %+v = %v, want no findings", method, got)
			}
			continue
		}
		if len(got) != 1 || !hasMessage(got, `rule "no-exec" has invalid forbid_methods `+tc.field+" ") {
			t.Errorf("Validate() of %+v = %v, want one finding for the %s", method, got, tc.field)
		}
	}
}

func layerDirectory(version int) func(string) (bool, error) {
	return func(directory string) (bool, error) { return ValidLayerDirectory(version, directory) }
}

func componentPackage(version int) func(string) (bool, error) {
	return func(path string) (bool, error) { return ValidComponentPackage(version, path) }
}

func TestSuggestPackageConstraints(t *testing.T) {
	for _, tc := range []struct {
		name    string
		check   func(string) (bool, error)
		value   string
		allowed bool
	}{
		{"directory", layerDirectory(1), "internal/core", true},
		{"directory", layerDirectory(1), "my-lib", true},
		{"directory", layerDirectory(1), "v2", false},
		{"directory", layerDirectory(1), "", false},
		{"directory", layerDirectory(1), ".", false},
		{"directory", layerDirectory(2), ".", true},
		{"directory", layerDirectory(2), "./", false},
		{"package", componentPackage(1), "example.com/m/v2", true},
		{"package", componentPackage(1), "example.com/m/a+b", false},  // the version 1 schema rejects it
		{"package", componentPackage(1), "example.com/m/dot.", false}, // only the import path rule rejects it
		{"package", componentPackage(1), "example.com/m/...", false},  // a candidate is never a wildcard
		{"package", componentPackage(1), "example.com/m/a b", false},
		{"package", componentPackage(2), "example.com/m/a+b", true},
		{"package", componentPackage(2), "example.com/m/dot.", false},
	} {
		if got, err := tc.check(tc.value); err != nil || got != tc.allowed {
			t.Errorf("%s %q = %t, %v, want %t", tc.name, tc.value, got, err, tc.allowed)
		}
	}
}

func TestValidateRepeatedAPIConfiguration(t *testing.T) {
	m := mustParse(t, validYAML)
	// The identifier of a component can also identify a configuration.
	m.APIConfigurations = []APIConfiguration{{ID: "linux", GOOS: "linux"}, {ID: m.Components[0].ID, GOOS: "linux"}}
	if got := Validate(m, "model.yaml"); len(got) != 0 {
		t.Errorf("Validate() of different identifiers = %v, want no findings", got)
	}
	m.APIConfigurations[1] = APIConfiguration{ID: "linux", GOOS: "windows"}
	got := Validate(m, "model.yaml")
	if want := `API configuration identifier "linux" is used more than once`; len(got) != 1 || got[0].Message != want {
		t.Errorf("Validate() = %v, want one finding %q", got, want)
	}
}
