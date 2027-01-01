package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/model"
)

const (
	inputErrorRule     = "input-error"
	duplicateInputRule = "duplicate-input"
	systemUsage        = "usage: starchart system -model FILE [-format text|json] [-report UNIT=FILE]... [-expect UNIT=REV]... [-expect-scope UNIT=JSON]... [-bind JSON]... [-contract REFERENCE=FILE]..."
	// contractTime limits the work for all contracts together, because the size
	// of a document does not limit the time to resolve its references.
	contractTime = 10 * time.Second
)

const systemHelp = `usage: starchart system -model FILE [-format text|json]
  [-report UNIT=FILE]... [-expect UNIT=REV]... [-expect-scope UNIT=JSON]... [-bind JSON]...
  [-contract REFERENCE=FILE]...
-model FILE: version 1 or 2 system model (required)
-format text|json: output format (default text)
-report UNIT=FILE: local import report for each unit, version 2
  The root in the report must equal the root of the unit in the model.
  The root does not prove the source revision.
-expect UNIT=REV: independent expected checkout revision for each unit
-expect-scope UNIT=JSON: independent expected build scope for each unit
  The value is the scope object of an import report, with all settings.
  If one unit has a value, each unit must have one.
-bind JSON: independent exact dependency selection and provider revision
-contract REFERENCE=FILE: local OpenAPI 3.0 or 3.1 document for each service
  interface with operations
-h, -help: show help
Only regular files below the working directory are read. Paths use forward slashes.
Symlinks and parent paths are rejected. Embedded paths and references are data.
A contract must be one file. References to other documents are rejected.
Operations are declarations, not evidence of source use or traffic.
Exit 0: complete evidence with no denials. Exit 1: denial, gap or failure.
Exit 2: help or usage error. Results use stdout; operational errors use stderr.
`

type systemOptions struct {
	model, format                                  string
	reports, expected, scopes, bindings, contracts []string
}

