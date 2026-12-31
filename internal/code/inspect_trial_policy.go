package code

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/autarchy-ai/starchart/internal/model"
)

// A PolicyEntry is one value of a model field that permits or forbids a dependency.
type PolicyEntry struct {
	// Field is the path of the field in the model format.
	Field string `json:"field"`
	// ID is the layer, component or rule. It is empty for a field of the model.
	ID    string `json:"id"`
	Value string `json:"value"`
}

type policyList []PolicyEntry

func (l *policyList) add(field, id string, values ...string) {
	for _, value := range values {
		*l = append(*l, PolicyEntry{Field: field, ID: id, Value: value})
	}
}

// addSelector adds a selector list of a scope. A scope without the list
// applies to each value, which "*" shows when the other model has the list.
func (l *policyList) addSelector(field, id string, values, other []string) {
	if len(values) == 0 && len(other) > 0 {
		values = []string{"*"}
	}
	l.add(field, id, values...)
}

// addExceptions adds the parts that the rule does not restrict.
func (l *policyList) addExceptions(r model.Rule) {
	l.add("rules.except_components", r.ID, r.ExceptComponents...)
	l.add("rules.except_packages", r.ID, r.ExceptPackages...)
	l.add("rules.except_test_components", r.ID, r.ExceptTestComponents...)
	l.add("rules.permit_packages", r.ID, r.PermitPackages...)
}

func (l *policyList) sorted() []PolicyEntry {
	slices.SortFunc(*l, func(a, b PolicyEntry) int {
		return cmp.Or(cmp.Compare(a.Field, b.Field), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Value, b.Value))
	})
	return *l
}

func ruleOf(m *model.Model, id string) (model.Rule, bool) {
	i := slices.IndexFunc(m.Rules, func(r model.Rule) bool { return r.ID == id })
	if i < 0 {
		return model.Rule{}, false
	}
	return m.Rules[i], true
}

// permissions gives the sorted entries of m that permit a dependency. An
// exception is a permission only when both models have its rule.
func permissions(m, other *model.Model) []PolicyEntry {
	var l policyList
	for _, layer := range m.Layers {
		l.add("layers.directory", layer.ID, layer.Directory)
		l.add(model.FieldUses, layer.ID, layer.Uses...)
		for _, external := range layer.External {
			l.add(model.FieldExternal, layer.ID, external.Path)
		}
	}
	for _, component := range m.Components {
		l.add(model.FieldDependsOn, component.ID, component.DependsOn...)
		l.add(model.FieldModules, component.ID, component.Modules...)
	}
	l.add(model.FieldTestModules, "", m.TestModules...)
	for _, rule := range m.Rules {
		if _, shared := ruleOf(other, rule.ID); shared {
			l.addExceptions(rule)
		}
	}
	return l.sorted()
}

// restrictions gives the sorted entries of m that forbid a dependency or
// apply a rule to more code. A false value restricts nothing and has no entry.
// A rule that other does not have is complete here, with its exceptions.
func restrictions(m, other *model.Model) []PolicyEntry {
	var l policyList
	for _, layer := range m.Layers {
		if layer.Isolated {
			l.add("layers.isolated", layer.ID, strconv.FormatBool(true))
		}
	}
	for _, rule := range m.Rules {
		otherRule, shared := ruleOf(other, rule.ID)
		if !shared {
			l.addExceptions(rule)
		}
		l.addSelector("rules.scope.layers", rule.ID, rule.Scope.Layers, otherRule.Scope.Layers)
		l.addSelector("rules.scope.components", rule.ID, rule.Scope.Components, otherRule.Scope.Components)
		l.addSelector("rules.scope.packages", rule.ID, rule.Scope.Packages, otherRule.Scope.Packages)
		if rule.Scope.TestFiles {
			l.add("rules.scope.test_files", rule.ID, strconv.FormatBool(true))
		}
		l.add("rules.forbid_imports", rule.ID, rule.ForbidImports...)
		l.add("rules.forbid_symbols", rule.ID, rule.ForbidSymbols...)
		l.add("rules.forbid_reachable", rule.ID, rule.ForbidReachable...)
		l.add("rules.forbid_call_paths", rule.ID, rule.ForbidCallPaths...)
		for _, method := range rule.ForbidMethods {
			l.add("rules.forbid_methods", rule.ID, method.String())
		}
	}
	return l.sorted()
}

func policyChanges(current, proposed []PolicyEntry) PolicyChanges {
	entry := func(e PolicyEntry) PolicyEntry { return e }
	return PolicyChanges{Added: missing(proposed, current, entry), Removed: missing(current, proposed, entry)}
}
