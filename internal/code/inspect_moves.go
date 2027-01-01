package code

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

// Component move errors are safe public diagnostic categories.
var (
	ErrMoveNotFound         = errors.New("component move not found")
	ErrProposedModelInvalid = errors.New("proposed model is invalid")
	ErrProposedModelChanged = errors.New("proposed model differs from the evaluated move; run the command again")
)

// Rejection reasons for candidate component moves.
const (
	rejectDifferentLayer = "different-layer"
	rejectEmptyComponent = "empty-component"
	rejectIsolatedLayer  = "isolated-layer"
)

// ComponentMoves is the version 1 report of candidate ownership moves for one component.
type ComponentMoves struct {
	Query       string          `json:"query"`
	Version     string          `json:"version"`
	Scope       InspectionScope `json:"scope"`
	Gaps        []string        `json:"gaps"`
	TestSupport []string        `json:"testSupport"`
	Component   string          `json:"component"`
	Unevaluated []string        `json:"unevaluated"`
	Useful      int             `json:"useful"`
	Moves       []ComponentMove `json:"moves"`
	Rejected    []RejectedMove  `json:"rejected"`
}

// ComponentMove reports the effects of moving one package or connected group to another owner.
type ComponentMove struct {
	ID         string                  `json:"id"`
	Useful     bool                    `json:"useful"`
	Packages   []ComponentReassignment `json:"packages"`
	Edges      EdgeChanges             `json:"edges"`
	Cycles     []CycleChange           `json:"cycles"`
	Components []ComponentChange       `json:"components"`
	Findings   FindingChanges          `json:"findings"`
	Grants     []Proposal              `json:"grants"`
}

// RejectedMove reports a move that layer or schema constraints forbid.
type RejectedMove struct {
	ID        string     `json:"id"`
	Reason    string     `json:"reason"`
	FromLayer string     `json:"fromLayer"`
	ToLayer   string     `json:"toLayer"`
	Grants    []Proposal `json:"grants"`
}

// MoveSelection identifies one candidate move by kind, package path, and target owner.
type MoveSelection struct {
	Kind  string
	Path  string
	Owner string
}

// ID returns the canonical KIND:PATH:OWNER identifier of the selection.
func (s MoveSelection) ID() string {
	return s.Kind + ":" + s.Path + ":" + s.Owner
}

// ProposeMoves evaluates every move of one package or connected group of component id
// to each other component in the model.
func ProposeMoves(ctx context.Context, dir string, m *model.Model, id string) (ComponentMoves, error) {
	graph, build, err := loadMoveInputs(ctx, dir, m, id)
	if err != nil {
		return ComponentMoves{}, err
	}
	return proposeMoves(ctx, graph, build, m, id)
}

// SelectMove writes the model document with one selected candidate move applied.
func SelectMove(ctx context.Context, dir string, m *model.Model, document []byte, id string, sel MoveSelection) ([]byte, error) {
	graph, build, err := loadMoveInputs(ctx, dir, m, id)
	if err != nil {
		return nil, err
	}
	return selectMove(ctx, graph, build, m, document, id, sel)
}

func loadMoveInputs(ctx context.Context, dir string, m *model.Model, id string) (Graph, Inspection, error) {
	if len(m.Components) == 0 {
		return Graph{}, Inspection{}, ErrComponentsEmpty
	}
	if err := checkComponentIDs(m, id); err != nil {
		return Graph{}, Inspection{}, err
	}
	// Load runs before Inspect because Inspect can change PATH/GOROOT.
	graph, err := Load(ctx, dir)
	if err != nil {
		return Graph{}, Inspection{}, err
	}
	build, err := Inspect(ctx, dir, false)
	if err != nil {
		return Graph{}, Inspection{}, err
	}
	return graph, build, nil
}

type moveUnit struct {
	kind     string
	path     string
	packages []string
}

type deniedSiteKey struct {
	entry PolicyEntry
	site  ImportSite
}

type moveContext struct {
	graph            Graph
	build            Inspection
	model            *model.Model
	component        string
	srcIndex         int
	srcLayer         model.Layer
	before           trialView
	baseDeniedSites  map[deniedSiteKey]bool
	ruleIDs          map[string]bool
	baseRuleFindings map[findingKey]int
	units            []moveUnit
}

