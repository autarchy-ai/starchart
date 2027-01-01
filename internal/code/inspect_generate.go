package code

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

// GenerateInput has the decisions and the optional model that they extend.
type GenerateInput struct {
	Decisions *model.Decisions
	// Location is the path of the decisions file.
	Location string
	// Model is the validated content of Document. Both are nil for a new model.
	Model    *model.Model
	Document []byte
}

// Generation is a generated model with the choices that stay open.
type Generation struct {
	// Document is the YAML text of the valid model.
	Document []byte
	Scope    InspectionScope
	Gaps     []string
	// Proposals are the missing permissions. The model does not have them.
	Proposals []Proposal
	// Unresolved are the other findings of the code check.
	Unresolved []finding.Finding
}

// A Proposal is a missing permission with the imports that it can allow.
type Proposal struct {
	PolicyEntry

	Imports []ImportSite `json:"imports"`
}

// ImportSite is the location of one import declaration.
type ImportSite struct {
	Path string `json:"path"`
	File string `json:"file"`
	Line int    `json:"line"`
	// Test is true for a test file.
	Test bool `json:"test"`
}

// generatedModel is the location of a finding about the generated model.
const generatedModel = "generated model"

// InspectGenerate makes a model from decisions and the packages of the module
// in dir. An observed import gives only a proposal. A conflict gives findings
// and no model.
func InspectGenerate(ctx context.Context, dir string, in GenerateInput) (Generation, []finding.Finding, error) {
	// Inspection can change the Go command of the process, so the load of the
	// ordinary check comes first.
	graph, err := Load(ctx, dir)
	if err != nil {
		return Generation{}, nil, err
	}
	owners, err := InspectSuggest(ctx, dir, true, in.Model)
	if err != nil {
		return Generation{}, nil, err
	}
	g := generator{input: in, graph: graph}
	decisions := g.resolve(owners)
	g.checkSystem()
	g.checkApprovals()
	g.checkRelationships()
	if len(g.findings) > 0 {
		return Generation{}, finding.Sort(g.findings), nil
	}
	document, err := g.start(decisions)
	if err != nil {
		return Generation{}, nil, err
	}
	result, err := g.approve(ctx, document)
	if err != nil || len(g.findings) > 0 {
		return Generation{}, finding.Sort(g.findings), err
	}
	result.Scope, result.Gaps = owners.Scope, owners.Gaps
	return result, nil, nil
}

// generator collects the defects of the decisions.
type generator struct {
	input    GenerateInput
	graph    Graph
	findings []finding.Finding
}

func (g *generator) addf(format string, args ...any) {
	g.findings = append(g.findings, finding.Finding{
		Location: g.input.Location, Rule: finding.Model, Message: fmt.Sprintf(format, args...), Fix: model.DecisionsFix,
	})
}

// resolve returns the decisions with the packages of each selection.
func (g *generator) resolve(owners OwnershipInspection) *model.Decisions {
	candidates, groups := map[string][]string{}, map[string][]string{}
	for _, c := range owners.Candidates {
		candidates[c.Directory] = c.Packages
	}
	for _, group := range owners.Groups {
		for _, member := range group.Packages {
			groups[group.ID] = append(groups[group.ID], member.Path)
		}
	}
	decisions := *g.input.Decisions
	decisions.Components = slices.Clone(decisions.Components)
	for i := range decisions.Components {
		c := &decisions.Components[i]
		if c.Group != "" {
			c.Packages = groups[c.Group]
		} else {
			c.Packages = candidates[c.Candidate]
		}
		if len(c.Packages) == 0 {
			g.addf("component %q selects %q, which is not a candidate or group of this build", c.ID, cmp.Or(c.Group, c.Candidate))
		}
	}
	return &decisions
}

func (g *generator) checkApprovals() {
	seen := map[PolicyEntry]bool{}
	for _, p := range g.input.Decisions.Permissions {
		e := approvedEntry(p)
		if seen[e] {
			g.addf("%s is approved more than once", entryText(e))
		}
		seen[e] = true
		switch external := p.Field == model.FieldExternal; {
		case external && p.Reason == "":
			g.addf("%s needs a reason", entryText(e))
		case !external && p.Reason != "":
			g.addf("%s cannot have a reason", entryText(e))
		}
	}
}

