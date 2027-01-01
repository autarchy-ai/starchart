package schema

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/google/go-cmp/cmp"
)

// validDocument returns a small model that meets the schema.
func validDocument() map[string]any {
	return map[string]any{
		"version":          1,
		"module":           "example.com/shop",
		"system":           map[string]any{"id": "shop", "name": "Shop", "description": "Sells things."},
		"people":           []any{},
		"external_systems": []any{},
		"relationships":    []any{},
		"containers": []any{
			map[string]any{"id": "server", "name": "Server", "technology": "Go", "description": "Serves the shop."},
		},
		"layers": []any{
			map[string]any{"id": "core", "directory": "internal/core", "description": "Rules.", "uses": []any{}, "external": []any{}},
		},
		"components":   []any{},
		"test_modules": []any{},
		"rules": []any{
			map[string]any{
				"id":             "no-panic",
				"description":    "No panics.",
				"scope":          map[string]any{"layers": []any{"core"}, "test_files": false},
				"forbid_symbols": []any{"panic", "os.Exit"},
				"fix":            "Return an error.",
			},
		},
	}
}

func TestValidateValid(t *testing.T) {
	violations, err := Validate(validDocument())
	if err != nil || len(violations) != 0 {
		t.Errorf("Validate() = %v, %v, want no violations", violations, err)
	}
}

func TestValidateViolations(t *testing.T) {
	doc := validDocument()
	doc["version"] = 4
	doc["extra"] = true
	doc["layers"] = []any{
		map[string]any{"id": "Core", "directory": "internal/core", "description": "Rules.", "uses": []any{}, "external": []any{}},
	}
	violations, err := Validate(doc)
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	var got []string
	for _, v := range violations {
		got = append(got, v.Location)
		if v.Message == "" {
			t.Errorf("violation at %q has no message", v.Location)
		}
	}
	if diff := cmp.Diff([]string{"", "/layers/0/id", "/version"}, got); diff != "" {
		t.Errorf("violation locations (-want +got):\n%s", diff)
	}
}

func TestValidateMissingAndUnknown(t *testing.T) {
	violations, err := Validate(map[string]any{"version": 1, "unknown": true})
	if err != nil || len(violations) == 0 {
		t.Fatalf("Validate() = %v, %v, want violations", violations, err)
	}
	var messages []string
	for _, v := range violations {
		messages = append(messages, v.Message)
	}
	joined := strings.Join(messages, "\n")
	for _, want := range []string{"missing properties", "unknown"} {
		if !strings.Contains(joined, want) {
			t.Errorf("violation messages = %q, want one that contains %q", joined, want)
		}
	}
}

// versionTwoDocument returns a version 2 model with each prohibition.
func versionTwoDocument() (doc, rule map[string]any) {
	doc = validDocument()
	doc["version"] = 2
	rule = map[string]any{
		"id":               "no-store",
		"description":      "No store.",
		"scope":            map[string]any{"layers": []any{"core"}, "test_files": false},
		"forbid_reachable": []any{"example.com/shop/internal/store/..."},
		"forbid_methods":   []any{map[string]any{"package": "example.com/api", "receiver": "Client", "method": "Delete"}},
		"fix":              "Use the public operation.",
	}
	doc["rules"] = []any{rule}
	return doc, rule
}

// versionThreeDocument returns a version 3 model with forbid_call_paths.
func versionThreeDocument() (doc, rule map[string]any) {
	doc, rule = versionTwoDocument()
	doc["version"] = 3
	rule["forbid_call_paths"] = []any{"example.com/shop/internal/store/..."}
	return doc, rule
}

