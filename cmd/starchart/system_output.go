package main

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/model"
)

const noneLine = "none\n"

func systemOutput(ctx context.Context, w io.Writer, format string, result code.SystemResult) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var data []byte
	if format == "json" {
		var err error
		data, err = json.Marshal(result, json.Deterministic(true))
		if err != nil {
			return err
		}
		data = append(data, '\n')
	} else {
		data = systemText(result)
	}
	n, err := w.Write(data)
	if err != nil {
		return err
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	return ctx.Err()
}
func systemText(r code.SystemResult) []byte {
	var b bytes.Buffer
	b.Write(scopeText(r.Reports))
	b.WriteString("Observed imports\n")
	if len(r.Imports) == 0 {
		b.WriteString(noneLine)
	}
	for _, im := range r.Imports {
		fmt.Fprintf(&b, "%s@%s -> %s@%s %s:%d:%d %s %s\n", im.Consumer, im.ConsumerRevision, im.Provider, im.ProviderRevision, im.Site.Path, im.Site.Line, im.Site.Column, im.Target, im.Decision)
	}
	b.WriteString("Declared services\n")
	if len(r.Services) == 0 {
		b.WriteString(noneLine)
	}
	for _, s := range r.Services {
		fmt.Fprintf(&b, "%s -> %s/%s %s\n", s.Consumer, s.Provider, s.Interface, s.Service)
	}
	b.WriteString("Findings\n")
	if len(r.Findings) == 0 {
		b.WriteString(noneLine)
	}
	for _, f := range r.Findings {
		fmt.Fprintf(&b, "%s %s:%d:%d: %s\nfix: %s\n", f.Rule, f.Observation.Site.Path, f.Observation.Site.Line, f.Observation.Site.Column, f.Message, f.Fix)
	}
	b.WriteString("Coverage gaps\n")
	if len(r.Gaps) == 0 {
		b.WriteString(noneLine)
	}
	for _, g := range r.Gaps {
		fmt.Fprintf(&b, "%s %s", g.Rule, g.Unit)
		if g.Provider != "" {
			fmt.Fprintf(&b, " -> %s", g.Provider)
		}
		if g.Site != nil {
			fmt.Fprintf(&b, " %s:%d:%d", g.Site.Path, g.Site.Line, g.Site.Column)
		}
		fmt.Fprintf(&b, ": %s\n", g.Message)
		if g.ExpectedScope != nil && g.ActualScope != nil {
			fmt.Fprintf(&b, "expected: %s\nactual: %s\n", scopeJSON(*g.ExpectedScope), scopeJSON(*g.ActualScope))
		}
		fmt.Fprintf(&b, "fix: %s\n", g.Fix)
	}
	return b.Bytes()
}

// scopeText shows the scopes only for a run that requests their check.
func scopeText(reports []code.ReportInfo) []byte {
	var b bytes.Buffer
	for _, r := range reports {
		if r.ExpectedScope == nil {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("Build scopes\n")
		}
		fmt.Fprintf(&b, "%s expected %s actual %s\n", r.Unit, scopeJSON(*r.ExpectedScope), scopeJSON(r.Scope))
	}
	return b.Bytes()
}

// scopeJSON uses the input form, so CI can copy a scope into an argument.
func scopeJSON(scope model.BuildScope) []byte {
	data, _ := json.Marshal(scope, json.Deterministic(true))
	return data
}
