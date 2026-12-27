package schema

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

// TestRegressionVisibleText proves that version 2 rejects required text that
// is only white space, and that the released version 1 does not change.
func TestRegressionVisibleText(t *testing.T) {
	rejected := []string{"/layers/0/external/0/reason", "/rules/0/fix"}
	for _, tc := range []struct {
		text     string
		one, two []string
	}{
		{"Return an error.", nil, nil},
		{"\n  Return an error.\n\n  Do not panic.\n", nil, nil},
		{"é", nil, nil},
		{"", rejected, rejected},
		{"   ", nil, rejected},
		{"\t\n\v\f\r", nil, rejected},
		{"\u0085\u00a0\u1680\u2003\u2028\u2029\u202f\u205f\u3000", nil, rejected},
	} {
		for version, want := range map[int][]string{1: tc.one, 2: tc.two} {
			if diff := cmp.Diff(want, textViolations(t, version, tc.text)); diff != "" {
				t.Errorf("violations of version %d with text %q (-want +got):\n%s", version, tc.text, diff)
			}
		}
	}
}

// textViolations returns the locations of the violations in a model that has
// text as the fix of a rule and as the reason of an external dependency.
func textViolations(t *testing.T, version int, text string) []string {
	t.Helper()
	doc := map[string]any{
		"version":          version,
		"module":           "example.com/shop",
		"system":           map[string]any{"id": "shop", "name": "Shop", "description": "Sells things."},
		"people":           []any{},
		"external_systems": []any{},
		"relationships":    []any{},
		"containers": []any{
			map[string]any{"id": "server", "name": "Server", "technology": "Go", "description": "Serves the shop."},
		},
		"layers": []any{map[string]any{
			"id": "core", "directory": "internal/core", "description": "Rules.", "uses": []any{},
			"external": []any{map[string]any{"path": "example.com/money", "reason": text}},
		}},
		"components":   []any{},
		"test_modules": []any{},
		"rules": []any{map[string]any{
			"id": "no-panic", "description": "No panics.", "forbid_symbols": []any{"panic"}, "fix": text,
			"scope": map[string]any{"layers": []any{"core"}, "test_files": false},
		}},
	}
	violations, err := Validate(doc)
	if err != nil {
		t.Fatal(err)
	}
	var locations []string
	for _, v := range violations {
		locations = append(locations, v.Location)
	}
	return locations
}
