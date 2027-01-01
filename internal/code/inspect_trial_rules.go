package code

import (
	"cmp"
	"context"
	"go/ast"
	"maps"
	"slices"

	"golang.org/x/tools/go/packages"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

const (
	checkForbidImports   = "forbid_imports"
	checkForbidSymbols   = "forbid_symbols"
	checkForbidReachable = "forbid_reachable"
	checkForbidCallPaths = "forbid_call_paths"
	checkForbidMethods   = "forbid_methods"

	uncertainChangedSource  = "changed-source"
	uncertainTestFiles      = "test-files"
	uncertainUnresolvedCall = "unresolved-call"
	uncertainUntypedSource  = "untyped-source"
)

// ChangedFinding reports a path finding whose shortest path changed while the
// prohibited target stayed reachable.
type ChangedFinding struct {
	Before finding.Finding `json:"before"`
	After  finding.Finding `json:"after"`
}

// TrialFindingChanges lists the findings added, removed, or whose path changed.
type TrialFindingChanges struct {
	Added   []finding.Finding `json:"added"`
	Removed []finding.Finding `json:"removed"`
	Changed []ChangedFinding  `json:"changed"`
}

// TrialUse reports an observed symbol, method, or call path use affected by a trial.
type TrialUse struct {
	finding.Finding

	Check  string `json:"check"`
	Before bool   `json:"before"`
	After  bool   `json:"after"`
}

// TrialUncertain reports a check whose conclusion in the second view is uncertain.
type TrialUncertain struct {
	finding.Finding

	Check  string `json:"check"`
	Reason string `json:"reason"`
}

func trialRequires(trial Trial) []string {
	if trial.Model != nil {
		return []string{}
	}
	return []string{"changed source", "new build"}
}

func moveUnevaluatedChecks() []string {
	base := unevaluatedChecks()
	extra := []string{"symbol rules", "import path rules", "call path rules", "method rules"}
	return slices.Concat(base[:3], extra, base[3:])
}

type viewRuleResult struct {
	records    []ruleFindingRecord
	unresolved []finding.Finding
	untyped    []TrialUncertain
}

func hasTrialRuleFields(m *model.Model) bool {
	return slices.ContainsFunc(m.Rules, func(r model.Rule) bool {
		return len(r.ForbidSymbols) > 0 || len(r.ForbidReachable) > 0 || len(r.ForbidCallPaths) > 0 || len(r.ForbidMethods) > 0
	})
}

func hasCallPathRules(m *model.Model) bool {
	return slices.ContainsFunc(m.Rules, func(r model.Rule) bool { return len(r.ForbidCallPaths) > 0 })
}

func evaluateTrialRules(ctx context.Context, loaded inspectionBuild, evidence *inspectionEvidence, graph inspectionPathGraph, beforeModel *model.Model, trial Trial, r *ComponentTrial) error {
	afterModel := beforeModel
	if trial.Model != nil {
		afterModel = trial.Model
	}
	if !hasTrialRuleFields(beforeModel) && !hasTrialRuleFields(afterModel) {
		return ctx.Err()
	}
	var calls *callGraph
	if hasCallPathRules(beforeModel) || hasCallPathRules(afterModel) {
		var err error
		if calls, err = loaded.callGraph(ctx); err != nil {
			return err
		}
	}
	beforeRes, err := evaluateViewRules(ctx, beforeModel, loaded, graph, evidence, calls)
	if err != nil {
		return err
	}
	afterGraph := graph
	if trial.Model == nil {
		afterGraph = omitPathGraphEdge(graph, trial.OmitFrom, trial.OmitTo)
	}
	afterRes, err := evaluateViewRules(ctx, afterModel, loaded, afterGraph, evidence, calls)
	if err != nil {
		return err
	}
	mergeTrialRuleFindings(&r.Findings, beforeRes.records, afterRes.records)
	uses, changedUncertain, err := buildTrialUses(ctx, loaded, trial, beforeRes.records, afterRes.records)
	if err != nil {
		return err
	}
	r.Uses = sortTrialUses(uses)
	uncertain := slices.Clone(r.Uncertain)
	uncertain = append(uncertain, changedUncertain...)
	uncertain = append(uncertain, unresolvedUncertain(afterRes.unresolved)...)
	uncertain = append(uncertain, afterRes.untyped...)
	r.Uncertain = sortTrialUncertain(uncertain)
	return ctx.Err()
}

func evaluateViewRules(ctx context.Context, m *model.Model, loaded inspectionBuild, graph inspectionPathGraph, evidence *inspectionEvidence, calls *callGraph) (viewRuleResult, error) {
	c := activeChecker{
		model:    m,
		build:    loaded,
		graph:    graph,
		evidence: evidence,
		calls:    calls,
		tolerant: true,
	}
	if err := c.run(ctx); err != nil {
		return viewRuleResult{}, err
	}
	if err := c.checkSymbols(ctx); err != nil {
		return viewRuleResult{}, err
	}
	return viewRuleResult{
		records:    c.records,
		unresolved: finding.Sort(c.unresolved),
		untyped:    c.untyped,
	}, nil
}

func (c *activeChecker) checkSymbols(ctx context.Context) error {
	if !slices.ContainsFunc(c.model.Rules, func(r model.Rule) bool { return len(r.ForbidSymbols) > 0 }) {
		return nil
	}
	for _, entry := range c.build.entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := c.checkEntrySymbols(entry); err != nil {
			return err
		}
	}
	return nil
}