func TestValidateModelVersions(t *testing.T) {
	two, _ := versionTwoDocument()
	three, _ := versionThreeDocument()
	for _, doc := range []any{validDocument(), two, three} {
		if violations, err := Validate(doc); err != nil || len(violations) != 0 {
			t.Errorf("Validate(%v) = %v, %v, want no violations", doc, violations, err)
		}
	}
	for _, version := range []any{nil, 0, 4, "1", "2", "3", 2.5, true, []any{2}} {
		doc := validDocument()
		doc["version"] = version
		violations, err := Validate(doc)
		want := []Violation{{Location: "/version", Message: "value must be the integer 1, 2 or 3"}}
		if diff := cmp.Diff(want, violations); err != nil || diff != "" {
			t.Errorf("Validate() of version %v: error = %v, violations (-want +got):\n%s", version, err, diff)
		}
	}
	for _, doc := range []any{nil, "version: 2", []any{}, map[string]any{}} {
		if violations, err := Validate(doc); err != nil || len(violations) == 0 {
			t.Errorf("Validate(%v) = %v, %v, want violations", doc, violations, err)
		}
	}
}

func TestValidateVersionThreeRules(t *testing.T) {
	const callPaths = "forbid_call_paths"
	for name, tc := range map[string]struct {
		change   func(rule map[string]any)
		location string
	}{
		"call paths only": {func(r map[string]any) { delete(r, "forbid_reachable"); delete(r, "forbid_methods") }, ""},
		"with permit":     {func(r map[string]any) { r["permit_packages"] = []any{"example.com/shop/internal/facade"} }, ""},
		"no prohibition": {func(r map[string]any) {
			delete(r, "forbid_reachable")
			delete(r, "forbid_methods")
			delete(r, callPaths)
		}, "/rules/0"},
		"unknown field": {func(r map[string]any) { r["forbid_calls"] = []any{"x"} }, "/rules/0"},
		"empty list":    {func(r map[string]any) { r[callPaths] = []any{} }, "/rules/0/forbid_call_paths"},
		"pattern twice": {func(r map[string]any) { r[callPaths] = []any{"a.b/c", "a.b/c"} }, "/rules/0/forbid_call_paths"},
		"pattern type":  {func(r map[string]any) { r[callPaths] = []any{1} }, "/rules/0/forbid_call_paths/0"},
		"pattern space": {func(r map[string]any) { r[callPaths] = []any{"a b"} }, "/rules/0/forbid_call_paths/0"},
	} {
		t.Run(name, func(t *testing.T) {
			doc, rule := versionThreeDocument()
			tc.change(rule)
			requireRuleLocation(t, doc, tc.location)
		})
	}
	v1 := validDocument()
	v2, v2Rule := versionTwoDocument()
	v1Rule, ok := v1["rules"].([]any)[0].(map[string]any)
	if !ok {
		t.Fatal("validDocument rule has unexpected type")
	}
	v1Rule[callPaths] = []any{"example.com/shop/internal/store"}
	v2Rule[callPaths] = []any{"example.com/shop/internal/store"}
	requireRuleLocation(t, v1, "/rules/0")
	requireRuleLocation(t, v2, "/rules/0")
}

func requireRuleLocation(t *testing.T, doc map[string]any, want string) {
	t.Helper()
	violations, err := Validate(doc)
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if want == "" {
		if len(violations) != 0 {
			t.Errorf("Validate() = %v, want no violations", violations)
		}
		return
	}
	if len(violations) == 0 || violations[0].Location != want {
		t.Errorf("Validate() = %v, want violation at %q", violations, want)
	}
}

func TestVersionThreeMatchesVersionTwoProperties(t *testing.T) {
	v2Top, v2Rule := decodeSchemaKeys(t, modelV2Schema)
	v3Top, v3Rule := decodeSchemaKeys(t, modelV3Schema)
	if diff := cmp.Diff(v2Top, v3Top); diff != "" {
		t.Errorf("top-level schema properties (-v2 +v3):\n%s", diff)
	}
	v2Rule["forbid_call_paths"] = true
	if diff := cmp.Diff(v2Rule, v3Rule); diff != "" {
		t.Errorf("rule schema properties (-v2+forbid_call_paths +v3):\n%s", diff)
	}
}

