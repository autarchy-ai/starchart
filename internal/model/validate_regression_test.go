package model

import (
	"slices"
	"strings"
	"testing"
)

// TestRegressionVersionTwoGoValues checks that the version 2 schema accepts
// each Go path and symbol that the Go rules accept, and that the two checks
// together reject the other values.
func TestRegressionVersionTwoGoValues(t *testing.T) {
	const (
		modulePath    = "module"
		testModule    = "test module"
		externalPath  = "external path"
		importPattern = "import pattern"
		symbol        = "symbol"
	)
	base := strings.ReplaceAll(versionTwoYAML(), "example.com/shop", "example.com")
	// Each entry has the text of the valid model and its replacement.
	replacements := map[string][2]string{
		modulePath:    {"module: example.com\n", "module: VALUE\n"},
		testModule:    {"[github.com/google/go-cmp]", "[VALUE]"},
		externalPath:  {"path: example.com/money/...", "path: VALUE"},
		importPattern: {"forbid_imports: [os/exec]", "forbid_imports: [VALUE]"},
		symbol:        {"[os.StartProcess, panic]", "[VALUE]"},
	}
	for _, tc := range []struct {
		field string
		value string
		valid bool
	}{
		{modulePath, "example.com", true},
		{modulePath, "example", false},
		{modulePath, "Example.com", false},
		{modulePath, "example.com/", false},
		{modulePath, "example.com/v1", false},
		{testModule, "example.org", true},
		{testModule, "example.org/~user/lib", true},
		{testModule, "example.org/a+b", false},
		{externalPath, "example.org", true},
		{externalPath, "example.org/c++/...", true},
		{externalPath, "example.org/a b", false},
		{importPattern, "example.org/...", true},
		{importPattern, "example.org/c++/...", true},
		{importPattern, "_vendor/lib", true},
		{importPattern, "example.org/é", false},
		{importPattern, "...", false},
		{symbol, "panic", true},
		{symbol, "example.org.Run", true},
		{symbol, "example.org/c++.Run", true},
		{symbol, "example.org/lib.Écrire", true},
		{symbol, "example.org/lib.Ω٣", true},
		{symbol, "example.org/lib.écrire", false},
		{symbol, "example.org/lib.É-crire", false},
		{symbol, "example.org/lib.", false},
		{symbol, "écrire", false},
	} {
		t.Run(tc.field+" "+tc.value, func(t *testing.T) {
			replacement := replacements[tc.field]
			if strings.Count(base, replacement[0]) != 1 {
				t.Fatalf("the model does not contain %q once", replacement[0])
			}
			value := strings.Replace(replacement[1], "VALUE", `"`+tc.value+`"`, 1)
			data := strings.Replace(base, replacement[0], value, 1)
			m, findings, err := Parse([]byte(data), "model.yaml")
			if err != nil {
				t.Fatal(err)
			}
			if m != nil {
				findings = slices.Concat(findings, Validate(m, "model.yaml"))
			}
			if (len(findings) == 0) != tc.valid {
				t.Errorf("findings = %v, want valid = %t", findings, tc.valid)
			}
		})
	}
}