// checkRelationships permits one relationship from one end to another. The
// model format does not reject a second one.
func (g *generator) checkRelationships() {
	seen := map[[2]string]bool{}
	if g.input.Model != nil {
		for _, r := range g.input.Model.Relationships {
			seen[[2]string{r.From, r.To}] = true
		}
	}
	for _, r := range g.input.Decisions.Relationships {
		ends := [2]string{r.From, r.To}
		if seen[ends] {
			g.addf("the relationship from %q to %q is declared more than once", r.From, r.To)
		}
		seen[ends] = true
	}
}

// checkSystem requires one system from the model or the decisions.
func (g *generator) checkSystem() {
	switch added := g.input.Decisions.System != nil; {
	case g.input.Model != nil && added:
		g.addf("the model already has a system")
	case g.input.Model == nil && !added:
		g.addf("a new model needs a system")
	}
}

// start returns the model document with the decisions, but without the permissions.
func (g *generator) start(decisions *model.Decisions) ([]byte, error) {
	document := g.input.Document
	if g.input.Model == nil {
		var err error
		if document, err = model.NewDocument(g.graph.Module, *decisions.System); err != nil {
			return nil, err
		}
	}
	return model.Extend(document, decisions)
}

// approve adds the approved permissions that equal a proposal and compares the
// code again. A different approval is a conflict.
func (g *generator) approve(ctx context.Context, document []byte) (Generation, error) {
	result, err := g.compare(document)
	if err != nil || len(g.findings) > 0 {
		return Generation{}, err
	}
	approvals := g.input.Decisions.Permissions
	for _, p := range approvals {
		e := approvedEntry(p)
		if !slices.ContainsFunc(result.Proposals, func(q Proposal) bool { return q.PolicyEntry == e }) {
			g.addf("no import gives a proposal for %s", entryText(e))
		}
	}
	if len(approvals) == 0 || len(g.findings) > 0 {
		return result, nil
	}
	if err = ctx.Err(); err != nil {
		return Generation{}, err
	}
	if document, err = model.Permit(document, approvals); err != nil {
		return Generation{}, err
	}
	return g.compare(document)
}

// compare applies the ordinary model and code checks to a document. A model
// defect gives findings and no result.
func (g *generator) compare(document []byte) (Generation, error) {
	m, findings, err := model.Parse(document, generatedModel)
	if err != nil {
		return Generation{}, err
	}
	if m != nil {
		findings = model.Validate(m, generatedModel)
	}
	if len(findings) > 0 {
		for _, f := range findings {
			f.Fix = model.DecisionsFix
			g.findings = append(g.findings, f)
		}
		return Generation{}, nil
	}
	proposals, unresolved := compareGenerated(m, g.graph)
	return Generation{Document: document, Proposals: proposals, Unresolved: unresolved}, nil
}

// compareGenerated divides the findings of the ordinary check into missing
// permissions and other findings.
func compareGenerated(m *model.Model, graph Graph) ([]Proposal, []finding.Finding) {
	c := checkGraph(m, generatedModel, graph)
	denied := map[finding.Finding]bool{}
	for _, d := range c.denied {
		denied[d.finding] = true
	}
	unresolved := slices.DeleteFunc(finding.Sort(c.findings), func(f finding.Finding) bool { return denied[f] })
	return proposalsFromDenied(c.denied), unresolved
}

// proposalsFromDenied groups denied imports by missing policy entry in canonical order.
func proposalsFromDenied(denied []deniedImport) []Proposal {
	imports := map[PolicyEntry][]ImportSite{}
	for _, d := range denied {
		for _, e := range d.entries {
			imports[e] = append(imports[e], d.site)
		}
	}
	proposals := make([]Proposal, 0, len(imports))
	entries := policyList(slices.Collect(maps.Keys(imports)))
	for _, e := range entries.sorted() {
		sites := imports[e]
		slices.SortFunc(sites, func(a, b ImportSite) int {
			return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Path, b.Path))
		})
		proposals = append(proposals, Proposal{PolicyEntry: e, Imports: slices.Compact(sites)})
	}
	return proposals
}

func approvedEntry(p model.Permission) PolicyEntry {
	return PolicyEntry{Field: p.Field, ID: p.ID, Value: p.Value}
}

func entryText(e PolicyEntry) string {
	if e.ID == "" {
		return fmt.Sprintf("the permission %q in %s", e.Value, e.Field)
	}
	return fmt.Sprintf("the permission %q in %s of %q", e.Value, e.Field, e.ID)
}
