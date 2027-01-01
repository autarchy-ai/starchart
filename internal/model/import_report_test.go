package model

import (
	"encoding/json/v2"
	"maps"
	"strings"
	"testing"
)

const reportFixture = `{"version":"2","producer":{"name":"inventory","version":"0.1.0"},"unit":"shop","root":"example.org/shop","revision":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","scope":{"language":"go","goos":"linux","goarch":"amd64","tags":[],"cgo":false,"tests":true},"coverage":{"status":"complete","gaps":[]},"imports":[{"source":"example.org/shop","target":"example.org/stock/api","site":{"path":"main.go","line":8,"column":2},"resolution":{"kind":"go","module":"example.org/stock","version":"v1.2.0","revision":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}]}`
const bindingFixture = `{"consumer":"shop","provider":"stock","resolution":{"kind":"go","module":"example.org/stock","version":"v1.2.0","revision":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}`

func TestParseImportReport(t *testing.T) {
	r, err := ParseImportReport([]byte(reportFixture))
	if err != nil || r == nil {
		t.Fatalf("valid report: %v", err)
	}
	for _, data := range []string{
		strings.Replace(reportFixture, `"version":"2"`, `"version":"3"`, 1),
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

func TestParseImportReportRoot(t *testing.T) {
	const root = `"root":"example.org/shop",`
	older := strings.Replace(strings.Replace(reportFixture, root, "", 1), `"version":"2"`, `"version":"1"`, 1)
	for want, data := range map[string]string{"example.org/shop": reportFixture, "": older} {
		r, err := ParseImportReport([]byte(data))
		if err != nil || r.Root != want {
			t.Fatalf("report with root %q: %+v, %v", want, r, err)
		}
		if raw, err := json.Marshal(r); err != nil || strings.Contains(string(raw), `"root"`) != (want != "") {
			t.Errorf("encoded root: %s, %v", raw, err)
		}
	}
	for name, tc := range map[string]struct{ data, rule string }{
		"version 1 with a root":    {strings.Replace(reportFixture, `"version":"2"`, `"version":"1"`, 1), RuleInvalidReport},
		"version 2 without a root": {strings.Replace(reportFixture, root, "", 1), RuleInvalidReport},
		"version 3":                {strings.Replace(reportFixture, `"version":"2"`, `"version":"3"`, 1), RuleUnsupportedVersion},
		"number version":           {strings.Replace(reportFixture, `"version":"2"`, `"version":2`, 1), RuleUnsupportedVersion},
		"object version":           {strings.Replace(reportFixture, `"version":"2"`, `"version":{}`, 1), RuleUnsupportedVersion},
		"empty":                    {strings.Replace(reportFixture, root, `"root":"",`, 1), RuleInvalidReport},
		"null":                     {strings.Replace(reportFixture, root, `"root":null,`, 1), RuleInvalidReport},
		"absolute path":            {strings.Replace(reportFixture, root, `"root":"/host/shop",`, 1), RuleInvalidReport},
		"parent path":              {strings.Replace(reportFixture, root, `"root":"../shop",`, 1), RuleInvalidReport},
		"control character":        {strings.Replace(reportFixture, root, `"root":"example.org/\u001b",`, 1), RuleInvalidReport},
		"long name":                {strings.Replace(reportFixture, root, `"root":"`+strings.Repeat("a", 513)+`",`, 1), RuleResourceLimit},
	} {
		if r, err := ParseImportReport([]byte(tc.data)); r != nil || err == nil || err.Error() != tc.rule {
			t.Errorf("%s: %+v, %v", name, r, err)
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
	return []byte(`{"version":"2","producer":{"name":"inventory","version":"1"},"unit":"shop","root":"shop","revision":"` + strings.Repeat("a", 40) + `","scope":` + scope + `,"coverage":{"status":"complete","gaps":[]},"imports":[]}`)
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
