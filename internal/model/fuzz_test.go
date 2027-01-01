package model

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// FuzzParse checks that Parse never panics, and that it returns exactly one
// of a model, schema findings or an error. A model then passes Validate and
// Structure without a panic.
func FuzzParse(f *testing.F) {
	v3 := strings.Replace(versionTwoYAML(), "version: 2", "version: 3", 1)
	v3 = strings.Replace(v3, "forbid_reachable:", "forbid_call_paths: [example.com/shop/internal/adapter/...]\n    forbid_reachable:", 1)
	for _, seed := range []string{validYAML, versionTwoYAML(), v3, selectorYAML(), "version: 2\n", "version: 3\n", "", "version: 1\n", "---\n---\n", "version: .inf\n", "[1, 2]\n"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		m, findings, err := Parse(data, "model.yaml")
		switch {
		case err != nil:
			if m != nil || findings != nil {
				t.Fatalf("Parse() = %v, %v with error %v, want only the error", m, findings, err)
			}
		case m == nil:
			if len(findings) == 0 {
				t.Fatal("Parse() returned no model, no findings and no error")
			}
		default:
			if len(findings) != 0 {
				t.Fatalf("Parse() returned a model with findings %v", findings)
			}
			_ = Validate(m, "model.yaml")
			_ = m.SameStructure(m)
		}
	})
}

func FuzzParseSystem(f *testing.F) {
	for _, n := range []int{ModelLimit, ModelLimit + 1} {
		f.Add([]byte(systemFixture + strings.Repeat(" ", n-len(systemFixture))))
	}
	f.Add([]byte(systemFixture))
	f.Add([]byte("version: &v '1'\nunits: *v\n"))
	f.Add([]byte("{\"version\":\"1\",\"version\":\"1\"}"))
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := ParseSystem(data)
		if err != nil && m != nil {
			t.Fatal("invalid policy returned a usable model")
		}
	})
}
func FuzzParseImportReport(f *testing.F) {
	for _, n := range []int{ReportLimit, ReportLimit + 1} {
		f.Add([]byte(reportFixture + strings.Repeat(" ", n-len(reportFixture))))
	}
	f.Add([]byte(reportFixture))
	f.Add([]byte(`{"version":"1","producer":{"name":"inventory","version":"1"},"unit":"shop","revision":"` + strings.Repeat("a", 40) + `","scope":` + pythonScopeFixture + `,"coverage":{"status":"complete","gaps":[]},"imports":[]}`))
	f.Add([]byte("{\"unit\":\"a\",\"\\u0075nit\":\"b\"}"))
	f.Fuzz(func(t *testing.T, data []byte) {
		r, err := ParseImportReport(data)
		if err != nil && r != nil {
			t.Fatal("invalid report returned usable evidence")
		}
	})
}
func FuzzParseBinding(f *testing.F) {
	for _, n := range []int{BindingLimit, BindingLimit + 1} {
		f.Add([]byte(bindingFixture + strings.Repeat(" ", n-len(bindingFixture))))
	}
	f.Add([]byte(bindingFixture))
	f.Add([]byte("{}"))
	f.Fuzz(func(t *testing.T, data []byte) {
		b, err := ParseBinding(data)
		if err != nil && b != nil {
			t.Fatal("invalid binding returned usable evidence")
		}
	})
}

// FuzzParseDecisions checks that ParseDecisions returns exactly one result, and
// that a new model keeps the text of each accepted decision.
func FuzzParseDecisions(f *testing.F) {
	for _, seed := range []string{decisionsYAML, "version: 1\n", "", "version: 2\n", "---\n---\n", "version: &v 1\npeople: *v\n", "version: 1\nsystem: {id: a, name: \"\\ta\\nb\", description: '# a'}\n"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		d, findings, err := ParseDecisions(data, "decisions.yaml")
		if results := map[bool]int{true: 1}; results[err != nil]+results[d != nil]+results[len(findings) > 0] != 1 {
			t.Fatalf("ParseDecisions() = %v, %v, %v, want one result", d, findings, err)
		}
		if d == nil || d.System == nil {
			return
		}
		document, err := NewDocument("example.com/m", *d.System)
		if err == nil {
			document, err = Extend(document, d)
		}
		if err != nil {
			t.Fatalf("write accepted decisions: %v", err)
		}
		var m Model
		if err := DecodeYAML(document, &m); err != nil || m.System != *d.System || !slices.Equal(m.People, d.People) || !slices.Equal(m.Relationships, d.Relationships) {
			t.Fatalf("model = %+v, %v, want the decisions %+v", m, err, d)
		}
	})
}

func FuzzParseScope(f *testing.F) {
	for _, n := range []int{ScopeLimit, ScopeLimit + 1} {
		f.Add([]byte(goScopeFixture + strings.Repeat(" ", n-len(goScopeFixture))))
	}
	f.Add([]byte(goScopeFixture))
	f.Add([]byte(pythonScopeFixture))
	f.Add([]byte("null"))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := ParseScope(data)
		if (err == nil) != (s != nil) {
			t.Fatal("ParseScope() must return either a scope or an error")
		}
	})
}

func FuzzParseContract(f *testing.F) {
	for _, seed := range []string{contractFixture, contractJSON, "openapi: 3.1.0\n", "openapi: &a 3.0.3\npaths: *a\n", "", "---\n---\n", "[1, 2]\n"} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		c, err := ParseContract(ctx, data)
		if (err == nil) == (c == nil) {
			t.Fatalf("ParseContract() = %v, %v, want one result", c, err)
		}
		var input *InputError
		if err != nil && !errors.As(err, &input) {
			t.Fatalf("raw error: %v", err)
		}
	})
}
