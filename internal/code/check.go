package code

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

// Check compares the code with the model. The findings about the model
// itself name location, the path of the model file.
func Check(m *model.Model, location string, g Graph) []finding.Finding {
	return finding.Sort(checkGraph(m, location, g).findings)
}

// checkGraph returns the checker after each check of the code.
func checkGraph(m *model.Model, location string, g Graph) *checker {
	c := &checker{model: m, graph: g, location: location}
	c.checkModule()
	for _, name := range g.Unread {
		c.add(finding.Finding{
			Location: name,
			Rule:     finding.UnreadPath,
			Message:  "the check cannot read this path, so the model does not apply to it",
			Fix:      "Remove the build constraint or the cgo code, or make the directory readable.",
		})
	}
	c.checkOwners()
	for _, p := range g.Packages {
		c.checkPackage(p)
	}
	c.checkUnused()
	return c
}

// checker collects the findings of one comparison of the code with the model.
type checker struct {
	model    *model.Model
	graph    Graph
	location string
	findings []finding.Finding
	// denied are the imports in findings that need a permission.
	denied []deniedImport
}

// A deniedImport is an import with the missing permissions that can allow it.
// For a test file, the test module entry replaces the other external entries.
type deniedImport struct {
	finding finding.Finding
	site    ImportSite
	entries []PolicyEntry
}

func (c *checker) add(f finding.Finding) {
	c.findings = append(c.findings, f)
}

// deny adds the finding of an import and records the missing permissions.
func (c *checker) deny(found finding.Finding, f File, imp Import, entries ...PolicyEntry) {
	c.add(found)
	c.denied = append(c.denied, deniedImport{found, ImportSite{Path: imp.Path, File: f.Name, Line: imp.Line, Test: f.Test}, entries})
}

func (c *checker) checkModule() {
	if c.graph.Module != c.model.Module {
		c.add(finding.Finding{
			Location: c.location,
			Rule:     finding.ModulePath,
			Message:  fmt.Sprintf("the model describes module %q, but the go.mod file states %q", c.model.Module, c.graph.Module),
			Fix:      "Make the module path of the model and of the go.mod file the same.",
		})
	}
}

// checkOwners reports packages that no component owns, once the model has
// components, and component patterns that match no package.
func (c *checker) checkOwners() {
	if len(c.model.Components) == 0 {
		return
	}
	for _, p := range c.graph.Packages {
		c.checkOwner(p.Path)
	}
	for _, comp := range c.model.Components {
		for _, pattern := range comp.Packages {
			if !slices.ContainsFunc(c.graph.Packages, func(p Package) bool { return model.MatchPattern(pattern, p.Path) }) {
				c.add(finding.Finding{
					Location: c.location,
					Rule:     finding.UnknownPackage,
					Message:  fmt.Sprintf("component %q owns %q, but the code has no such package", comp.ID, pattern),
					Fix:      "Write the package, or remove it from the component in a design step.",
				})
			}
		}
	}
}

// checkOwner reports a package that no component owns, once the model has components.
func (c *checker) checkOwner(pkg string) {
	if _, ok := componentOwner(c.model, pkg); ok || len(c.model.Components) == 0 {
		return
	}
	c.add(finding.Finding{
		Location: c.location,
		Rule:     finding.Owner,
		Message:  fmt.Sprintf("package %q has no component", pkg),
		Fix:      "Add the package to the packages of a component in a design step.",
	})
}

// checkPackage checks the layer of a package and the files inside that layer.
func (c *checker) checkPackage(p Package) {
	layer, ok := model.LayerOf(c.model, p.Path)
	if !ok {
		if len(p.Files) > 0 {
			c.add(finding.Finding{
				Location: p.Files[0].Name,
				Rule:     finding.Layer,
				Message:  fmt.Sprintf("package %q sits in no layer directory", p.Path),
				Fix:      "Move the package into the directory of a layer, or add a layer for it in a design step.",
			})
		}
		return
	}
	owner, _ := componentOwner(c.model, p.Path)
	support := isTestSupport(c.model, p.Path)
	for _, f := range p.Files {
		c.checkFile(p.Path, layer, owner, support, f)
	}
}