func (c *activeChecker) checkEntrySymbols(entry inspectedPackage) error {
	source := c.evidence.sources[entry.pkg]
	rules := c.sourceRules(source)
	if !slices.ContainsFunc(rules, func(r model.Rule) bool { return len(r.ForbidSymbols) > 0 }) {
		return nil
	}
	if err := semanticPackage(entry.pkg); err != nil {
		return err
	}
	complete := true
	for _, name := range entry.pkg.GoFiles {
		syntax, _, typed, err := inspectionSyntax(entry.pkg, name)
		if err != nil {
			return err
		}
		if !typed {
			complete = false
			continue
		}
		rel, err := sourcePath(c.build.root, name)
		if err != nil {
			return ErrInspectionIncomplete
		}
		c.recordFileSymbols(entry.pkg, syntax, rel, rules)
	}
	if !complete {
		for _, r := range rules {
			if len(r.ForbidSymbols) > 0 {
				c.addUntyped(checkForbidSymbols, r.ID, entry.pkg.PkgPath)
			}
		}
	}
	return nil
}

func (c *activeChecker) recordFileSymbols(p *packages.Package, syntax *ast.File, rel string, rules []model.Rule) {
	for _, ref := range scanFileSymbolRefs(p, syntax) {
		for _, r := range rules {
			if !slices.Contains(r.ForbidSymbols, ref.name) {
				continue
			}
			c.recordFinding(ruleFindingRecord{
				check:   checkForbidSymbols,
				rule:    r.ID,
				source:  p.PkgPath,
				target:  ref.name,
				declPkg: ref.pkg,
				finding: ruleFinding(r, File{Name: rel}, ref.line, "use of "+ref.name),
			})
		}
	}
}

func omitPathGraphEdge(graph inspectionPathGraph, from, to string) inspectionPathGraph {
	cloned := graph
	cloned.edges = maps.Clone(graph.edges)
	src := InspectionSelector{Path: from, Variant: productionVariant}
	steps := graph.edges[src]
	kept := make([]InspectionStep, 0, len(steps))
	for _, s := range steps {
		if s.To.Path == to && s.To.Variant == productionVariant {
			continue
		}
		kept = append(kept, s)
	}
	cloned.edges[src] = kept
	return cloned
}

type pathFindingKey struct {
	check  string
	rule   string
	source string
	target string
}

func isPathCheck(check string) bool {
	return check == checkForbidReachable || check == checkForbidCallPaths
}

func mergeTrialRuleFindings(changes *TrialFindingChanges, beforeRecs, afterRecs []ruleFindingRecord) {
	beforePath, beforeOther := splitRuleRecords(beforeRecs)
	afterPath, afterOther := splitRuleRecords(afterRecs)

	added := slices.Clone(changes.Added)
	removed := slices.Clone(changes.Removed)
	changed := slices.Clone(changes.Changed)

	for k, bf := range beforePath {
		af, ok := afterPath[k]
		switch {
		case !ok:
			removed = append(removed, bf)
		case bf != af:
			changed = append(changed, ChangedFinding{Before: bf, After: af})
		}
	}
	for k, af := range afterPath {
		if _, ok := beforePath[k]; !ok {
			added = append(added, af)
		}
	}
	found := func(f finding.Finding) finding.Finding { return f }
	added = append(added, missing(finding.Sort(afterOther), finding.Sort(beforeOther), found)...)
	removed = append(removed, missing(finding.Sort(beforeOther), finding.Sort(afterOther), found)...)

	changes.Added = nonNil(finding.Sort(added))
	changes.Removed = nonNil(finding.Sort(removed))
	changes.Changed = sortChangedFindings(changed)
}

