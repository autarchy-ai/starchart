package main

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/autarchy-ai/starchart/internal/code"
)

// This test must also compile on the base revision without the other test files.
// Thus it has its own arguments and uses only a stale revision to block a unit.
func TestRegressionBlockedUnitBindingIsNotUnused(t *testing.T) {
	const dir = "testdata/system"
	for unit, revision := range map[string]string{"shop": strings.Repeat("a", 40), "stock": strings.Repeat("b", 40)} {
		t.Run(unit, func(t *testing.T) {
			args := []string{
				"system", "-model", "system.yaml", "-format", "json", "-report", "shop=consumer.json", "-report", "stock=provider.json",
				"-expect", "shop=" + strings.Repeat("a", 40), "-expect", "stock=" + strings.Repeat("b", 40),
				"-bind", `{"consumer":"shop","provider":"stock","resolution":{"kind":"go","module":"example.org/stock","version":"v1.2.0","revision":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}`,
			}
			args[slices.Index(args, unit+"="+revision)] = unit + "=" + strings.Repeat("c", 40)
			var out, errOut bytes.Buffer
			status := run(t.Context(), args, os.DirFS(dir), dir, environment{}, &out, &errOut)
			var result code.SystemResult
			if status != 1 || errOut.Len() != 0 || json.Unmarshal(out.Bytes(), &result) != nil {
				t.Fatalf("stale revision: %d %s %s", status, out.String(), errOut.String())
			}
			if len(result.Gaps) != 1 || result.Gaps[0].Rule != "revision-mismatch" || result.Gaps[0].Unit != unit {
				t.Fatalf("gaps do not name only the cause: %s", out.String())
			}
		})
	}
}
