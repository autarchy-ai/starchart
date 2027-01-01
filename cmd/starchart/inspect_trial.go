package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

// errTrialModel hides the content of a second model that the command cannot use.
var errTrialModel = errors.New("check the proposed model; run starchart with -model for its findings")

func tryComponents(ctx context.Context, dir string, m *model.Model, opts inspectOptions) (code.ComponentTrial, error) {
	trial := opts.trial
	trial.From, trial.To = opts.edgeFrom, opts.edgeTo
	if opts.model != "" {
		proposed, err := confinedModel(dir, opts.model)
		if ctx.Err() != nil {
			return code.ComponentTrial{}, ctx.Err()
		}
		if err != nil {
			return code.ComponentTrial{}, errTrialModel
		}
		trial.Model, trial.ModelName = proposed, opts.model
	}
	return code.TryComponents(ctx, dir, m, trial)
}

func renderTrial(w io.Writer, r code.ComponentTrial, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	if err := renderComparisonHeader(w, r.Query, r.Version, r.Scope, r.Gaps, r.TestSupport); err != nil {
		return err
	}
	if err := renderAssumption(w, r.Assumption); err != nil {
		return err
	}
	if err := inspectionLine(w, "requires %s\n", r.Requires); err != nil {
		return err
	}
	if err := inspectionLine(w, "unevaluated %s\n", r.Unevaluated); err != nil {
		return err
	}
	if err := renderComparisonChanges(w, r.ComponentComparison); err != nil {
		return err
	}
	if err := renderTrialSupport(w, r.Support); err != nil {
		return err
	}
	if err := renderCycle(w, r.Cycle); err != nil {
		return err
	}
	if err := renderPolicyChanges(w, "permission", r.Permissions); err != nil {
		return err
	}
	if err := renderPolicyChanges(w, "restriction", r.Restrictions); err != nil {
		return err
	}
	return renderTrialOutcomes(w, r)
}

func renderTrialSupport(w io.Writer, support []code.SupportChange) error {
	for _, s := range support {
		if err := inspectionLine(w, "support %s %s\n", s.From, s.To); err != nil {
			return err
		}
		if err := renderImportChanges(w, "  ", code.ImportChanges{Added: s.Added, Removed: s.Removed}); err != nil {
			return err
		}
	}
	return nil
}

func renderTrialOutcomes(w io.Writer, r code.ComponentTrial) error {
	if err := renderTrialUses(w, r.Uses); err != nil {
		return err
	}
	if err := renderTrialFindingChanges(w, r.Findings); err != nil {
		return err
	}
	return renderTrialUncertain(w, r.Uncertain)
}

func renderAssumption(w io.Writer, a code.TrialAssumption) error {
	if a.Omitted != nil {
		return renderComponentImport(w, "assumption omitted", *a.Omitted)
	}
	return inspectionLine(w, "assumption model %s\n", a.Model)
}

func renderCycle(w io.Writer, c *code.TrialCycle) error {
	if c == nil {
		return nil
	}
	if err := inspectionLine(w, "cycle %s %s\n", c.From, c.To); err != nil {
		return err
	}
	if err := renderWitness(w, "before", c.Before); err != nil {
		return err
	}
	return renderWitness(w, "after", c.After)
}

// renderWitness puts a fixed label before the result of one view.
func renderWitness(w io.Writer, label string, c code.CycleWitness) error {
	if err := inspectionLine(w, label+" found=%s sites=%s\n", c.Found, c.Sites); err != nil {
		return err
	}
	for _, e := range c.ForwardPath {
		if err := renderComponentEdge(w, "forward", e); err != nil {
			return err
		}
	}
	for _, e := range c.ReturnPath {
		if err := renderComponentEdge(w, "return", e); err != nil {
			return err
		}
	}
	return nil
}

// renderPolicyChanges puts a fixed label before each entry.
func renderPolicyChanges(w io.Writer, label string, changes code.PolicyChanges) error {
	for _, p := range changes.Added {
		if err := inspectionLine(w, label+" added %s %s %s\n", p.Field, p.ID, p.Value); err != nil {
			return err
		}
	}
	for _, p := range changes.Removed {
		if err := inspectionLine(w, label+" removed %s %s %s\n", p.Field, p.ID, p.Value); err != nil {
			return err
		}
	}
	return nil
}

func renderTrialUses(w io.Writer, uses []code.TrialUse) error {
	for _, u := range uses {
		if err := inspectionLine(w, "use %s before=%s after=%s %s %s %s %s\n", u.Check, u.Before, u.After, u.Location, u.Rule, u.Message, u.Fix); err != nil {
			return err
		}
	}
	return nil
}

func renderTrialFindingChanges(w io.Writer, changes code.TrialFindingChanges) error {
	if err := renderFindingChanges(w, code.FindingChanges{Added: changes.Added, Removed: changes.Removed}); err != nil {
		return err
	}
	for _, c := range changes.Changed {
		if err := renderFinding(w, "finding changed before", c.Before); err != nil {
			return err
		}
		if err := renderFinding(w, "finding changed after", c.After); err != nil {
			return err
		}
	}
	return nil
}

func renderTrialUncertain(w io.Writer, items []code.TrialUncertain) error {
	for _, u := range items {
		if err := inspectionLine(w, "uncertain %s %s %s %s %s %s\n", u.Check, u.Reason, u.Location, u.Rule, u.Message, u.Fix); err != nil {
			return err
		}
	}
	return nil
}

func renderFindingChanges(w io.Writer, changes code.FindingChanges) error {
	for _, f := range changes.Added {
		if err := renderFinding(w, "finding added", f); err != nil {
			return err
		}
	}
	for _, f := range changes.Removed {
		if err := renderFinding(w, "finding removed", f); err != nil {
			return err
		}
	}
	return nil
}

func renderFinding(w io.Writer, label string, f finding.Finding) error {
	return inspectionLine(w, label+" %s %s %s %s\n", f.Location, f.Rule, f.Message, f.Fix)
}
