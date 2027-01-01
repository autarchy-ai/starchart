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
	writeOperations(&b, r.Operations)
	b.WriteString("Declared services\n")
	if len(r.Services) == 0 {
		b.WriteString(noneLine)
	}
	for _, s := range r.Services {
		fmt.Fprintf(&b, "%s -> %s/%s %s\n", s.Consumer, s.Provider, s.Interface, s.Service)
	}
	writeRequirements(&b, r.Requirements)
	writeDenials(&b, r.Findings)
	writeGaps(&b, r.Gaps)
	return b.Bytes()
}

func writeGaps(b *bytes.Buffer, gaps []code.Gap) {
	b.WriteString("Coverage gaps\n")
	if len(gaps) == 0 {
		b.WriteString(noneLine)
	}
	for _, g := range gaps {
		if g.Contract != "" && g.Unit == "" {
			fmt.Fprintf(b, "%s %s %s: %s\nfix: %s\n", g.Rule, g.Provider, g.Contract, g.Message, g.Fix)
			continue
		}
		fmt.Fprintf(b, "%s %s", g.Rule, g.Unit)
		if g.Provider != "" {
			fmt.Fprintf(b, " -> %s", g.Provider)
		}
		if g.Site != nil {
			fmt.Fprintf(b, " %s:%d:%d", g.Site.Path, g.Site.Line, g.Site.Column)
		}
		if g.Contract != "" {
			fmt.Fprintf(b, " %s", g.Contract)
		}
		fmt.Fprintf(b, ": %s\n", g.Message)
		if g.ExpectedScope != nil && g.ActualScope != nil {
			fmt.Fprintf(b, "expected: %s\nactual: %s\n", scopeJSON(*g.ExpectedScope), scopeJSON(*g.ActualScope))
		}
		fmt.Fprintf(b, "fix: %s\n", g.Fix)
	}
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

func writeDenials(b *bytes.Buffer, findings []code.Denial) {
	b.WriteString("Findings\n")
	if len(findings) == 0 {
		b.WriteString(noneLine)
	}
	for _, f := range findings {
		if q := f.Requirement; q != nil {
			fmt.Fprintf(b, "%s %s -> %s %s@%s %s: %s\nfix: %s\n", f.Rule, q.Consumer, q.Provider, q.Contract, q.ContractRevision, q.Operation, f.Message, f.Fix)
			continue
		}
		if o := f.Operation; o != nil {
			fmt.Fprintf(b, "%s %s -> %s %s:%d:%d %s@%s %s: %s\nfix: %s\n", f.Rule, o.Consumer, o.Provider, o.Site.Path, o.Site.Line, o.Site.Column, o.Contract, o.ContractRevision, o.Operation, f.Message, f.Fix)
			continue
		}
		fmt.Fprintf(b, "%s %s:%d:%d: %s\nfix: %s\n", f.Rule, f.Observation.Site.Path, f.Observation.Site.Line, f.Observation.Site.Column, f.Message, f.Fix)
	}
}

// writeOperations adds no section when no parsed report has version 2.
func writeOperations(b *bytes.Buffer, operations []code.Operation) {
	if operations == nil {
		return
	}
	b.WriteString("Observed operations\n")
	if len(operations) == 0 {
		b.WriteString(noneLine)
	}
	for _, o := range operations {
		fmt.Fprintf(b, "%s@%s -> %s@%s %s %s@%s %s %s:%d:%d %s\n", o.Consumer, o.ConsumerRevision, o.Provider, o.ProviderRevision, o.Interface, o.Contract, o.ContractRevision, o.Operation, o.Site.Path, o.Site.Line, o.Site.Column, o.Decision)
	}
}

// writeRequirements adds no section to the result of a version 1 model.
func writeRequirements(b *bytes.Buffer, requirements []code.Requirement) {
	if requirements == nil {
		return
	}
	b.WriteString("Declared requirements\n")
	if len(requirements) == 0 {
		b.WriteString(noneLine)
	}
	for _, q := range requirements {
		fmt.Fprintf(b, "%s@%s -> %s@%s %s %s@%s %s %s\n", q.Consumer, q.ConsumerRevision, q.Provider, q.ProviderRevision, q.Interface, q.Contract, q.ContractRevision, q.Operation, q.Decision)
	}
}
