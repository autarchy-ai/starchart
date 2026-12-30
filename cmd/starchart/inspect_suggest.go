package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/model"
)

// errInspectModel hides the content of a model that the command cannot use.
var errInspectModel = errors.New("check the architecture model")

func inspectOwners(ctx context.Context, dir string, opts inspectOptions) (code.OwnershipInspection, error) {
	var m *model.Model
	if opts.model != "" {
		var err error
		if m, err = confinedModel(dir, opts.model); err != nil {
			return code.OwnershipInspection{}, err
		}
	}
	return code.InspectSuggest(ctx, dir, opts.tests, m)
}

// inspectAPI returns the actual Go interfaces for one API configuration.
func inspectAPI(ctx context.Context, dir string, opts inspectOptions) (string, error) {
	m, err := confinedModel(dir, cmp.Or(opts.model, defaultModel))
	if err != nil {
		return "", err
	}
	return code.InspectAPI(ctx, dir, m, opts.api)
}

// confinedModel reads a complete valid model from a regular file below dir.
func confinedModel(dir, name string) (*model.Model, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errInspectModel
	}
	defer func() { _ = root.Close() }()
	reader := systemReader{root: root}
	if err = reader.validatePath(name); err != nil {
		return nil, errInspectModel
	}
	m, findings, err := validatedModel(root.FS(), name)
	if err != nil || len(findings) > 0 {
		return nil, errInspectModel
	}
	return m, nil
}

func renderOwnershipInspection(w io.Writer, r code.OwnershipInspection, jsonOutput bool) error {
	if jsonOutput {
		return json.NewEncoder(w).Encode(r)
	}
	if err := renderSemanticHeader(w, r.Query, r.Version, r.Scope, r.Gaps); err != nil {
		return err
	}
	type line struct {
		format string
		values []any
	}
	lines := []line{{"model %s\n", []any{r.Model}}}
	for _, a := range r.Assignments {
		lines = append(lines, line{"assignment %s %s %s\n", []any{a.Path, a.Layer, a.Component}})
	}
	for _, g := range r.OwnershipGaps {
		lines = append(lines, line{"ownership-gap %s %s %s\n", []any{g.Path, g.Layer, g.Reason}})
	}
	for _, c := range r.Candidates {
		lines = append(lines, line{"candidate %s %s %s %s\n", []any{c.Directory, c.Layer, c.Packages, c.Reason}})
	}
	for _, u := range r.Unresolved {
		lines = append(lines, line{"unresolved %s %s %s\n", []any{u.Path, u.Directory, u.Reason}})
	}
	for _, l := range lines {
		if err := inspectionLine(w, l.format, l.values...); err != nil {
			return err
		}
	}
	if err := renderOwnershipGroups(w, r); err != nil {
		return err
	}
	return renderInspectionPackages(w, r.Packages)
}

func renderOwnershipGroups(w io.Writer, r code.OwnershipInspection) error {
	for _, g := range r.Groups {
		if err := renderPackageGroup(w, g); err != nil {
			return err
		}
	}
	for _, e := range r.Connections {
		if err := renderComponentEdge(w, "connection", e); err != nil {
			return err
		}
	}
	for _, d := range r.Differences {
		if err := renderBoundaryDifference(w, d); err != nil {
			return err
		}
	}
	for _, c := range r.Cycles {
		if err := renderBoundaryCycle(w, c); err != nil {
			return err
		}
	}
	return nil
}

func renderPackageGroup(w io.Writer, g code.PackageGroup) error {
	if err := inspectionLine(w, "group %s owners=%s usedBy=%s uses=%s limits=%s\n", g.ID, g.Owners, g.UsedBy, g.Uses, g.Limits); err != nil {
		return err
	}
	for _, m := range g.Packages {
		if err := inspectionLine(w, "  member %s %s %s %s\n", m.Path, m.Directory, m.Component, m.Reason); err != nil {
			return err
		}
	}
	for _, imp := range g.Imports {
		if err := renderComponentImport(w, "  import", imp); err != nil {
			return err
		}
	}
	for _, alt := range g.Alternatives {
		if err := inspectionLine(w, "  alternative join=%s cycle=%s limits=%s\n", alt.Join, alt.Cycle, alt.Limits); err != nil {
			return err
		}
	}
	return nil
}

func renderBoundaryDifference(w io.Writer, d code.BoundaryDifference) error {
	if err := inspectionLine(w, "difference %s %s %s %s\n", d.Basis, d.Kind, d.ID, d.Parts); err != nil {
		return err
	}
	for _, imp := range d.Imports {
		if err := renderComponentImport(w, "  import", imp); err != nil {
			return err
		}
	}
	return nil
}

func renderBoundaryCycle(w io.Writer, c code.BoundaryCycle) error {
	if err := inspectionLine(w, "cycle %s join=%s joinLimits=%s divide=%s\n", c.Basis, c.Join, c.JoinLimits, c.Divide); err != nil {
		return err
	}
	for _, e := range c.Connections {
		if err := renderComponentEdge(w, "cycle-connection", e); err != nil {
			return err
		}
	}
	return nil
}
