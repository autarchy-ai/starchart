package main

import (
	"encoding/json"
	"io"

	"github.com/autarchy-ai/starchart/internal/code"
)

func renderBreaks(w io.Writer, r code.ComponentBreaks, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	if err := renderComparisonHeader(w, r.Query, r.Version, r.Scope, r.Gaps, r.TestSupport); err != nil {
		return err
	}
	s := r.Selection
	if err := inspectionLine(w, "selection component=%s from=%s to=%s\nunevaluated %s\n", s.Component, s.From, s.To, r.Unevaluated); err != nil {
		return err
	}
	if err := inspectionLine(w, "search examined=%s limit=%s optionLimit=%s complete=%s\n", r.Search.Examined, r.Search.Limit, r.Search.OptionLimit, r.Search.Complete); err != nil {
		return err
	}
	for _, f := range r.Findings {
		if err := renderFinding(w, "finding", f); err != nil {
			return err
		}
	}
	if err := renderComponentEdges(w, "selected", r.Path); err != nil {
		return err
	}
	for _, o := range r.Omissions {
		if err := renderOmission(w, o); err != nil {
			return err
		}
	}
	for _, o := range r.Options {
		if err := renderOption(w, o); err != nil {
			return err
		}
	}
	return nil
}

func renderOmission(w io.Writer, o code.SingleOmission) error {
	if err := inspectionLine(w, "omission breaks=%s\n", o.Breaks); err != nil {
		return err
	}
	if err := renderComponentImport(w, "  import", o.Omitted); err != nil {
		return err
	}
	return renderComponentEdges(w, "remaining", o.Remaining)
}

func renderOption(w io.Writer, o code.BreakOption) error {
	if err := inspectionLine(w, "option pairs=%s sites=%s\n", o.Pairs, o.Sites); err != nil {
		return err
	}
	if err := renderComponentEdges(w, "remove", o.Remove); err != nil {
		return err
	}
	for _, c := range o.Cycles {
		if err := renderComponentCycle(w, "cycle", c); err != nil {
			return err
		}
	}
	return renderFindingChanges(w, o.Findings)
}
