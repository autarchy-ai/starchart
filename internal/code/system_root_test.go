package code

import (
	"slices"
	"strings"
	"testing"

	"github.com/autarchy-ai/starchart/internal/model"
)

func TestSystemSourceRoot(t *testing.T) {
	const missing, mismatch = "Create the report again with a producer that writes import report version 2.", "Create the report from the source root that the system model declares for the unit."
	for _, tc := range []struct {
		name   string
		change func([]model.ImportReport, map[string]string)
		want   []string
		fix    string
	}{
		{"version 1", func(r []model.ImportReport, _ map[string]string) { r[1].Version, r[1].Root = "1", "" }, []string{"missing-root stock"}, missing},
		{"nested module without imports", func(r []model.ImportReport, _ map[string]string) { r[1].Root = "example.org/stock/nested" }, []string{"root-mismatch stock"}, mismatch},
		{"parent module", func(r []model.ImportReport, _ map[string]string) { r[1].Root = "example.org" }, []string{"root-mismatch stock"}, mismatch},
		{"other module with its imports", func(r []model.ImportReport, _ map[string]string) {
			r[0].Root, r[0].Imports[0].Source = "example.org/other", "example.org/other"
		}, []string{"root-mismatch shop"}, mismatch},
		{"correct root with other sources", func(r []model.ImportReport, _ map[string]string) { r[0].Imports[0].Source = "example.org/other" }, []string{"invalid-report shop"}, "Supply valid, complete inputs."},
		{"correct root at a stale revision", func(_ []model.ImportReport, e map[string]string) { e["stock"] = strings.Repeat("c", 40) }, []string{"revision-mismatch stock"}, "Regenerate the report at the expected checkout revision."},
		{"other language", func(r []model.ImportReport, _ map[string]string) { r[1].Root, r[1].Scope = "stock", pythonScope() }, []string{"invalid-report stock"}, "Supply valid, complete inputs."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r, e, b := systemInputs()
			tc.change(r, e)
			got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, nil)
			if !slices.Equal(gapRules(got), tc.want) || got.Gaps[0].Fix != tc.fix {
				t.Fatalf("gaps: %+v", got.Gaps)
			}
			if len(got.Imports) != 0 || len(got.Findings) != 0 || len(got.Reports) != 1 {
				t.Fatalf("a blocked unit supports a decision: %+v", got)
			}
		})
	}
}