func splitRuleRecords(recs []ruleFindingRecord) (map[pathFindingKey]finding.Finding, []finding.Finding) {
	paths := map[pathFindingKey]finding.Finding{}
	var other []finding.Finding
	for _, rec := range recs {
		if isPathCheck(rec.check) {
			paths[pathFindingKey{rec.check, rec.rule, rec.source, rec.target}] = rec.finding
		} else {
			other = append(other, rec.finding)
		}
	}
	return paths, other
}

type useKey struct {
	check  string
	rule   string
	site   string
	column int
	target string
}

func recordUseKey(rec ruleFindingRecord) useKey {
	site := rec.finding.Location
	if rec.check == checkForbidCallPaths {
		site = rec.source
	}
	return useKey{check: rec.check, rule: rec.rule, site: site, column: rec.column, target: rec.target}
}

func isObservedUseCheck(check string) bool {
	return check == checkForbidSymbols || check == checkForbidMethods || check == checkForbidCallPaths
}

func buildTrialUses(ctx context.Context, loaded inspectionBuild, trial Trial, beforeRecs, afterRecs []ruleFindingRecord) ([]TrialUse, []TrialUncertain, error) {
	if trial.Model != nil {
		return modelTrialUses(beforeRecs, afterRecs), nil, nil
	}
	return omitTrialUses(ctx, loaded, trial.OmitFrom, trial.OmitTo, afterRecs)
}

func modelTrialUses(beforeRecs, afterRecs []ruleFindingRecord) []TrialUse {
	beforeMap := map[useKey]ruleFindingRecord{}
	for _, rec := range beforeRecs {
		if isObservedUseCheck(rec.check) {
			beforeMap[recordUseKey(rec)] = rec
		}
	}
	afterMap := map[useKey]ruleFindingRecord{}
	for _, rec := range afterRecs {
		if isObservedUseCheck(rec.check) {
			afterMap[recordUseKey(rec)] = rec
		}
	}
	uses := []TrialUse{}
	for k, rec := range beforeMap {
		if _, ok := afterMap[k]; !ok {
			uses = append(uses, TrialUse{Check: rec.check, Before: true, After: false, Finding: rec.finding})
		}
	}
	for k, rec := range afterMap {
		if _, ok := beforeMap[k]; !ok {
			uses = append(uses, TrialUse{Check: rec.check, Before: false, After: true, Finding: rec.finding})
		}
	}
	return uses
}

func omitTrialUses(ctx context.Context, loaded inspectionBuild, omitFrom, omitTo string, afterRecs []ruleFindingRecord) ([]TrialUse, []TrialUncertain, error) {
	afterDirect := directImportsAfterOmit(loaded, omitFrom, omitTo)
	reachableFromOmit, err := reachablePackages(ctx, loaded, omitTo)
	if err != nil {
		return nil, nil, err
	}
	uses := []TrialUse{}
	var uncertain []TrialUncertain
	for _, rec := range afterRecs {
		if !isObservedUseCheck(rec.check) || !dependsOnOmit(rec, omitFrom, afterDirect, reachableFromOmit) {
			continue
		}
		uses = append(uses, TrialUse{Check: rec.check, Before: true, After: true, Finding: rec.finding})
		uncertain = append(uncertain, TrialUncertain{
			Check:   rec.check,
			Reason:  uncertainChangedSource,
			Rule:    rec.rule,
			Message: "observed uses remain in the source after hiding the import",
			Fix:     "Change the source and load a new build.",
		})
	}
	return uses, uncertain, nil
}

