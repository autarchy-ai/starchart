package code

import (
	"context"
	"fmt"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

// ActiveResult holds the findings and the unresolved call uses of CheckActive.
type ActiveResult struct {
	Findings   []finding.Finding
	Unresolved []finding.Finding
}

// CheckActive checks the import path, call path and method prohibitions of the
// model against the one Go build that the environment selects. A Graph cannot
// prove a path, because it can join files from different ports. A model
// without these prohibitions needs no load. Incomplete evidence gives an
// error and no findings.
func CheckActive(ctx context.Context, dir string, m *model.Model) (ActiveResult, error) {
	return checkActiveWithLoader(ctx, dir, m, load)
}

func checkActiveWithLoader(ctx context.Context, dir string, m *model.Model, query inspectionLoader) (ActiveResult, error) {
	active := *m
	active.Rules = slices.DeleteFunc(slices.Clone(m.Rules), func(r model.Rule) bool {
		return len(r.ForbidReachable) == 0 && len(r.ForbidCallPaths) == 0 && len(r.ForbidMethods) == 0
	})
	if len(active.Rules) == 0 {
		return ActiveResult{}, nil
	}
	tests := slices.ContainsFunc(active.Rules, func(r model.Rule) bool { return r.Scope.TestFiles })
	evidence := inspectionEvidence{sources: make(map[*packages.Package]InspectionSelector)}
	build, err := loadInspection(ctx, dir, tests, false, query, &evidence)
	if err != nil {
		return ActiveResult{}, err
	}
	graph, err := buildInspectionPathGraph(ctx, &evidence, tests)
	if err != nil {
		return ActiveResult{}, err
	}
	var calls *callGraph
	if slices.ContainsFunc(active.Rules, func(r model.Rule) bool { return len(r.ForbidCallPaths) > 0 }) {
		if calls, err = build.callGraph(ctx); err != nil {
			return ActiveResult{}, err
		}
	}
	c := activeChecker{model: &active, build: build, graph: graph, evidence: &evidence, calls: calls}
	if err = c.run(ctx); err != nil {
		return ActiveResult{}, err
	}
	return ActiveResult{Findings: c.findings, Unresolved: finding.Sort(c.unresolved)}, nil
}

func (c *activeChecker) run(ctx context.Context) error {
	if err := c.selectMethods(ctx); err != nil {
		return err
	}
	for _, entry := range c.build.entries {
		if err := c.checkEntry(ctx, entry); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (c *activeChecker) checkEntry(ctx context.Context, entry inspectedPackage) error {
	source := c.evidence.sources[entry.pkg]
	rules := c.sourceRules(source)
	if err := c.checkReachable(ctx, source, rules); err != nil {
		return err
	}
	if err := c.checkCallPaths(ctx, source, rules); err != nil {
		return err
	}
	return c.checkMethods(ctx, entry, rules)
}

// callPkgEdge records the caller and callee package paths of one call step.
type callPkgEdge struct {
	caller string
	callee string
}

// ruleFindingRecord keeps rule metadata alongside a finding for trial comparison.
type ruleFindingRecord struct {
	check    string
	rule     string
	source   string
	target   string
	column   int
	declPkg  string
	callPkgs []callPkgEdge
	finding  finding.Finding
}

// activeChecker applies the rule scopes of a checker to one Go build.
type activeChecker struct {
	checker

	build      inspectionBuild
	graph      inspectionPathGraph
	evidence   *inspectionEvidence
	calls      *callGraph
	tolerant   bool
	records    []ruleFindingRecord
	unresolved []finding.Finding
	untyped    []TrialUncertain
	// methods are the different forbidden methods, and targets maps each
	// declaration of one of them to its index.
	methods []model.Method
	targets map[types.Object]int
}

func (c *activeChecker) recordFinding(rec ruleFindingRecord) {
	c.add(rec.finding)
	if c.tolerant {
		c.records = append(c.records, rec)
	}
}

func (c *activeChecker) addUntyped(check, ruleID, pkgPath string) {
	c.untyped = append(c.untyped, TrialUncertain{
		Check:   check,
		Reason:  uncertainUntypedSource,
		Rule:    ruleID,
		Message: fmt.Sprintf("package %q has a file without typed syntax", pkgPath),
		Fix:     "Examine the file.",
	})
}

// sourceRules returns the rules that apply to the files of one package
// variant. Only a production variant outside test support is production
// code. The files of an external test belong to the package that they test.
func (c *activeChecker) sourceRules(source InspectionSelector) []model.Rule {
	pkg := source.Path
	if source.Variant == externalVariant {
		pkg = source.ForTest
	}
	layer, ok := model.LayerOf(c.model, pkg)
	if !ok {
		return nil
	}
	owner, _ := componentOwner(c.model, pkg)
	return c.rules(pkg, layer, owner, !c.production(source))
}

func (c *activeChecker) production(p InspectionSelector) bool {
	return p.Variant == productionVariant && !isTestSupport(c.model, p.Path)
}

// checkReachable reports one shortest path from source to each package that
// a rule forbids. Each rule needs its own search, because its test scope and
// its permitted packages limit the paths.
func (c *activeChecker) checkReachable(ctx context.Context, source InspectionSelector, rules []model.Rule) error {
	for _, r := range rules {
		if len(r.ForbidReachable) == 0 {
			continue
		}
		previous, reached, err := c.searchModule(ctx, source, r)
		if err != nil {
			return err
		}
		for _, target := range reached {
			if !prohibits(r, r.ForbidReachable, target.Path) {
				continue
			}
			if err := c.reportPath(ctx, r, previous, source, target); err != nil {
				return err
			}
		}
	}
	return nil
}

// searchModule returns the packages of the module that source reaches through
// one or more imports. Without tests, only production code imports a package.
// A path does not go through a package that the rule permits.
func (c *activeChecker) searchModule(ctx context.Context, source InspectionSelector, r model.Rule) (map[InspectionSelector]inspectionPredecessor, []InspectionSelector, error) {
	next := func(p InspectionSelector) []InspectionStep {
		if !r.Scope.TestFiles && !c.production(p) || p != source && matchesAny(r.PermitPackages, p.Path) {
			return nil
		}
		return c.graph.edges[p]
	}
	previous, order, err := searchInspectionPaths(ctx, source, next, func(InspectionSelector) bool { return false })
	if err != nil {
		return nil, nil, err
	}
	return previous, slices.DeleteFunc(order[1:], func(p InspectionSelector) bool { return !c.graph.sources[p] }), nil
}

// reportPath adds a finding for the path from source to the forbidden target.
func (c *activeChecker) reportPath(ctx context.Context, r model.Rule, previous map[InspectionSelector]inspectionPredecessor, source, target InspectionSelector) error {
	steps, _, err := reconstructInspectionPath(ctx, previous, source, target)
	if err != nil {
		return err
	}
	var path strings.Builder
	path.WriteString("path " + source.Path)
	for _, s := range steps {
		_, _ = fmt.Fprintf(&path, " -> %s at %s:%d:%d", s.To.Path, s.File, s.Line, s.Column)
	}
	c.recordFinding(ruleFindingRecord{
		check:   checkForbidReachable,
		rule:    r.ID,
		source:  source.Path,
		target:  target.Path,
		finding: ruleFinding(r, File{Name: steps[0].File}, steps[0].Line, path.String()),
	})
	return nil
}

// selectMethods finds the declarations of the forbidden methods in every
// package variant of the build. A method without a declaration has no use.
func (c *activeChecker) selectMethods(ctx context.Context) error {
	for _, r := range c.model.Rules {
		c.methods = append(c.methods, r.ForbidMethods...)
	}
	slices.SortFunc(c.methods, func(a, b model.Method) int { return strings.Compare(a.String(), b.String()) })
	c.methods = slices.Compact(c.methods)
	c.targets = make(map[types.Object]int)
	for _, p := range c.build.graph {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := c.selectPackageMethods(p); err != nil {
			return err
		}
	}
	return nil
}

func (c *activeChecker) selectPackageMethods(p *packages.Package) error {
	for i, m := range c.methods {
		if p.PkgPath != m.Package {
			continue
		}
		if p.IllTyped || p.Types == nil {
			return ErrInspectionIncomplete
		}
		if obj, _ := semanticMethod(p.Types, selectorCandidate{path: m.Package, receiver: m.Receiver, name: m.Name}); obj != nil {
			c.targets[semanticOrigin(obj)] = i
		}
	}
	return nil
}

// checkMethods reports each use of a forbidden method in the files of one
// package variant.
func (c *activeChecker) checkMethods(ctx context.Context, entry inspectedPackage, rules []model.Rule) error {
	if !slices.ContainsFunc(rules, func(r model.Rule) bool { return len(r.ForbidMethods) > 0 }) {
		return nil
	}
	if err := semanticPackage(entry.pkg); err != nil {
		return err
	}
	uses := make([]InspectionSymbolResult, len(c.methods))
	typed, err := c.build.scanReferences(ctx, entry, c.targets, uses)
	if err != nil {
		return err
	}
	if !typed {
		if !c.tolerant {
			return ErrInspectionIncomplete
		}
		c.recordUntypedMethods(rules, entry.pkg.PkgPath)
	}
	c.recordMethodUses(entry.pkg.PkgPath, rules, uses)
	return nil
}

func (c *activeChecker) recordUntypedMethods(rules []model.Rule, pkgPath string) {
	for _, r := range rules {
		if len(r.ForbidMethods) > 0 {
			c.addUntyped(checkForbidMethods, r.ID, pkgPath)
		}
	}
}

func (c *activeChecker) recordMethodUses(pkgPath string, rules []model.Rule, uses []InspectionSymbolResult) {
	for i, m := range c.methods {
		for _, r := range rules {
			if !slices.Contains(r.ForbidMethods, m) {
				continue
			}
			for _, use := range uses[i].References {
				what := fmt.Sprintf("use of %s at %s:%d:%d", m, use.Site.File, use.Site.Line, use.Site.Column)
				c.recordFinding(ruleFindingRecord{
					check:   checkForbidMethods,
					rule:    r.ID,
					source:  pkgPath,
					target:  m.String(),
					column:  use.Site.Column,
					declPkg: m.Package,
					finding: ruleFinding(r, File{Name: use.Site.File}, use.Site.Line, what),
				})
			}
		}
	}
}
