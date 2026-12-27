package schema

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

// TestRegressionVisibleText proves that version 2 rejects required text that
// is only white space, and that the released version 1 does not change.
func TestRegressionVisibleText(t *testing.T) {
	for _, tc := range []struct {
		text    string
		visible bool
	}{
		{"Return an error.", true},
		{"\n  Return an error.\n\n  Do not panic.\n", true},
		{"é", true},
		{"", false},
		{"   ", false},
		{"\t\n\v\f\r", false},
		{"\u0085\u00a0\u1680\u2003\u2028\u2029\u202f\u205f\u3000", false},
	} {
		for _, version := range []int{1, 2} {
			doc, rule := versionTwoDocument()
			if version == 1 {
				doc = validDocument()
				rule = doc["rules"].([]any)[0].(map[string]any)
			}
			rule["fix"] = tc.text
			doc["layers"].([]any)[0].(map[string]any)["external"] = []any{map[string]any{"path": "example.com/money", "reason": tc.text}}
			violations, err := Validate(doc)
			if err != nil {
				t.Fatal(err)
			}
			var got, want []string
			for _, v := range violations {
				got = append(got, v.Location)
			}
			// The released version 1 rejects only empty text.
			if !tc.visible && (version == 2 || tc.text == "") {
				want = []string{"/layers/0/external/0/reason", "/rules/0/fix"}
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("violations of version %d with text %q (-want +got):\n%s", version, tc.text, diff)
			}
		}
	}
}
