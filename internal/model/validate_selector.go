package model

import (
	"fmt"
	"slices"
	"strings"

	"golang.org/x/mod/module"
)

// checkScope checks the selectors and the exceptions of a rule. Version 1
// accepts a rule that applies to no package.
func (v *validator) checkScope(r Rule, layers map[string]bool) {
	defects := len(v.findings)
	for _, id := range r.Scope.Layers {
		if !layers[id] {
			v.addf("rule %q names unknown layer %q", r.ID, id)
		}
	}
	for _, id := range slices.Concat(r.Scope.Components, r.ExceptComponents, r.ExceptTestComponents) {
		if _, ok := v.component(id); !ok {
			v.addf("rule %q names unknown component %q", r.ID, id)
		}
	}
	v.checkRulePatterns(r, "scope.packages", r.Scope.Packages)
	v.checkRulePatterns(r, "except_packages", r.ExceptPackages)
	if len(r.ExceptTestComponents) > 0 && !r.Scope.TestFiles {
		v.addf("rule %q has except_test_components, but its test_files value is false", r.ID)
	}
	if v.model.Version > 1 && len(v.findings) == defects {
		v.checkSelection(r)
	}
}

// checkRulePatterns checks patterns that can match only packages of the module.
func (v *validator) checkRulePatterns(r Rule, field string, patterns []string) {
	for _, p := range patterns {
		what := fmt.Sprintf("%s pattern %q of rule %q", field, p, r.ID)
		if strings.Contains(strings.TrimSuffix(p, "/..."), ellipsis) {
			v.addf("%s is not an import path in module %q", what, v.model.Module)
			continue
		}
		v.checkPackagePattern(what, p)
	}
}

// A selector is one entry of a scope with the package patterns that it selects.
type selector struct {
	entry    string
	patterns []string
}

// checkSelection reports each scope entry that no package can meet together
// with the other lists, and each entry that the rule always excludes.
func (v *validator) checkSelection(r Rule) {
	lists := v.selectors(r.Scope)
	excluded := v.exclusions(r)
	for i, list := range lists {
		others := slices.Delete(slices.Clone(lists), i, i+1)
		for _, s := range list {
			common := s.patterns
			for _, other := range others {
				common = intersect(common, other)
			}
			switch {
			case len(common) == 0:
				v.addf("scope entry %q of rule %q has no package in common with the other selectors", s.entry, r.ID)
			// Separate exclusions cannot cover a subtree together, so one
			// exclusion must cover each selected pattern.
			case !slices.ContainsFunc(common, func(p string) bool { return !coveredBy(excluded, p) }):
				v.addf("rule %q never applies to scope entry %q, because its exceptions or its test_files value exclude each package", r.ID, s.entry)
			}
		}
	}
}

// exclusions returns the patterns of the packages that the rule never checks.
// All files of a test support package are test code.
func (v *validator) exclusions(r Rule) []string {
	excluded := slices.Clone(r.ExceptPackages)
	for _, id := range r.ExceptComponents {
		c, _ := v.component(id)
		excluded = append(excluded, c.Packages...)
	}
	if !r.Scope.TestFiles {
		return append(excluded, v.model.TestSupport...)
	}
	support := []selector{{patterns: v.model.TestSupport}}
	for _, id := range r.ExceptTestComponents {
		c, _ := v.component(id)
		excluded = append(excluded, intersect(c.Packages, support)...)
	}
	return excluded
}

// selectors returns the lists of the scope that have an entry.
func (v *validator) selectors(s Scope) [][]selector {
	var layers, components, packages []selector
	for _, l := range v.model.Layers {
		if slices.Contains(s.Layers, l.ID) {
			layers = append(layers, selector{l.ID, []string{layerPattern(v.model.Module, l)}})
		}
	}
	for _, id := range s.Components {
		c, _ := v.component(id)
		components = append(components, selector{id, c.Packages})
	}
	for _, p := range s.Packages {
		packages = append(packages, selector{p, []string{p}})
	}
	return slices.DeleteFunc([][]selector{layers, components, packages}, func(l []selector) bool { return len(l) == 0 })
}

// layerPattern returns the pattern for the packages that LayerOf gives to l.
func layerPattern(mod string, l Layer) string {
	if l.Directory == "." {
		return mod
	}
	return mod + "/" + l.Directory + "/..."
}

// intersect returns the packages that both sides select. Of two patterns that
// overlap, one contains the other.
func intersect(patterns []string, list []selector) []string {
	var common []string
	for _, a := range patterns {
		for _, s := range list {
			for _, b := range s.patterns {
				if covers(a, b) {
					common = append(common, b)
				} else if covers(b, a) {
					common = append(common, a)
				}
			}
		}
	}
	return common
}

// checkPermits checks that each permission changes a prohibition of the rule
// and that no prohibition becomes empty. A path can go through each package of
// the module, so a path prohibition does not need to include the permission.
func (v *validator) checkPermits(r Rule) {
	var valid []string
	for _, p := range r.PermitPackages {
		base := strings.TrimSuffix(p, "/...")
		if module.CheckImportPath(base) != nil || strings.Contains(base, ellipsis) {
			v.addf("rule %q has invalid permit_packages pattern %q", r.ID, p)
			continue
		}
		valid = append(valid, p)
		prohibited := slices.ContainsFunc(r.ForbidImports, func(f string) bool { return overlap(p, f) })
		hasPaths := len(r.ForbidReachable) > 0 || len(r.ForbidCallPaths) > 0
		if !prohibited && (!hasPaths || !overlap(p, v.model.Module+"/...")) {
			v.addf("rule %q permits %q, which it does not prohibit", r.ID, p)
		}
	}
	prohibitions := slices.Concat(r.ForbidImports, r.ForbidReachable, r.ForbidCallPaths)
	slices.Sort(prohibitions)
	for _, f := range slices.Compact(prohibitions) {
		if coveredBy(valid, f) {
			v.addf("rule %q permits all of its prohibited pattern %q", r.ID, f)
		}
	}
}

// covers reports whether pattern a matches each path that pattern b matches.
func covers(a, b string) bool {
	base, subtree := strings.CutSuffix(a, "/...")
	return a == b || subtree && Within(strings.TrimSuffix(b, "/..."), base)
}

func coveredBy(patterns []string, p string) bool {
	return slices.ContainsFunc(patterns, func(a string) bool { return covers(a, p) })
}

// overlap reports whether two package patterns can match the same package.
func overlap(a, b string) bool { return covers(a, b) || covers(b, a) }