func newMoveContext(ctx context.Context, graph Graph, build Inspection, m *model.Model, id string) (*moveContext, error) {
	if item := incompleteBuild(build.Scope, build.Gaps); item != "" {
		return nil, ComparisonError("current report is incomplete: " + item)
	}
	if len(graph.Unread) > 0 {
		return nil, ComparisonError("current report is incomplete: unread files")
	}
	before := trialView{build: build, model: m}
	if err := before.measure(ctx); err != nil {
		return nil, err
	}
	srcIndex := slices.IndexFunc(m.Components, func(c model.Component) bool { return c.ID == id })
	if srcIndex < 0 {
		return nil, ErrComponentUnknown
	}
	srcLayer, _ := model.ComponentLayer(m, m.Components[srcIndex])
	baseCheck := checkGraph(m, "", graph)
	baseDeniedSites := map[deniedSiteKey]bool{}
	for _, d := range baseCheck.denied {
		for _, e := range d.entries {
			if e.Field == model.FieldDependsOn || e.Field == model.FieldModules {
				baseDeniedSites[deniedSiteKey{e, d.site}] = true
			}
		}
	}
	ruleIDs := map[string]bool{}
	for _, r := range m.Rules {
		ruleIDs[r.ID] = true
	}
	return &moveContext{
		graph:            graph,
		build:            build,
		model:            m,
		component:        id,
		srcIndex:         srcIndex,
		srcLayer:         srcLayer,
		before:           before,
		baseDeniedSites:  baseDeniedSites,
		ruleIDs:          ruleIDs,
		baseRuleFindings: ruleFindingCounts(baseCheck.findings, ruleIDs),
		units:            componentMoveUnits(before.report, id),
	}, nil
}

func componentMoveUnits(r ComponentInspection, id string) []moveUnit {
	units := []moveUnit{}
	for _, a := range r.Assignments {
		if a.Component == id {
			units = append(units, moveUnit{kind: "package", path: a.Package, packages: []string{a.Package}})
		}
	}
	if row := slices.IndexFunc(r.Components, func(c ComponentCoupling) bool { return c.ID == id }); row >= 0 {
		for _, g := range r.Components[row].Groups {
			if len(g) >= 2 {
				units = append(units, moveUnit{kind: "group", path: g[0], packages: g})
			}
		}
	}
	return units
}