// checkFile checks the imports and symbols of one file of pkg in layer.
func (c *checker) checkFile(pkg string, layer model.Layer, owner *model.Component, support bool, f File) {
	rules := c.rules(pkg, layer, owner, f.Test || support)
	for _, imp := range f.Imports {
		switch {
		case imp.Module == c.graph.Module:
			c.checkInternal(layer, owner, support, f, imp)
		case imp.Module != "":
			c.checkExternal(layer, owner, f, imp)
		}
		for _, r := range rules {
			if prohibits(r, r.ForbidImports, imp.Path) {
				c.add(ruleFinding(r, f, imp.Line, "import of "+strconv.Quote(imp.Path)))
			}
		}
	}
	for _, s := range f.Symbols {
		for _, r := range rules {
			if slices.Contains(r.ForbidSymbols, s.Name) {
				c.add(ruleFinding(r, f, s.Line, "use of "+s.Name))
			}
		}
	}
}

// checkInternal checks an import of another package of the module.
func (c *checker) checkInternal(layer model.Layer, owner *model.Component, support bool, f File, imp Import) {
	target, ok := model.LayerOf(c.model, imp.Path)
	if ok && target.ID != layer.ID && !slices.Contains(layer.Uses, target.ID) {
		c.deny(finding.Finding{
			Location: location(f, imp.Line),
			Rule:     finding.LayerUse,
			Message:  fmt.Sprintf("layer %q imports %q of layer %q, which it does not use", layer.ID, imp.Path, target.ID),
			Fix:      fmt.Sprintf("Use a package of a layer that %q uses, or add %q to its uses in a design step.", layer.ID, target.ID),
		}, f, imp, PolicyEntry{Field: model.FieldUses, ID: layer.ID, Value: target.ID})
	}
	if isTestSupport(c.model, imp.Path) && !f.Test && !support {
		c.add(finding.Finding{
			Location: location(f, imp.Line),
			Rule:     finding.TestSupport,
			Message:  fmt.Sprintf("a non-test file imports the test support package %q", imp.Path),
			Fix:      "Import test support packages only from test files.",
		})
	}
	// The component dependencies describe production code only.
	if f.Test {
		return
	}
	targetOwner, ok := componentOwner(c.model, imp.Path)
	if owner == nil || !ok || targetOwner.ID == owner.ID || slices.Contains(owner.DependsOn, targetOwner.ID) {
		return
	}
	c.deny(finding.Finding{
		Location: location(f, imp.Line),
		Rule:     finding.ComponentDependency,
		Message:  fmt.Sprintf("component %q imports %q of component %q, but the model does not list that dependency", owner.ID, imp.Path, targetOwner.ID),
		Fix:      fmt.Sprintf("Use a component that %q depends on, or add the dependency in a design step.", owner.ID),
	}, f, imp, PolicyEntry{Field: model.FieldDependsOn, ID: owner.ID, Value: targetOwner.ID})
}

// checkExternal checks an import of a package of another module.
func (c *checker) checkExternal(layer model.Layer, owner *model.Component, f File, imp Import) {
	if f.Test && slices.Contains(c.model.TestModules, imp.Module) {
		return
	}
	allowed := slices.ContainsFunc(layer.External, func(e model.External) bool {
		return model.MatchExternal(e.Path, imp.Path, imp.Module)
	})
	missingModule := owner != nil && !slices.Contains(owner.Modules, imp.Module)
	if allowed && !missingModule {
		return
	}
	var entries []PolicyEntry
	if !allowed {
		entries = append(entries, PolicyEntry{Field: model.FieldExternal, ID: layer.ID, Value: imp.Path})
	}
	if missingModule {
		entries = append(entries, PolicyEntry{Field: model.FieldModules, ID: owner.ID, Value: imp.Module})
	}
	if f.Test {
		entries = append(entries, PolicyEntry{Field: model.FieldTestModules, ID: "", Value: imp.Module})
	}
	found := finding.Finding{
		Location: location(f, imp.Line),
		Rule:     finding.External,
		Message:  fmt.Sprintf("layer %q imports %q from module %q, which no external entry of the layer allows", layer.ID, imp.Path, imp.Module),
		Fix:      "Add an external entry with a reason to the layer in a design step, or remove the import.",
	}
	if allowed {
		found.Rule = finding.ComponentModule
		found.Message = fmt.Sprintf("component %q imports %q from module %q, which the component does not list", owner.ID, imp.Path, imp.Module)
		found.Fix = fmt.Sprintf("Add module %q to the modules of component %q in a design step.", imp.Module, owner.ID)
	}
	c.deny(found, f, imp, entries...)
}

