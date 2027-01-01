package main

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"github.com/autarchy-ai/starchart/internal/code"
)

// This test must also compile on the base revision, so it uses only a stale revision to block a unit.
func TestRegressionBlockedUnitBindingIsNotUnused(t *testing.T) {
	for unit, revision := range map[string]string{"shop": strings.Repeat("a", 40), "stock": strings.Repeat("b", 40)} {
		t.Run(unit, func(t *testing.T) {
			args := append(systemArgs(), "-format", "json")
			args[slices.Index(args, unit+"="+revision)] = unit + "=" + strings.Repeat("c", 40)
			status, out, stderr := invokeSystem(t, args, systemDir(t))
			var result code.SystemResult
			if status != 1 || stderr != "" || json.Unmarshal([]byte(out), &result) != nil {
				t.Fatalf("stale revision: %d %s %s", status, out, stderr)
			}
			if len(result.Gaps) != 1 || result.Gaps[0].Rule != "revision-mismatch" || result.Gaps[0].Unit != unit {
				t.Fatalf("gaps do not name only the cause: %s", out)
			}
		})
	}
}
