package model

import (
	"encoding/json/v2"
	"maps"
	"strings"
	"testing"
)

const reportFixture = `{"version":"1","producer":{"name":"inventory","version":"0.1.0"},"unit":"shop","revision":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","scope":{"language":"go","goos":"linux","goarch":"amd64","tags":[],"cgo":false,"tests":true},"coverage":{"status":"complete","gaps":[]},"imports":[{"source":"example.org/shop","target":"example.org/stock/api","site":{"path":"main.go","line":8,"column":2},"resolution":{"kind":"go","module":"example.org/stock","version":"v1.2.0","revision":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}]}`
const bindingFixture = `{"consumer":"shop","provider":"stock","resolution":{"kind":"go","module":"example.org/stock","version":"v1.2.0","revision":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}`

const reportV2Fixture = `{"version":"2","producer":{"name":"starchart-python","version":"1.2.1"},"unit":"shop","revision":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","scope":{"language":"python","interpreter":"3.14.0","platform":"linux","tests":true},"coverage":{"status":"complete","gaps":[]},"imports":[],"services":["contracts/stock/v1"],"operations":[{"service":"contracts/stock/v1","operation":"getItem","site":{"path":"shop/app.py","line":14,"column":12}},{"service":"contracts/stock/v1","site":{"path":"shop/app.py","line":20,"column":5}}]}`

func TestParseImportReport(t *testing.T) {
	r, err := ParseImportReport([]byte(reportFixture))
	if err != nil || r == nil {
		t.Fatalf("valid report: %v", err)
	}
	raw, err := json.Marshal(r)
	if err != nil || strings.Contains(string(raw), "services") || strings.Contains(string(raw), "operations") {
		t.Fatalf("version 1 report leaked version 2 fields: %s %v", raw, err)
	}
	for _, data := range []string{
		strings.Replace(reportFixture, `"version":"1"`, `"version":"3"`, 1),
		strings.Replace(reportFixture, `"version":"1"`, `"version":"2"`, 1),
		strings.Replace(reportFixture, `"imports":[`, `"services":[],"operations":[],"imports":[`, 1),
		strings.Replace(reportFixture, `"line":8`, `"line":0`, 1), strings.Replace(reportFixture, `"line":8`, `"line":1.5`, 1),
		strings.Replace(reportFixture, "main.go", "../secret", 1), strings.Replace(reportFixture, "v1.2.0", "v01.2.0", 1),
		strings.Replace(reportFixture, `"status":"complete"`, `"status":"incomplete"`, 1),
		strings.Replace(reportFixture, `"tags":[]`, `"tags":["x","x"]`, 1),
		strings.Replace(reportFixture, `"kind":"go"`, `"kind":"python"`, 1),
		strings.ReplaceAll(reportFixture, strings.Repeat("a", 40), strings.Repeat("0", 40)), reportFixture + "{}",
		strings.Replace(reportFixture, `"module":"example.org/stock"`, `"module":"example.org/stock","replacement":{"local":"../host"}`, 1),
	} {
		if r, err := ParseImportReport([]byte(data)); err == nil || r != nil {
			t.Errorf("invalid report accepted: %.100q", data)
		}
	}
}

func TestParseImportReportV2(t *testing.T) {
	r, err := ParseImportReport([]byte(reportV2Fixture))
	if err != nil || r == nil {
		t.Fatalf("valid v2 report: %v", err)
	}
	if r.Version != "2" || len(r.Services) != 1 || len(r.Operations) != 2 || r.Operations[0].Operation != "getItem" || r.Operations[1].Operation != "" {
		t.Fatalf("unexpected v2 report: %+v", r)
	}
	empty := strings.Replace(reportV2Fixture, `["contracts/stock/v1"]`, `[]`, 1)
	before, _, _ := strings.Cut(empty, `"operations":[`)
	empty = before + `"operations":[]}`
	r2, err := ParseImportReport([]byte(empty))
	if err != nil || r2 == nil {
		t.Fatalf("empty v2 report: %v", err)
	}
	raw, err := json.Marshal(r2)
	if err != nil || !strings.Contains(string(raw), `"services":[]`) || !strings.Contains(string(raw), `"operations":[]`) {
		t.Fatalf("empty v2 lists omitted: %s %v", raw, err)
	}
}