func parseSystem(args []string) (systemOptions, bool) {
	opts := systemOptions{format: "text"}
	flags := flag.NewFlagSet("system", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	singleton := func(dst *string) func(string) error {
		seen := false
		return func(v string) error {
			if seen {
				return errors.New("repeated flag")
			}
			seen = true
			*dst = v
			return nil
		}
	}
	flags.Func("model", "model", singleton(&opts.model))
	flags.Func("format", "format", singleton(&opts.format))
	for name, dst := range map[string]*[]string{"report": &opts.reports, "expect": &opts.expected, "expect-scope": &opts.scopes, "bind": &opts.bindings, "contract": &opts.contracts} {
		flags.Func(name, name, func(v string) error { *dst = append(*dst, v); return nil })
	}
	err := flags.Parse(args)
	return opts, err == nil && flags.NArg() == 0 && opts.model != "" && (opts.format == "text" || opts.format == "json")
}
func runSystem(ctx context.Context, args []string, dir string, stdout, stderr io.Writer) int {
	opts, ok := parseSystem(args)
	if !ok {
		_, _ = io.WriteString(stderr, systemHelp)
		return 2
	}
	result := code.NewSystemResult()
	root, err := os.OpenRoot(dir)
	if err != nil {
		result.AddGap(inputErrorRule, "")
	} else {
		defer func() { _ = root.Close() }()
		result = readSystem(ctx, opts, &systemReader{root: root})
	}
	result.Normalize()
	if err := systemOutput(ctx, stdout, opts.format, result); err != nil {
		_, _ = fmt.Fprintln(stderr, "starchart: cannot write a complete system result")
		return 1
	}
	if !result.OK() {
		return 1
	}
	return 0
}
func inputRule(err error, fallback string) string {
	if invalid, ok := errors.AsType[*model.InputError](err); ok {
		return invalid.Rule
	}
	if err != nil && err.Error() == model.RuleResourceLimit {
		return model.RuleResourceLimit
	}
	return fallback
}
func readSystem(ctx context.Context, opts systemOptions, reader *systemReader) code.SystemResult {
	result := code.NewSystemResult()
	data, err := reader.read(ctx, opts.model, model.ModelLimit)
	if err != nil {
		result.AddGap(inputRule(err, inputErrorRule), "")
		return result
	}
	policy, err := model.ParseSystem(data)
	if err != nil {
		result.AddGap(inputRule(err, model.RuleInvalidModel), "")
		return result
	}
	units := map[string]bool{}
	for _, u := range policy.Units {
		units[u.ID] = true
	}
	expected := systemExpectations(opts.expected, units, &result)
	files := map[string]bool{opts.model: true}
	reports := systemReports(ctx, opts.reports, reader, units, files, &result)
	scopes := systemScopes(opts.scopes, units, reader, &result)
	bindings := systemBindings(opts.bindings, reader, &result)
	contracts := systemContracts(ctx, contractTime, opts.contracts, policy, reader, files, &result)
	return code.CheckSystem(ctx, policy, reports, code.Expected{Revisions: expected, Scopes: scopes}, bindings, contracts, result.Gaps...)
}

func systemExpectations(args []string, units map[string]bool, result *code.SystemResult) map[string]string {
	expected := map[string]string{}
	for _, arg := range args {
		id, rev, ok := strings.Cut(arg, "=")
		if !ok || !model.ValidUnitID(id) || !model.ValidRevision(rev) {
			result.AddGap(inputErrorRule, "")
			continue
		}
		if !units[id] {
			result.AddGap("unknown-unit", "")
			continue
		}
		if _, ok := expected[id]; ok {
			result.AddGap(duplicateInputRule, id)
			continue
		}
		expected[id] = rev
	}
	return expected
}
func systemReports(ctx context.Context, args []string, reader *systemReader, units, files map[string]bool, result *code.SystemResult) []model.ImportReport {
	reports := []model.ImportReport{}
	seen := map[string]bool{}
	for _, arg := range args {
		id, name, ok := unitArgument(arg, units, result)
		if !ok {
			continue
		}
		if seen[id] || files[name] {
			result.AddGap(duplicateInputRule, id)
			continue
		}
		seen[id] = true
		files[name] = true
		report := systemReport(ctx, reader, id, name, result)
		if report != nil {
			reports = append(reports, *report)
		}
	}
	return reports
}

// unitArgument splits UNIT=VALUE and accepts only a declared unit.
func unitArgument(arg string, units map[string]bool, result *code.SystemResult) (id, value string, ok bool) {
	id, value, ok = strings.Cut(arg, "=")
	if !ok || !model.ValidUnitID(id) {
		result.AddGap(inputErrorRule, "")
		return "", "", false
	}
	if !units[id] {
		result.AddGap("unknown-unit", "")
		return "", "", false
	}
	return id, value, true
}

// systemScopes returns nil if the run requests no check of the build scopes.
// A nil entry marks a unit with a rejected value.
func systemScopes(args []string, units map[string]bool, reader *systemReader, result *code.SystemResult) map[string]*model.BuildScope {
	if len(args) == 0 {
		return nil
	}
	scopes := map[string]*model.BuildScope{}
	for _, arg := range args {
		id, value, ok := unitArgument(arg, units, result)
		if !ok {
			continue
		}
		if _, ok := scopes[id]; ok {
			result.AddGap(duplicateInputRule, id)
			continue
		}
		scopes[id] = nil
		reader.total += len(value)
		if reader.total > model.AggregateLimit {
			result.AddGap(model.RuleResourceLimit, id)
			continue
		}
		scope, err := model.ParseScope([]byte(value))
		if err != nil {
			result.AddGap(inputRule(err, model.RuleInvalidScope), id)
			continue
		}
		scopes[id] = scope
	}
	return scopes
}
func systemReport(ctx context.Context, reader *systemReader, id, name string, result *code.SystemResult) *model.ImportReport {
	data, err := reader.read(ctx, name, model.ReportLimit)
	if err != nil {
		result.AddGap(inputRule(err, inputErrorRule), id)
		return nil
	}
	report, err := model.ParseImportReport(data)
	if err != nil {
		result.AddGap(inputRule(err, model.RuleInvalidReport), id)
		return nil
	}
	if report.Unit != id {
		result.AddGap(model.RuleInvalidReport, id)
		return nil
	}
	return report
}

// systemContracts reads the contract of each interface with operations. An
// invalid contract gives a nil value and a gap.
func systemContracts(ctx context.Context, limit time.Duration, args []string, policy *model.System, reader *systemReader, files map[string]bool, result *code.SystemResult) map[string]*model.Contract {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	providers := map[string]string{}
	for _, in := range policy.Interfaces {
		if len(in.Operations) > 0 {
			providers[in.Service] = in.Owner
		}
	}
	contracts := map[string]*model.Contract{}
	for _, arg := range args {
		reference, name, ok := strings.Cut(arg, "=")
		if !ok {
			result.AddGap(inputErrorRule, "")
			continue
		}
		provider, known := providers[reference]
		if !known {
			result.AddContractGap("unknown-contract", "", "")
			continue
		}
		if _, repeated := contracts[reference]; repeated || files[name] {
			contracts[reference] = nil
			result.AddContractGap(duplicateInputRule, provider, reference)
			continue
		}
		files[name] = true
		contract, err := systemContract(ctx, reader, name)
		if err != nil {
			result.AddContractGap(inputRule(err, inputErrorRule), provider, reference)
		}
		contracts[reference] = contract
	}
	return contracts
}
func systemContract(ctx context.Context, reader *systemReader, name string) (*model.Contract, error) {
	data, err := reader.read(ctx, name, model.ContractLimit)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, errors.New(model.RuleResourceLimit)
	}
	if err != nil {
		return nil, err
	}
	return model.ParseContract(ctx, data)
}
func systemBindings(args []string, reader *systemReader, result *code.SystemResult) []model.Binding {
	bindings := []model.Binding{}
	for _, raw := range args {
		reader.total += len(raw)
		if reader.total > model.AggregateLimit {
			result.AddGap(model.RuleResourceLimit, "")
			return bindings
		}
		binding, err := model.ParseBinding([]byte(raw))
		if err != nil {
			result.AddGap(inputRule(err, model.RuleInvalidBinding), "")
			continue
		}
		bindings = append(bindings, *binding)
	}
	return bindings
}
