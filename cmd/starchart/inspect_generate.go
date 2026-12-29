package main

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

// errDecisions hides the content of a decisions file that is not one YAML document.
var errDecisions = errors.New("cannot parse decisions")

// runInspectGenerate writes the open choices to stderr and then the model to
// stdout. Thus a failure gives no model.
func runInspectGenerate(ctx context.Context, opts inspectOptions, dir string, stdout, stderr io.Writer) int {
	g, findings, err := generateModel(ctx, opts, dir)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return inspectFailure(stderr, inspectionDiagnostic(err))
	}
	if len(findings) > 0 {
		writeFindings(stderr, findings)
		return 1
	}
	var list bytes.Buffer
	if err := renderGeneration(&list, g); err != nil {
		return inspectFailure(stderr, "cannot write report")
	}
	if err := writeComplete(stderr, list.Bytes()); err != nil {
		return 1
	}
	if err := writeComplete(stdout, g.Document); err != nil {
		return inspectFailure(stderr, "cannot write report")
	}
	return 0
}

func generateModel(ctx context.Context, opts inspectOptions, dir string) (code.Generation, []finding.Finding, error) {
	inputs := []inspectInput{{"decisions", opts.generate, model.ModelLimit}}
	if opts.model != "" {
		inputs = append(inputs, inspectInput{"model", opts.model, model.ModelLimit})
	}
	contents, err := readInspectInputs(ctx, dir, inputs...)
	if err != nil {
		return code.Generation{}, nil, err
	}
	in := code.GenerateInput{Location: opts.generate}
	var findings []finding.Finding
	if in.Decisions, findings, err = model.ParseDecisions(contents[0], opts.generate); err != nil {
		return code.Generation{}, nil, errDecisions
	}
	if len(findings) > 0 {
		return code.Generation{}, findings, nil
	}
	if opts.model != "" {
		in.Document = contents[1]
		if in.Model, findings, err = model.Parse(in.Document, opts.model); err != nil || len(findings) > 0 || len(model.Validate(in.Model, opts.model)) > 0 {
			return code.Generation{}, nil, errInspectModel
		}
	}
	return code.InspectGenerate(ctx, dir, in)
}

func renderGeneration(w io.Writer, g code.Generation) error {
	if err := renderSemanticHeader(w, "generate", "1", g.Scope, g.Gaps); err != nil {
		return err
	}
	for _, p := range g.Proposals {
		if err := inspectionLine(w, "proposal %s %s %s\n", p.Field, p.ID, p.Value); err != nil {
			return err
		}
		for _, site := range p.Imports {
			format := "  import %s at %s:%s\n"
			if site.Test {
				format = "  test import %s at %s:%s\n"
			}
			if err := inspectionLine(w, format, site.Path, site.File, site.Line); err != nil {
				return err
			}
		}
	}
	for _, f := range g.Unresolved {
		if err := inspectionLine(w, "unresolved %s %s %s %s\n", f.Location, f.Rule, f.Message, f.Fix); err != nil {
			return err
		}
	}
	return nil
}