func proposeMoves(ctx context.Context, graph Graph, build Inspection, m *model.Model, id string) (ComponentMoves, error) {
	mc, err := newMoveContext(ctx, graph, build, m, id)
	if err != nil {
		return ComponentMoves{}, err
	}
	report := ComponentMoves{
		Query:       "component-moves",
		Version:     "1",
		Scope:       build.Scope,
		Gaps:        build.Gaps,
		TestSupport: mc.before.report.TestSupport,
		Component:   id,
		Unevaluated: moveUnevaluatedChecks(),
		Moves:       []ComponentMove{},
		Rejected:    []RejectedMove{},
	}
	for _, unit := range mc.units {
		if err := mc.evaluateUnit(ctx, unit, &report); err != nil {
			return ComponentMoves{}, err
		}
	}
	slices.SortFunc(report.Moves, func(a, b ComponentMove) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(report.Rejected, func(a, b RejectedMove) int { return cmp.Compare(a.ID, b.ID) })
	return report, nil
}

func (mc *moveContext) evaluateUnit(ctx context.Context, unit moveUnit, report *ComponentMoves) error {
	for dstIndex, target := range mc.model.Components {
		if target.ID == mc.component {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		mv, rej, err := mc.evaluate(ctx, unit, dstIndex)
		if err != nil {
			return err
		}
		if rej != nil {
			report.Rejected = append(report.Rejected, *rej)
			continue
		}
		if mv.Useful {
			report.Useful++
		}
		report.Moves = append(report.Moves, *mv)
	}
	return nil
}

func selectMove(ctx context.Context, graph Graph, build Inspection, m *model.Model, document []byte, id string, sel MoveSelection) ([]byte, error) {
	mc, err := newMoveContext(ctx, graph, build, m, id)
	if err != nil {
		return nil, err
	}
	dstIndex := slices.IndexFunc(m.Components, func(c model.Component) bool { return c.ID == sel.Owner })
	if dstIndex < 0 || sel.Owner == id {
		return nil, ErrMoveNotFound
	}
	unitIdx := slices.IndexFunc(mc.units, func(u moveUnit) bool { return u.kind == sel.Kind && u.path == sel.Path })
	if unitIdx < 0 {
		return nil, ErrMoveNotFound
	}
	proposed, _, _, rej := mc.prepare(mc.units[unitIdx], dstIndex)
	if rej != nil {
		return nil, ComparisonError("component move is not permitted: " + rej.Reason)
	}
	out, err := model.ReplacePackages(document, proposed.Components[mc.srcIndex], proposed.Components[dstIndex])
	if err != nil {
		return nil, err
	}
	parsed, findings, err := model.Parse(out, generatedModel)
	if err != nil || parsed == nil || len(findings) > 0 || len(model.Validate(parsed, generatedModel)) > 0 {
		return nil, ErrProposedModelInvalid
	}
	if !proposed.SameStructure(parsed) {
		return nil, ErrProposedModelChanged
	}
	return out, nil
}

func (mc *moveContext) prepare(unit moveUnit, dstIndex int) (*model.Model, []Proposal, []finding.Finding, *RejectedMove) {
	target := mc.model.Components[dstIndex]
	moveID := MoveSelection{Kind: unit.kind, Path: unit.path, Owner: target.ID}.ID()
	dstLayer, _ := model.ComponentLayer(mc.model, target)
	if mc.srcLayer.ID != dstLayer.ID {
		return nil, nil, nil, &RejectedMove{
			ID: moveID, Reason: rejectDifferentLayer,
			FromLayer: mc.srcLayer.ID, ToLayer: dstLayer.ID, Grants: []Proposal{},
		}
	}
	srcPkgs, dstPkgs := reassignPatterns(mc.model.Components[mc.srcIndex].Packages, target.Packages, unit.packages, mc.graph.Packages)
	if len(srcPkgs) == 0 {
		return nil, nil, nil, &RejectedMove{
			ID: moveID, Reason: rejectEmptyComponent,
			FromLayer: mc.srcLayer.ID, ToLayer: dstLayer.ID, Grants: []Proposal{},
		}
	}
	proposed := cloneModelWithPackages(mc.model, mc.srcIndex, srcPkgs, dstIndex, dstPkgs)
	grants, addedRuleFindings := mc.checkProposed(proposed)
	if mc.srcLayer.Isolated && hasIsolatedGrant(proposed, mc.srcLayer.ID, grants) {
		return nil, nil, nil, &RejectedMove{
			ID: moveID, Reason: rejectIsolatedLayer,
			FromLayer: mc.srcLayer.ID, ToLayer: dstLayer.ID, Grants: grants,
		}
	}
	return proposed, grants, addedRuleFindings, nil
}

func (mc *moveContext) evaluate(ctx context.Context, unit moveUnit, dstIndex int) (*ComponentMove, *RejectedMove, error) {
	proposed, grants, addedRuleFindings, rej := mc.prepare(unit, dstIndex)
	if rej != nil {
		return nil, rej, nil
	}
	after := trialView{build: mc.build, model: proposed}
	if err := after.measure(ctx); err != nil {
		return nil, nil, err
	}
	compared, err := compareViews(ctx, &mc.before, &after, componentPair{})
	if err != nil {
		return nil, nil, err
	}
	findings := FindingChanges{
		Added:   mergeFindings(compared.Findings.Added, addedRuleFindings),
		Removed: compared.Findings.Removed,
	}
	moveID := MoveSelection{Kind: unit.kind, Path: unit.path, Owner: mc.model.Components[dstIndex].ID}.ID()
	useful := len(addedRuleFindings) == 0 && !mc.losesRuleCoverage(unit, dstIndex) && isUsefulMove(mc.before.findings, after.findings, compared.ComponentComparison, grants)
	return &ComponentMove{
		ID:         moveID,
		Useful:     useful,
		Packages:   nonNil(compared.Packages.Reassigned),
		Edges:      compared.Edges,
		Cycles:     nonNil(compared.Cycles),
		Components: nonNil(compared.Components),
		Findings:   findings,
		Grants:     grants,
	}, nil, nil
}

func (mc *moveContext) checkProposed(proposed *model.Model) ([]Proposal, []finding.Finding) {
	checked := checkGraph(proposed, "", mc.graph)
	var added []deniedImport
	for _, d := range checked.denied {
		var entries []PolicyEntry
		for _, e := range d.entries {
			if (e.Field != model.FieldDependsOn && e.Field != model.FieldModules) || mc.baseDeniedSites[deniedSiteKey{e, d.site}] {
				continue
			}
			entries = append(entries, e)
		}
		if len(entries) > 0 {
			added = append(added, deniedImport{finding: d.finding, site: d.site, entries: entries})
		}
	}
	return proposalsFromDenied(added), mc.newRuleFindings(checked.findings)
}

func (mc *moveContext) newRuleFindings(proposedFindings []finding.Finding) []finding.Finding {
	if len(mc.ruleIDs) == 0 {
		return nil
	}
	seen := map[findingKey]int{}
	var added []finding.Finding
	for _, f := range finding.Sort(proposedFindings) {
		if !mc.ruleIDs[f.Rule] {
			continue
		}
		k := findingKey{f.Location, f.Rule}
		seen[k]++
		if seen[k] > mc.baseRuleFindings[k] {
			added = append(added, f)
		}
	}
	return added
}

func ruleFindingCounts(findings []finding.Finding, ruleIDs map[string]bool) map[findingKey]int {
	counts := map[findingKey]int{}
	for _, f := range findings {
		if ruleIDs[f.Rule] {
			counts[findingKey{f.Location, f.Rule}]++
		}
	}
	return counts
}

func mergeFindings(base, extra []finding.Finding) []finding.Finding {
	if len(extra) == 0 {
		return base
	}
	merged := slices.Clone(base)
	for _, f := range extra {
		if !slices.Contains(merged, f) {
			merged = append(merged, f)
		}
	}
	return finding.Sort(merged)
}

func (mc *moveContext) losesRuleCoverage(unit moveUnit, dstIndex int) bool {
	if len(mc.model.Rules) == 0 {
		return false
	}
	c := checker{model: mc.model}
	src := &mc.model.Components[mc.srcIndex]
	dst := &mc.model.Components[dstIndex]
	for _, pkg := range unit.packages {
		for _, test := range []bool{false, true} {
			if ruleDropped(c.rules(pkg, mc.srcLayer, src, test), c.rules(pkg, mc.srcLayer, dst, test)) {
				return true
			}
		}
	}
	return false
}

func ruleDropped(before, after []model.Rule) bool {
	for _, r := range before {
		if !slices.ContainsFunc(after, func(a model.Rule) bool { return a.ID == r.ID }) {
			return true
		}
	}
	return false
}

func hasIsolatedGrant(m *model.Model, layerID string, grants []Proposal) bool {
	compLayer := map[string]string{}
	for _, c := range m.Components {
		if l, ok := model.ComponentLayer(m, c); ok {
			compLayer[c.ID] = l.ID
		}
	}
	for _, g := range grants {
		if g.Field == model.FieldDependsOn && compLayer[g.ID] == layerID && compLayer[g.Value] == layerID {
			return true
		}
	}
	return false
}

func reassignPatterns(srcPatterns, dstPatterns, movePkgs []string, allPackages []Package) ([]string, []string) {
	moving := map[string]bool{}
	for _, p := range movePkgs {
		moving[p] = true
	}
	srcNew := []string{}
	added := []string{}
	for _, pattern := range srcPatterns {
		kept, moved := partitionPattern(pattern, moving, allPackages)
		switch {
		case len(moved) == 0:
			srcNew = append(srcNew, pattern)
		case len(kept) == 0:
			slices.Sort(moved)
			added = append(added, moved...)
		default:
			slices.Sort(kept)
			slices.Sort(moved)
			srcNew = append(srcNew, kept...)
			added = append(added, moved...)
		}
	}
	dstNew := slices.Clone(dstPatterns)
	for _, p := range added {
		if !slices.Contains(dstNew, p) {
			dstNew = append(dstNew, p)
		}
	}
	return uniqueStrings(srcNew), dstNew
}

func partitionPattern(pattern string, moving map[string]bool, allPackages []Package) (kept, moved []string) {
	for _, pkg := range allPackages {
		if !model.MatchPattern(pattern, pkg.Path) {
			continue
		}
		if moving[pkg.Path] {
			moved = append(moved, pkg.Path)
		} else {
			kept = append(kept, pkg.Path)
		}
	}
	return kept, moved
}

func uniqueStrings(items []string) []string {
	out := make([]string, 0, len(items))
	for _, s := range items {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func cloneModelWithPackages(m *model.Model, srcIndex int, srcPkgs []string, dstIndex int, dstPkgs []string) *model.Model {
	copyModel := *m
	copyModel.Components = slices.Clone(m.Components)
	copyModel.Components[srcIndex].Packages = slices.Clone(srcPkgs)
	copyModel.Components[dstIndex].Packages = slices.Clone(dstPkgs)
	return &copyModel
}

type findingKey struct{ location, rule string }

func findingCounts(findings []finding.Finding) map[findingKey]int {
	counts := map[findingKey]int{}
	for _, f := range findings {
		counts[findingKey{f.Location, f.Rule}]++
	}
	return counts
}

func isUsefulMove(before, after []finding.Finding, comparison ComponentComparison, grants []Proposal) bool {
	if len(grants) > 0 || comparison.Regressed() {
		return false
	}
	beforeCounts := findingCounts(before)
	afterCounts := findingCounts(after)
	for k, n := range afterCounts {
		if n > beforeCounts[k] {
			return false
		}
	}
	if slices.ContainsFunc(comparison.Cycles, func(c CycleChange) bool {
		return c.Change == cycleResolved || c.Change == cycleSplit
	}) {
		return true
	}
	for k, n := range beforeCounts {
		if (k.rule == finding.ComponentDependency || k.rule == finding.ComponentModule) && afterCounts[k] < n {
			return true
		}
	}
	return false
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
