package main

import (
	"context"
	"encoding/json"
	"io"
	"strings"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/model"
)

func parseMoveSelection(value string) (code.MoveSelection, error) {
	parts := strings.Split(value, ":")
	if len(parts) != 3 {
		return code.MoveSelection{}, errInspectArguments
	}
	kind, pkgPath, owner := parts[0], parts[1], parts[2]
	if (kind != "package" && kind != "group") || !code.InspectionSelectorPath(pkgPath) || !model.ValidUnitID(owner) {
		return code.MoveSelection{}, errInspectArguments
	}
	return code.MoveSelection{Kind: kind, Path: pkgPath, Owner: owner}, nil
}

// runSelectMove reads, validates, evaluates, and edits the same model bytes under ModelLimit.
func runSelectMove(ctx context.Context, opts inspectOptions, dir string, stdout, stderr io.Writer) int {
	contents, err := readInspectInputs(ctx, dir, inspectInput{"model", defaultModel, model.ModelLimit})
	if err != nil {
		return inspectFailure(stderr, inspectionDiagnostic(err))
	}
	doc := contents[0]
	m, findings, err := model.Parse(doc, defaultModel)
	if err != nil {
		return inspectFailure(stderr, "cannot parse "+defaultModel)
	}
	if m != nil {
		findings = append(findings, model.Validate(m, defaultModel)...)
	}
	if len(findings) > 0 {
		writeFindings(stderr, findings)
		return 1
	}
	out, err := code.SelectMove(ctx, dir, m, doc, opts.propose, opts.selectMove)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return inspectFailure(stderr, inspectionDiagnostic(err))
	}
	if err := writeComplete(stdout, out); err != nil {
		return inspectFailure(stderr, "cannot write report")
	}
	return 0
}

func renderMoves(w io.Writer, r code.ComponentMoves, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	if err := renderComparisonHeader(w, r.Query, r.Version, r.Scope, r.Gaps, r.TestSupport); err != nil {
		return err
	}
	if err := inspectionLine(w, "component %s\nunevaluated %s\nuseful %s\n", r.Component, r.Unevaluated, r.Useful); err != nil {
		return err
	}
	for _, mv := range r.Moves {
		if err := renderMove(w, mv); err != nil {
			return err
		}
	}
	for _, rej := range r.Rejected {
		if err := renderRejectedMove(w, rej); err != nil {
			return err
		}
	}
	return nil
}

func renderMove(w io.Writer, mv code.ComponentMove) error {
	if err := inspectionLine(w, "move %s useful=%s\n", mv.ID, mv.Useful); err != nil {
		return err
	}
	comparison := code.ComponentComparison{
		Packages:   code.PackageChanges{Reassigned: mv.Packages},
		Edges:      mv.Edges,
		Cycles:     mv.Cycles,
		Components: mv.Components,
	}
	if err := renderComparisonChanges(w, comparison); err != nil {
		return err
	}
	if err := renderFindingChanges(w, mv.Findings); err != nil {
		return err
	}
	return renderGrants(w, mv.Grants)
}

func renderRejectedMove(w io.Writer, rej code.RejectedMove) error {
	if err := inspectionLine(w, "rejected %s reason=%s fromLayer=%s toLayer=%s\n", rej.ID, rej.Reason, rej.FromLayer, rej.ToLayer); err != nil {
		return err
	}
	return renderGrants(w, rej.Grants)
}

func renderGrants(w io.Writer, grants []code.Proposal) error {
	for _, g := range grants {
		if err := inspectionLine(w, "grant %s %s %s\n", g.Field, g.ID, g.Value); err != nil {
			return err
		}
		for _, site := range g.Imports {
			if err := inspectionLine(w, "  import %s at %s:%s test=%s\n", site.Path, site.File, site.Line, site.Test); err != nil {
				return err
			}
		}
	}
	return nil
}