func directImportsAfterOmit(loaded inspectionBuild, omitFrom, omitTo string) map[string]bool {
	direct := map[string]bool{}
	for _, entry := range loaded.entries {
		if entry.pkg.PkgPath != omitFrom {
			continue
		}
		for _, target := range entry.pkg.Imports {
			if target != nil && target.PkgPath != omitTo {
				direct[target.PkgPath] = true
			}
		}
	}
	return direct
}

func reachablePackages(ctx context.Context, loaded inspectionBuild, start string) (map[string]bool, error) {
	byPath := map[string]*packages.Package{}
	for _, p := range loaded.graph {
		if p != nil && p.ForTest == "" {
			byPath[p.PkgPath] = p
		}
	}
	next := func(path string) []string {
		pkg := byPath[path]
		if pkg == nil {
			return nil
		}
		var steps []string
		for _, imp := range pkg.Imports {
			if imp != nil {
				steps = append(steps, imp.PkgPath)
			}
		}
		return steps
	}
	_, order, err := searchPaths(ctx, start, next, func(s string) string { return s }, func(string) bool { return false })
	if err != nil {
		return nil, err
	}
	visited := make(map[string]bool, len(order))
	for _, p := range order {
		visited[p] = true
	}
	return visited, nil
}

func dependsOnOmit(rec ruleFindingRecord, omitFrom string, afterDirect, reachable map[string]bool) bool {
	if rec.check == checkForbidCallPaths {
		for _, edge := range rec.callPkgs {
			if edge.caller == omitFrom && edge.callee != "" && !afterDirect[edge.callee] && reachable[edge.callee] {
				return true
			}
		}
		return false
	}
	return rec.source == omitFrom && rec.declPkg != "" && !afterDirect[rec.declPkg] && reachable[rec.declPkg]
}

func testFileUncertain(m *model.Model) []TrialUncertain {
	var out []TrialUncertain
	for _, r := range m.Rules {
		if !r.Scope.TestFiles {
			continue
		}
		for _, check := range ruleChecks(r) {
			out = append(out, TrialUncertain{
				Check:   check,
				Reason:  uncertainTestFiles,
				Rule:    r.ID,
				Message: "rule applies to test files, which the production build excludes",
				Fix:     "Load a build with tests, or run the ordinary check.",
			})
		}
	}
	return out
}

func ruleChecks(r model.Rule) []string {
	var checks []string
	if len(r.ForbidImports) > 0 {
		checks = append(checks, checkForbidImports)
	}
	if len(r.ForbidSymbols) > 0 {
		checks = append(checks, checkForbidSymbols)
	}
	if len(r.ForbidReachable) > 0 {
		checks = append(checks, checkForbidReachable)
	}
	if len(r.ForbidCallPaths) > 0 {
		checks = append(checks, checkForbidCallPaths)
	}
	if len(r.ForbidMethods) > 0 {
		checks = append(checks, checkForbidMethods)
	}
	return checks
}

func unresolvedUncertain(unresolved []finding.Finding) []TrialUncertain {
	out := make([]TrialUncertain, 0, len(unresolved))
	for _, f := range unresolved {
		out = append(out, TrialUncertain{
			Check:   checkForbidCallPaths,
			Reason:  uncertainUnresolvedCall,
			Finding: f,
		})
	}
	return out
}

func sortChangedFindings(items []ChangedFinding) []ChangedFinding {
	slices.SortFunc(items, func(a, b ChangedFinding) int {
		return cmp.Or(finding.Compare(a.Before, b.Before), finding.Compare(a.After, b.After))
	})
	return nonNil(slices.Compact(items))
}

func sortTrialUses(items []TrialUse) []TrialUse {
	slices.SortFunc(items, func(a, b TrialUse) int {
		return cmp.Or(
			finding.Compare(a.Finding, b.Finding),
			cmp.Compare(a.Check, b.Check),
			compareBool(a.Before, b.Before),
			compareBool(a.After, b.After),
		)
	})
	return nonNil(slices.Compact(items))
}

func sortTrialUncertain(items []TrialUncertain) []TrialUncertain {
	slices.SortFunc(items, func(a, b TrialUncertain) int {
		return cmp.Or(
			cmp.Compare(a.Check, b.Check),
			cmp.Compare(a.Reason, b.Reason),
			finding.Compare(a.Finding, b.Finding),
		)
	})
	return nonNil(slices.Compact(items))
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case !a:
		return -1
	default:
		return 1
	}
}