func TestParseImportReportV2Rejects(t *testing.T) {
	if r, err := ParseImportReport([]byte(strings.Replace(reportV2Fixture, `"version":"2"`, `"version":"3"`, 1))); err == nil || r != nil || err.Error() != RuleUnsupportedVersion {
		t.Fatalf("version 3: %v", err)
	}
	for _, data := range []string{
		strings.Replace(reportV2Fixture, `,"services":["contracts/stock/v1"]`, "", 1),
		strings.Replace(reportV2Fixture, `"contracts/stock/v1"`, `"contracts/stock/v1","contracts/stock/v1"`, 1),
		strings.Replace(reportV2Fixture, `"contracts/stock/v1"`, `"Bad/Service"`, 1),
		strings.Replace(reportV2Fixture, `"getItem"`, `""`, 1),
		strings.Replace(reportV2Fixture, `"getItem"`, `"bad op"`, 1),
		strings.Replace(reportV2Fixture, `"shop/app.py"`, `"../secret.py"`, 1),
		strings.Replace(reportV2Fixture, `"shop/app.py"`, `"C:/secret.py"`, 1),
		strings.Replace(reportV2Fixture, `"line":14`, `"line":0`, 1),
		strings.Replace(reportV2Fixture, `"operation":"getItem"`, `"operation":"getItem","extra":1`, 1),
		strings.Replace(reportV2Fixture, `"services":["contracts/stock/v1"]`, `"services":["contracts/other/v1"]`, 1),
	} {
		if r, err := ParseImportReport([]byte(data)); err == nil || r != nil || err.Error() != RuleInvalidReport {
			t.Errorf("bad v2 report %.120q: %v", data, err)
		}
	}
}

func TestParseBinding(t *testing.T) {
	if b, err := ParseBinding([]byte(bindingFixture)); err != nil || b == nil {
		t.Fatalf("valid binding: %v", err)
	}
	for _, data := range []string{bindingFixture + "{}", strings.Replace(bindingFixture, `"provider":"stock"`, `"provider":"shop"`, 1), strings.Replace(bindingFixture, `,"revision":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"`, "", 1), strings.Repeat(" ", BindingLimit+1), `{"consumer":"shop","provider":"stock","resolution":{"kind":"standard"}}`} {
		if b, err := ParseBinding([]byte(data)); err == nil || b != nil {
			t.Errorf("bad binding accepted: %.100q", data)
		}
	}
}

func TestBindingRetainsInputShape(t *testing.T) {
	for _, extra := range []string{`,"package":""`, `,"detail":""`, `,"replacement":null`} {
		data := strings.Replace(bindingFixture, `"kind":"go"`, `"kind":"go"`+extra, 1)
		if b, err := ParseBinding([]byte(data)); err == nil || b != nil {
			t.Errorf("binding hid disallowed input: %s", data)
		}
	}
}

func TestCanonicalGoVersions(t *testing.T) {
	for _, version := range []string{"v1.2", "v1.2.0+metadata"} {
		data := strings.Replace(reportFixture, "v1.2.0", version, 1)
		if r, err := ParseImportReport([]byte(data)); err == nil || r != nil {
			t.Errorf("noncanonical selection accepted: %s", version)
		}
	}
}

func TestPythonReportAndBinding(t *testing.T) {
	data := strings.Replace(reportFixture, `"scope":{"language":"go","goos":"linux","goarch":"amd64","tags":[],"cgo":false,"tests":true}`, `"scope":{"language":"python","interpreter":"3.14.0","platform":"linux","tests":true}`, 1)
	data = strings.ReplaceAll(data, "example.org/shop", "shop")
	data = strings.ReplaceAll(data, "example.org/stock/api", "stock.api")
	data = strings.Replace(data, `"kind":"go","module":"example.org/stock","version":"v1.2.0"`, `"kind":"python","package":"stock","detail":"exact"`, 1)
	if r, err := ParseImportReport([]byte(data)); err != nil || r == nil {
		t.Fatalf("Python report: %v", err)
	}
	binding := strings.Replace(bindingFixture, `"kind":"go","module":"example.org/stock","version":"v1.2.0"`, `"kind":"python","package":"stock","detail":"exact"`, 1)
	if b, err := ParseBinding([]byte(binding)); err != nil || b == nil {
		t.Fatalf("Python binding: %v", err)
	}
	binding = strings.Replace(binding, "exact", "collapsed", 1)
	if _, err := ParseBinding([]byte(binding)); err == nil {
		t.Fatal("collapsed binding accepted")
	}
}

func TestBuildScopeOutput(t *testing.T) {
	for _, scope := range []BuildScope{{Language: "go", GOOS: "linux", GOARCH: "amd64"}, {Language: Python, Interpreter: "3.14.0", Platform: "linux"}} {
		raw, err := json.Marshal(scope)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		if scope.Language == "go" {
			if _, ok := fields["tags"]; !ok {
				t.Fatal("Go tags omitted")
			}
		} else if _, ok := fields["tags"]; ok {
			t.Fatal("Python scope acquired Go fields")
		}
	}
}

func TestStrictReportKeysAndUnknownFields(t *testing.T) {
	for _, data := range []string{
		strings.Replace(reportFixture, `"unit":"shop"`, `"unit":"shop","\u0075nit":"stock"`, 1),
		strings.Replace(reportFixture, `"unit":"shop"`, `"unit":"shop","hidden":1`, 1),
		strings.Replace(reportFixture, "main.go", `C:/host/private`, 1),
		strings.Replace(reportFixture, "main.go", `main\u001b.go`, 1),
		strings.Replace(reportFixture, `"producer":{`, `"producer":{"name":"other",`, 1),
	} {
		if r, err := ParseImportReport([]byte(data)); err == nil || r != nil {
			t.Errorf("unsafe evidence accepted: %.100q", data)
		}
	}
}