func decodeSchemaKeys(t *testing.T, data []byte) (top, rule map[string]bool) {
	t.Helper()
	var doc struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var rules struct {
		Items struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"items"`
	}
	if err := json.Unmarshal(doc.Properties["rules"], &rules); err != nil {
		t.Fatal(err)
	}
	top, rule = map[string]bool{}, map[string]bool{}
	for k := range doc.Properties {
		top[k] = true
	}
	for k := range rules.Items.Properties {
		rule[k] = true
	}
	return top, rule
}

func TestValidateVersionTwoRules(t *testing.T) {
	const reachable, methods = "forbid_reachable", "forbid_methods"
	method := map[string]any{"package": "example.com/api", "receiver": "Client", "method": "Delete"}
	for name, tc := range map[string]struct {
		change   func(rule map[string]any)
		location string
	}{
		"one new prohibition":   {func(r map[string]any) { delete(r, methods) }, ""},
		"other new prohibition": {func(r map[string]any) { delete(r, reachable) }, ""},
		"old prohibitions":      {func(r map[string]any) { r["forbid_symbols"], r["forbid_imports"] = []any{"panic"}, []any{"os"} }, ""},
		"no prohibition":        {func(r map[string]any) { delete(r, reachable); delete(r, methods) }, "/rules/0"},
		"unknown field":         {func(r map[string]any) { r["forbid_calls"] = []any{"x"} }, "/rules/0"},
		"no pattern":            {func(r map[string]any) { r[reachable] = []any{} }, "/rules/0/forbid_reachable"},
		"pattern twice":         {func(r map[string]any) { r[reachable] = []any{"a.b/c", "a.b/c"} }, "/rules/0/forbid_reachable"},
		"pattern type":          {func(r map[string]any) { r[reachable] = []any{1} }, "/rules/0/forbid_reachable/0"},
		"pattern space":         {func(r map[string]any) { r[reachable] = []any{"a b"} }, "/rules/0/forbid_reachable/0"},
		"no method":             {func(r map[string]any) { r[methods] = []any{} }, "/rules/0/forbid_methods"},
		"method twice":          {func(r map[string]any) { r[methods] = []any{method, method} }, "/rules/0/forbid_methods"},
		"method text":           {func(r map[string]any) { r[methods] = []any{"example.com/api.Client.Delete"} }, "/rules/0/forbid_methods/0"},
		"method part missing":   {func(r map[string]any) { r[methods] = []any{map[string]any{"package": "a.b/c", "method": "M"}} }, "/rules/0/forbid_methods/0"},
		"method part empty": {func(r map[string]any) {
			r[methods] = []any{map[string]any{"package": "a.b/c", "receiver": "", "method": "M"}}
		}, "/rules/0/forbid_methods/0/receiver"},
		"method part unknown": {func(r map[string]any) {
			r[methods] = []any{map[string]any{"package": "a.b/c", "receiver": "T", "method": "M", "pointer": true}}
		}, "/rules/0/forbid_methods/0"},
		"components only": {func(r map[string]any) {
			r["scope"] = map[string]any{"components": []any{"cart"}, "test_files": true}
			r["except_packages"], r["except_test_components"], r["permit_packages"] = []any{"a.b/c/..."}, []any{"cart"}, []any{"a.b/c"}
		}, ""},
		"packages only": {func(r map[string]any) {
			r["scope"] = map[string]any{"packages": []any{"a.b/c/..."}, "test_files": false}
		}, ""},
		"no selector":        {func(r map[string]any) { r["scope"] = map[string]any{"test_files": false} }, "/rules/0/scope"},
		"no components":      {func(r map[string]any) { scopeOf(r)["components"] = []any{} }, "/rules/0/scope/components"},
		"component twice":    {func(r map[string]any) { scopeOf(r)["components"] = []any{"a", "a"} }, "/rules/0/scope/components"},
		"component name":     {func(r map[string]any) { scopeOf(r)["components"] = []any{"A"} }, "/rules/0/scope/components/0"},
		"no packages":        {func(r map[string]any) { scopeOf(r)["packages"] = []any{} }, "/rules/0/scope/packages"},
		"package twice":      {func(r map[string]any) { scopeOf(r)["packages"] = []any{"a.b", "a.b"} }, "/rules/0/scope/packages"},
		"package space":      {func(r map[string]any) { scopeOf(r)["packages"] = []any{"a b"} }, "/rules/0/scope/packages/0"},
		"nested expression":  {func(r map[string]any) { scopeOf(r)["any"] = []any{map[string]any{"layers": []any{"core"}}} }, "/rules/0/scope"},
		"no except_packages": {func(r map[string]any) { r["except_packages"] = []any{} }, "/rules/0/except_packages"},
		"no test exceptions": {func(r map[string]any) { r["except_test_components"] = []any{} }, "/rules/0/except_test_components"},
		"no permissions":     {func(r map[string]any) { r["permit_packages"] = []any{} }, "/rules/0/permit_packages"},
		"permission type":    {func(r map[string]any) { r["permit_packages"] = []any{true} }, "/rules/0/permit_packages/0"},
	} {
		t.Run(name, func(t *testing.T) {
			doc, rule := versionTwoDocument()
			tc.change(rule)
			violations, err := Validate(doc)
			if err != nil {
				t.Fatal(err)
			}
			if (len(violations) == 0) != (tc.location == "") {
				t.Fatalf("Validate() = %v, want a violation at %q", violations, tc.location)
			}
			for _, v := range violations {
				if v.Location != tc.location {
					t.Errorf("violation = %+v, want it at %q", v, tc.location)
				}
			}
		})
	}
}

func scopeOf(rule map[string]any) map[string]any {
	scope, _ := rule["scope"].(map[string]any)
	return scope
}

func TestValidateVersionOneRejectsVersionTwoSelectors(t *testing.T) {
	for _, field := range []string{"components", "packages"} {
		doc := validDocument()
		rules, _ := doc["rules"].([]any)
		rule, _ := rules[0].(map[string]any)
		scopeOf(rule)[field] = []any{"core"}
		violations, err := Validate(doc)
		if err != nil || len(violations) != 1 || violations[0].Location != "/rules/0/scope" || !strings.Contains(violations[0].Message, field) {
			t.Errorf("Validate() of version 1 with %s = %v, %v, want one violation that names the field", field, violations, err)
		}
	}
}

func TestValidateVersionOneRejectsVersionTwoFields(t *testing.T) {
	for _, field := range []string{"forbid_reachable", "forbid_methods", "except_packages", "except_test_components", "permit_packages"} {
		doc, rule := versionTwoDocument()
		rule["except_packages"], rule["except_test_components"], rule["permit_packages"] = []any{"a.b/c"}, []any{"cart"}, []any{"a.b/d"}
		doc["version"] = 1
		one := map[string]any{"id": rule["id"], "description": rule["description"], "scope": rule["scope"], "fix": rule["fix"], "forbid_symbols": []any{"panic"}, field: rule[field]}
		doc["rules"] = []any{one}
		violations, err := Validate(doc)
		if err != nil || len(violations) != 1 || violations[0].Location != "/rules/0" || !strings.Contains(violations[0].Message, field) {
			t.Errorf("Validate() of version 1 with %s = %v, %v, want one violation that names the field", field, violations, err)
		}
	}
}

// apiDocument returns a version 2 model with two API configurations. The
// second one is the one that a test changes.
func apiDocument() (doc, configuration map[string]any) {
	doc, _ = versionTwoDocument()
	configuration = map[string]any{"id": "linux-amd64", "goos": "linux", "goarch": "amd64", "tags": []any{"integration", "go1.27", "_é2"}}
	doc["api_configurations"] = []any{map[string]any{"id": "js", "goos": "js", "goarch": "wasm"}, configuration}
	return doc, configuration
}

func TestValidateAPIConfigurations(t *testing.T) {
	valid, _ := apiDocument()
	if violations, err := Validate(valid); err != nil || len(violations) != 0 {
		t.Errorf("Validate() of two configurations = %v, %v, want no violations", violations, err)
	}
	requireViolation := func(name, location string, doc map[string]any) {
		t.Helper()
		violations, err := Validate(doc)
		if err != nil || len(violations) != 1 || violations[0].Location != location {
			t.Errorf("Validate() with %s = %v, %v, want one violation at %q", name, violations, err, location)
		}
	}
	const second = "/api_configurations/1"
	for _, value := range []any{"", "a,b", "a b", "a\"b", "a'b", "-a", "a=b", "a\nb", "../x", 1, nil} {
		for _, field := range []string{"id", "goos", "goarch"} {
			doc, configuration := apiDocument()
			configuration[field] = value
			requireViolation(field, second+"/"+field, doc)
		}
		doc, configuration := apiDocument()
		configuration["tags"] = []any{value}
		requireViolation("tags", second+"/tags/0", doc)
	}
	for _, field := range []string{"id", "goos", "goarch"} {
		doc, configuration := apiDocument()
		delete(configuration, field)
		requireViolation("no "+field, second, doc)
	}
	doc, configuration := apiDocument()
	configuration["cgo"] = true
	requireViolation("an unknown field", second, doc)
	doc, configuration = apiDocument()
	configuration["tags"] = []any{"a", "a"}
	requireViolation("a repeated tag", second+"/tags", doc)
	doc, _ = apiDocument()
	doc["api_configurations"] = []any{}
	requireViolation("no configuration", "/api_configurations", doc)
}

func TestValidateVersionOneRejectsAPIConfigurations(t *testing.T) {
	doc := validDocument()
	two, _ := apiDocument()
	doc["api_configurations"] = two["api_configurations"]
	violations, err := Validate(doc)
	if err != nil || len(violations) != 1 || violations[0].Location != "" || !strings.Contains(violations[0].Message, "api_configurations") {
		t.Errorf("Validate() = %v, %v, want one violation that names the field", violations, err)
	}
}

// TestModelSchemasDifferOnlyInVersionTwoParts keeps the two independent
// schema files the same outside the parts that version 2 adds.
func TestModelSchemasDifferOnlyInVersionTwoParts(t *testing.T) {
	var one, two map[string]any
	for data, target := range map[*[]byte]*map[string]any{&modelSchema: &one, &modelV2Schema: &two} {
		if err := json.Unmarshal(*data, target); err != nil {
			t.Fatal(err)
		}
	}
	schemaObject(t, two, "properties", "api_configurations")
	delete(schemaObject(t, two, "properties"), "api_configurations")
	rule := schemaObject(t, two, "properties", "rules", "items")
	fields := schemaObject(t, rule, "properties")
	delete(fields, "forbid_reachable")
	delete(fields, "forbid_methods")
	delete(fields, "except_packages")
	delete(fields, "except_test_components")
	delete(fields, "permit_packages")
	scope := schemaObject(t, fields, "scope")
	delete(scope, "anyOf")
	delete(scope, "description")
	scope["required"] = []any{"layers", "test_files"}
	delete(schemaObject(t, scope, "properties"), "components")
	delete(schemaObject(t, scope, "properties"), "packages")
	alternatives, ok := rule["anyOf"].([]any)
	if !ok || len(alternatives) != 4 {
		t.Fatalf("anyOf = %v, want four alternatives", rule["anyOf"])
	}
	rule["anyOf"] = alternatives[:2]
	schemaObject(t, two, "properties", "version")["const"] = 1.0
	schemaObject(t, two, "$defs")["text"] = schemaObject(t, one, "$defs", "text")
	// Version 1 keeps its narrower Go path, symbol and layer directory patterns.
	dirTwo := schemaObject(t, two, "properties", "layers", "items", "properties", "directory")
	if _, ok := dirTwo["description"].(string); !ok {
		t.Fatalf("version 2 layers[].directory has no description: %v", dirTwo)
	}
	delete(dirTwo, "description")
	for _, keys := range [][]string{
		{"properties", "module"},
		{"properties", "layers", "items", "properties", "directory"},
		{"properties", "rules", "items", "properties", "forbid_imports", "items"},
		{"properties", "rules", "items", "properties", "forbid_symbols", "items"},
		{"$defs", "importPath"},
		{"$defs", "packagePattern"},
	} {
		for _, document := range []map[string]any{one, two} {
			value := schemaObject(t, document, keys...)
			delete(value, "type")
			delete(value, "pattern")
			delete(value, "$ref")
		}
	}
	for _, key := range []string{"$id", "title", "description"} {
		if one[key] == two[key] {
			t.Errorf("%s = %v in both schemas, want different values", key, one[key])
		}
		delete(one, key)
		delete(two, key)
	}
	if diff := cmp.Diff(one, two); diff != "" {
		t.Errorf("the schemas differ outside the version 2 parts (-one +two):\n%s", diff)
	}
}

func schemaObject(t *testing.T, object map[string]any, keys ...string) map[string]any {
	t.Helper()
	for _, key := range keys {
		next, ok := object[key].(map[string]any)
		if !ok {
			t.Fatalf("the schema has no object %q", key)
		}
		object = next
	}
	return object
}

func TestValidateNotJSON(t *testing.T) {
	if _, err := Validate(map[string]any{"version": math.Inf(1)}); err == nil {
		t.Errorf("Validate() of an infinite number: error = nil, want an error")
	}
}

func TestCompileErrors(t *testing.T) {
	for name, data := range map[string]string{
		"not JSON":       "{",
		"invalid schema": `{"type": 5}`,
	} {
		if _, err := compile([]byte(data)); err == nil {
			t.Errorf("compile(%s) error = nil, want an error", name)
		}
	}
}

func TestSystemSchemas(t *testing.T) {
	for name, validate := range map[string]func(any) ([]Violation, error){"system": ValidateSystem, "report": ValidateImportReport} {
		t.Run(name, func(t *testing.T) {
			for _, doc := range []any{map[string]any{}, map[string]any{"version": "2"}, map[string]any{"version": "1", "extra": true}, map[string]any{"version": "2", "extra": true}} {
				v, err := validate(doc)
				if err != nil || len(v) == 0 {
					t.Fatalf("invalid document accepted: %v %v", v, err)
				}
			}
		})
	}
}

func TestSchemasDoNotLoadRemoteResources(t *testing.T) {
	if _, err := compile([]byte(`{"$ref":"file:///tmp/not-a-schema.json"}`)); err == nil || !strings.Contains(err.Error(), "external schema loading is disabled") {
		t.Fatalf("external loader enabled: %v", err)
	}
}

func TestEmbeddedSystemFixtures(t *testing.T) {
	for _, tc := range []struct {
		name     string
		validate func(any) ([]Violation, error)
	}{{"system.yaml", ValidateSystem}, {"consumer.json", ValidateImportReport}, {"provider.json", ValidateImportReport}, {"python.json", ValidateImportReport}} {
		data, err := os.ReadFile("../cmd/starchart/testdata/system/" + tc.name) // #nosec G304 -- The fixed fixture list is local test data.
		if err != nil {
			t.Fatal(err)
		}
		var doc any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		if v, err := tc.validate(doc); err != nil || len(v) > 0 {
			t.Fatalf("fixture %s: %v %v", tc.name, v, err)
		}
	}
	for _, doc := range []any{map[string]any{"kind": "standard"}, map[string]any{"kind": "go", "module": "example.org/a", "version": "local"}} {
		if v, err := ValidateResolution(doc); err != nil || len(v) > 0 {
			t.Fatalf("valid selection: %v %v", v, err)
		}
	}
	if v, err := ValidateResolution(map[string]any{"kind": "standard", "module": "example.org/a"}); err != nil || len(v) == 0 {
		t.Fatalf("closed selection: %v %v", v, err)
	}
}

func TestValidateScope(t *testing.T) {
	scope := map[string]any{"language": "python", "interpreter": "3.14.0", "platform": "linux", "tests": true}
	if v, err := ValidateScope(scope); err != nil || len(v) > 0 {
		t.Fatalf("valid scope: %v %v", v, err)
	}
	delete(scope, "tests")
	if v, err := ValidateScope(scope); err != nil || len(v) == 0 {
		t.Fatalf("partial scope: %v %v", v, err)
	}
}

func TestCachedSchemaCompilationFailure(t *testing.T) {
	if _, err := validateCached(nil, func() (*jsonschema.Schema, error) { return nil, errors.New("compile failed") }); err == nil {
		t.Fatal("compilation error lost")
	}
	if _, err := compileAt([]byte(`true`), "%"); err == nil {
		t.Fatal("invalid resource identifier accepted")
	}
}

// TestValidateConcurrent proves that calls that share the compiled schemas do
// not change the result of each other. The race detector checks the shared data.
func TestValidateConcurrent(t *testing.T) {
	two, _ := versionTwoDocument()
	three, _ := versionThreeDocument()
	four := validDocument()
	four["version"] = 4
	want := [][]Violation{nil, nil, nil, {{Location: "/version", Message: "value must be the integer 1, 2 or 3"}}}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			for i := range 40 {
				doc := []any{validDocument(), two, three, four}[i%4]
				violations, err := Validate(doc)
				if diff := cmp.Diff(want[i%4], violations); err != nil || diff != "" {
					t.Errorf("Validate(%v): error = %v, violations (-want +got):\n%s", doc, err, diff)
				}
			}
		})
	}
	group.Wait()
}

// BenchmarkValidate compares the reuse of the compiled schema with a
// compilation for each call.
func BenchmarkValidate(b *testing.B) {
	for name, validate := range map[string]func(any) ([]Violation, error){
		"reuse": Validate,
		"compile": func(document any) ([]Violation, error) {
			return validateCached(document, func() (*jsonschema.Schema, error) { return compile(modelSchema) })
		},
	} {
		b.Run(name, func(b *testing.B) {
			doc := validDocument()
			b.ReportAllocs()
			for b.Loop() {
				if violations, err := validate(doc); err != nil || len(violations) != 0 {
					b.Fatalf("validate() = %v, %v, want no violations", violations, err)
				}
			}
		})
	}
}

func layerDirectory(version int) func(string) ([]Violation, error) {
	return func(directory string) ([]Violation, error) { return ValidateLayerDirectory(version, directory) }
}

func componentPackage(version int) func(string) ([]Violation, error) {
	return func(pattern string) ([]Violation, error) { return ValidateComponentPackage(version, pattern) }
}

func TestValidateModelParts(t *testing.T) {
	for _, tc := range []struct {
		name     string
		validate func(string) ([]Violation, error)
		valid    []string
		invalid  []string
	}{
		{"version 1 layer directory", layerDirectory(1), []string{"internal/my-core"}, []string{"internal/v2", "."}},
		{"version 2 layer directory", layerDirectory(2), []string{"internal/my-core", "."}, []string{"internal/v2", "./", "..", "./api", "/"}},
		{"version 3 layer directory", layerDirectory(3), []string{"internal/my-core", "."}, []string{"internal/v2", "./", "..", "./api", "/"}},
		{"version 1 component package", componentPackage(1), []string{"example.com/m/v2/..."}, []string{"example.com/m/a+b"}},
		{"version 2 component package", componentPackage(2), []string{"example.com/m/a+b"}, []string{"example.com/m/a b"}},
		{"version 3 component package", componentPackage(3), []string{"example.com/m/a+b"}, []string{"example.com/m/a b"}},
	} {
		for _, valid := range tc.valid {
			if v, err := tc.validate(valid); err != nil || len(v) > 0 {
				t.Errorf("%s %q: %v %v", tc.name, valid, v, err)
			}
		}
		for _, invalid := range tc.invalid {
			if v, err := tc.validate(invalid); err != nil || len(v) != 1 {
				t.Errorf("%s %q: %v %v", tc.name, invalid, v, err)
			}
		}
	}
}