// checkUnused reports each component dependency and external entry that no
// import uses. A different module path or an unread path can hide a use, so
// these conditions give no finding here.
func (c *checker) checkUnused() {
	if c.graph.Module != c.model.Module || len(c.graph.Unread) > 0 {
		return
	}
	u := usedDependencies{components: make(map[[2]string]bool), external: make(map[string][]Import)}
	for _, p := range c.graph.Packages {
		u.add(c.model, p)
	}
	for _, comp := range c.model.Components {
		for _, target := range comp.DependsOn {
			if !u.components[[2]string{comp.ID, target}] {
				c.addUnused(fmt.Sprintf("component %q lists %q in depends_on, but no production file of the component imports it", comp.ID, target))
			}
		}
	}
	for _, layer := range c.model.Layers {
		for _, e := range layer.External {
			if !slices.ContainsFunc(u.external[layer.ID], func(imp Import) bool { return model.MatchExternal(e.Path, imp.Path, imp.Module) }) {
				c.addUnused(fmt.Sprintf("layer %q lists %q in external, but no package of the layer imports it", layer.ID, e.Path))
			}
		}
	}
}

func (c *checker) addUnused(message string) {
	c.add(finding.Finding{
		Location: c.location,
		Rule:     finding.UnusedDependency,
		Message:  message,
		Fix:      "Remove the entry in a design step, or add the import that it permits.",
	})
}

// usedDependencies are the imports that can use an entry of the model.
type usedDependencies struct {
	// components has the source and target component of each import in a
	// production file.
	components map[[2]string]bool
	// external maps a layer to its imports from other modules.
	external map[string][]Import
}

func (u usedDependencies) add(m *model.Model, p Package) {
	layer, _ := model.LayerOf(m, p.Path)
	owner, owned := componentOwner(m, p.Path)
	for _, f := range p.Files {
		for _, imp := range f.Imports {
			if imp.Module != m.Module {
				if imp.Module != "" {
					u.external[layer.ID] = append(u.external[layer.ID], imp)
				}
				continue
			}
			if target, ok := componentOwner(m, imp.Path); ok && owned && !f.Test {
				u.components[[2]string{owner.ID, target.ID}] = true
			}
		}
	}
}

// rules returns the rules that apply to a file of pkg in layer. A test file,
// or any file of a test support package, gets only the rules that apply to
// tests.
func (c *checker) rules(pkg string, layer model.Layer, owner *model.Component, test bool) []model.Rule {
	// No component has an empty identifier.
	var component string
	if owner != nil {
		component = owner.ID
	}
	var rules []model.Rule
	for _, r := range c.model.Rules {
		if test && (!r.Scope.TestFiles || slices.Contains(r.ExceptTestComponents, component)) {
			continue
		}
		if slices.Contains(r.ExceptComponents, component) || matchesAny(r.ExceptPackages, pkg) {
			continue
		}
		if selects(r.Scope, pkg, layer.ID, component) {
			rules = append(rules, r)
		}
	}
	return rules
}

// selects reports whether pkg matches each list of the scope that has an entry.
func selects(s model.Scope, pkg, layer, component string) bool {
	return (len(s.Layers) == 0 || slices.Contains(s.Layers, layer)) &&
		(len(s.Components) == 0 || slices.Contains(s.Components, component)) &&
		(len(s.Packages) == 0 || matchesAny(s.Packages, pkg))
}

// prohibits reports whether the patterns of a prohibition of r match pkg and
// the rule does not permit it.
func prohibits(r model.Rule, patterns []string, pkg string) bool {
	return matchesAny(patterns, pkg) && !matchesAny(r.PermitPackages, pkg)
}

func matchesAny(patterns []string, pkg string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool { return model.MatchPattern(pattern, pkg) })
}

// componentOwner returns the component whose package patterns match pkg.
func componentOwner(m *model.Model, pkg string) (*model.Component, bool) {
	for i := range m.Components {
		comp := &m.Components[i]
		if matchesAny(comp.Packages, pkg) {
			return comp, true
		}
	}
	return nil, false
}

// isTestSupport reports whether pkg exists only for tests.
func isTestSupport(m *model.Model, pkg string) bool {
	return matchesAny(m.TestSupport, pkg)
}

func ruleFinding(r model.Rule, f File, line int, what string) finding.Finding {
	return finding.Finding{
		Location: location(f, line),
		Rule:     r.ID,
		Message:  fmt.Sprintf("%s breaks the rule: %s", what, strings.TrimSpace(r.Description)),
		Fix:      strings.TrimSpace(r.Fix),
	}
}

func location(f File, line int) string {
	return f.Name + ":" + strconv.Itoa(line)
}