const goScopeFixture = `{"language":"go","goVersion":"go1.27.5","goos":"linux","goarch":"amd64","tags":["a","b"],"cgo":false,"tests":true}`
const pythonScopeFixture = `{"language":"python","interpreter":"3.14.0","platform":"linux","tests":true}`

func TestParseScope(t *testing.T) {
	exact := goScopeFixture + strings.Repeat(" ", ScopeLimit-len(goScopeFixture))
	for _, data := range []string{goScopeFixture, pythonScopeFixture, exact} {
		s, err := ParseScope([]byte(data))
		if err != nil {
			t.Fatalf("valid scope: %v", err)
		}
		if raw, err := json.Marshal(s); err != nil || string(raw) != strings.TrimSpace(data) {
			t.Fatalf("scope changed: %s %v", raw, err)
		}
	}
	for _, data := range []string{
		"", "null", "[]", "{}", goScopeFixture + "{}",
		strings.Replace(goScopeFixture, `"goos"`, `"goos":"x","goos"`, 1),
		strings.Replace(goScopeFixture, `"goos"`, `"\u0067oos":"x","goos"`, 1),
		strings.Replace(goScopeFixture, `"goos"`, `"hidden":1,"goos"`, 1),
		strings.Replace(goScopeFixture, `"goos"`, `"platform":"linux","goos"`, 1),
		strings.Replace(goScopeFixture, "go1.27.5", "", 1), strings.Replace(goScopeFixture, `"go1.27.5"`, "null", 1),
		strings.Replace(goScopeFixture, "go1.27.5", "1.27.5", 1), strings.Replace(goScopeFixture, "go1.27.5", "go1 x", 1),
		strings.Replace(goScopeFixture, `"b"`, `"a"`, 1),
		strings.Replace(goScopeFixture, `["a","b"]`, "null", 1),
		strings.Replace(goScopeFixture, "false", "null", 1),
		strings.Replace(goScopeFixture, "linux", `\u001b`, 1),
		strings.Replace(pythonScopeFixture, "python", "ruby", 1),
	} {
		if s, err := ParseScope([]byte(data)); err == nil || s != nil || err.Error() != RuleInvalidScope {
			t.Errorf("bad scope %.100q: %v", data, err)
		}
	}
	for _, data := range []string{exact + " ", strings.Replace(goScopeFixture, "linux", strings.Repeat("x", 513), 1)} {
		if s, err := ParseScope([]byte(data)); err == nil || s != nil || err.Error() != RuleResourceLimit {
			t.Errorf("scope limit: %v", err)
		}
	}
}

// partialScopes returns the scope without each of its settings in turn.
func partialScopes(t *testing.T, scope string) map[string]string {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal([]byte(scope), &fields); err != nil {
		t.Fatal(err)
	}
	partial := map[string]string{}
	for name := range fields {
		rest := maps.Clone(fields)
		delete(rest, name)
		raw, err := json.Marshal(rest)
		if err != nil {
			t.Fatal(err)
		}
		partial[name] = string(raw)
	}
	return partial
}

func scopeReport(scope string) []byte {
	return []byte(`{"version":"1","producer":{"name":"inventory","version":"1"},"unit":"shop","revision":"` + strings.Repeat("a", 40) + `","scope":` + scope + `,"coverage":{"status":"complete","gaps":[]},"imports":[]}`)
}

// A setting that CI omits must never look like a default value.
func TestExpectedScopeOmitsSetting(t *testing.T) {
	for _, scope := range []string{goScopeFixture, pythonScopeFixture} {
		for name, partial := range partialScopes(t, scope) {
			if s, err := ParseScope([]byte(partial)); err == nil || s != nil || err.Error() != RuleInvalidScope {
				t.Errorf("expected scope without %s: %v", name, err)
			}
		}
	}
}

func TestReportOmitsScopeSetting(t *testing.T) {
	older := partialScopes(t, goScopeFixture)["goVersion"] // Reports of older producers omit this setting.
	for _, scope := range []string{goScopeFixture, older, pythonScopeFixture} {
		if _, err := ParseImportReport(scopeReport(scope)); err != nil {
			t.Fatalf("complete report: %v", err)
		}
	}
	for _, scope := range []string{older, pythonScopeFixture} {
		for name, partial := range partialScopes(t, scope) {
			if r, err := ParseImportReport(scopeReport(partial)); err == nil || r != nil || err.Error() != RuleInvalidReport {
				t.Errorf("report without %s: %v", name, err)
			}
		}
	}
}
