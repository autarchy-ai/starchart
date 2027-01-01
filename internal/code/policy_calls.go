package code

import (
	"context"
	"fmt"
	"go/types"
	"strings"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

const unresolvedFix = "Examine the runtime target, because the check cannot follow this use."

// checkCallPaths reports one shortest path of direct calls from source to each
// first function reached in a package that a rule forbids, and records any
// unresolved call uses along the searched functions.
func (c *activeChecker) checkCallPaths(ctx context.Context, source InspectionSelector, rules []model.Rule) error {
	for _, r := range rules {
		if len(r.ForbidCallPaths) == 0 {
			continue
		}
		if err := c.checkCallPathRule(ctx, source, r); err != nil {
			return err
		}
	}
	return nil
}

func (c *activeChecker) checkCallPathRule(ctx context.Context, source InspectionSelector, r model.Rule) error {
	if c.calls.untyped[source] {
		if !c.tolerant {
			return ErrInspectionIncomplete
		}
		c.addUntyped(checkForbidCallPaths, r.ID, source.Path)
	}
	c.addUnresolved(r, c.calls.unresolvedByPkg[source])
	incomplete := false
	next := func(fn *types.Func) []functionUse {
		return c.nextCallSteps(fn, source, r, &incomplete)
	}
	previous, reached, err := searchPaths(ctx, nil, next, callee, func(*types.Func) bool { return incomplete })
	if err != nil {
		return err
	}
	if incomplete {
		return ErrInspectionIncomplete
	}
	for _, target := range reached[1:] {
		sel, ok := c.funcSelector(target)
		if !ok || sel == source || !prohibits(r, r.ForbidCallPaths, sel.Path) {
			continue
		}
		if err := c.reportCallPath(ctx, r, previous, source, target); err != nil {
			return err
		}
	}
	return nil
}

// nextCallSteps returns the outgoing direct calls of fn that can continue the
// search for r from source. A nil fn represents all direct calls in source.
func (c *activeChecker) nextCallSteps(fn *types.Func, source InspectionSelector, r model.Rule, incomplete *bool) []functionUse {
	if fn == nil {
		return c.filterCalls(c.calls.directByPkg[source], source)
	}
	sel, ok := c.funcSelector(fn)
	if !ok || sel == source || !r.Scope.TestFiles && !c.production(sel) {
		return nil
	}
	if matchesAny(r.PermitPackages, sel.Path) || prohibits(r, r.ForbidCallPaths, sel.Path) {
		return nil
	}
	if c.calls.untyped[sel] {
		if !c.tolerant {
			*incomplete = true
			return nil
		}
		c.addUntyped(checkForbidCallPaths, r.ID, sel.Path)
	}
	c.addUnresolved(r, c.calls.unresolvedByCaller[fn])
	return c.filterCalls(c.calls.callees[fn], source)
}

// filterCalls keeps direct calls whose target is a module package other than source.
func (c *activeChecker) filterCalls(uses []functionUse, source InspectionSelector) []functionUse {
	var kept []functionUse
	for _, u := range uses {
		if sel, ok := c.funcSelector(u.callee); ok && sel != source {
			kept = append(kept, u)
		}
	}
	return kept
}

// funcSelector maps a function's package object to its module source selector.
func (c *activeChecker) funcSelector(fn *types.Func) (InspectionSelector, bool) {
	if fn == nil {
		return InspectionSelector{}, false
	}
	pkg := c.calls.packages[fn.Pkg()]
	if pkg == nil {
		return InspectionSelector{}, false
	}
	sel, ok := c.evidence.sources[pkg]
	return sel, ok
}

// reportCallPath adds a finding for the shortest call path from source to target.
func (c *activeChecker) reportCallPath(ctx context.Context, r model.Rule, previous map[*types.Func]predecessor[*types.Func, functionUse], source InspectionSelector, target *types.Func) error {
	steps, _, err := reconstructInspectionPath(ctx, previous, nil, target)
	if err != nil {
		return err
	}
	var path strings.Builder
	path.WriteString("call path " + formatCaller(source.Path, steps[0].call.From))
	callPkgs := make([]callPkgEdge, 0, len(steps))
	callerPkg := source.Path
	for _, s := range steps {
		calleePkg := s.call.Callee.Package.Path
		callPkgs = append(callPkgs, callPkgEdge{caller: callerPkg, callee: calleePkg})
		callerPkg = calleePkg
		_, _ = fmt.Fprintf(&path, " -> %s at %s:%d:%d", formatDeclaration(s.call.Callee), s.call.Site.File, s.call.Site.Line, s.call.Site.Column)
	}
	last := steps[len(steps)-1].call.Callee
	c.recordFinding(ruleFindingRecord{
		check:    checkForbidCallPaths,
		rule:     r.ID,
		source:   source.Path,
		target:   formatDeclaration(last),
		callPkgs: callPkgs,
		finding:  ruleFinding(r, File{Name: steps[0].call.Site.File}, steps[0].call.Site.Line, path.String()),
	})
	return nil
}

// addUnresolved records unresolved dynamic-call and value uses for rule r.
func (c *activeChecker) addUnresolved(r model.Rule, uses []functionUse) {
	for _, u := range uses {
		site := u.call.Site
		var msg string
		if u.call.Callee != nil {
			msg = fmt.Sprintf("unresolved %s of %s at %s:%d:%d", u.call.Use, formatDeclaration(u.call.Callee), site.File, site.Line, site.Column)
		} else {
			msg = fmt.Sprintf("unresolved %s at %s:%d:%d", u.call.Use, site.File, site.Line, site.Column)
		}
		c.unresolved = append(c.unresolved, finding.Finding{
			Location: location(File{Name: site.File}, site.Line),
			Rule:     r.ID,
			Message:  msg,
			Fix:      unresolvedFix,
		})
	}
}

func formatNamed(pkg string, receiver *string, name string) string {
	if receiver != nil {
		return pkg + "." + *receiver + "." + name
	}
	return pkg + "." + name
}

func formatDeclaration(d *InspectionDeclaration) string {
	return formatNamed(d.Package.Path, d.Receiver, d.Name)
}

func formatCaller(source string, from InspectionFrom) string {
	if from.Name == nil {
		return source
	}
	return formatNamed(source, from.Receiver, *from.Name)
}
