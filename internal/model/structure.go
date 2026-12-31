package model

import (
	"slices"
	"strings"
)

// SameStructure reports whether two models differ only in their order and
// their descriptive text: names, descriptions, technologies, reasons and fix
// messages. The order of a list has no meaning, and an omitted list is the
// same as an empty list. A repeated item counts each time.
func (m *Model) SameStructure(other *Model) bool {
	return m.Version == other.Version &&
		m.Module == other.Module &&
		sameElement(m.System, other.System) &&
		sameItems(m.People, other.People, elementKey, sameElement) &&
		sameItems(m.ExternalSystems, other.ExternalSystems, elementKey, sameElement) &&
		sameItems(m.Relationships, other.Relationships, relationshipKey, sameRelationship) &&
		sameItems(m.Containers, other.Containers, containerKey, sameContainer) &&
		sameItems(m.Layers, other.Layers, layerKey, sameLayer) &&
		sameItems(m.Components, other.Components, componentKey, sameComponent) &&
		sameStrings(m.TestModules, other.TestModules) &&
		sameStrings(m.TestSupport, other.TestSupport) &&
		sameItems(m.Rules, other.Rules, ruleKey, sameRule) &&
		sameItems(m.APIConfigurations, other.APIConfigurations, apiConfigurationKey, sameAPIConfiguration)
}

// sameItems pairs the items of two lists in the order of their keys, and
// reports whether each pair is the same.
func sameItems[E any](a, b []E, key func(E) string, same func(x, y E) bool) bool {
	byKey := func(x, y E) int { return strings.Compare(key(x), key(y)) }
	return slices.EqualFunc(
		slices.SortedStableFunc(slices.Values(a), byKey),
		slices.SortedStableFunc(slices.Values(b), byKey),
		same,
	)
}

func sameStrings(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

func elementKey(e Element) string { return e.ID }

func sameElement(a, b Element) bool { return a.ID == b.ID }

// relationshipKey joins the endpoints with a space, which no identifier has.
func relationshipKey(r Relationship) string { return r.From + " " + r.To }

func sameRelationship(a, b Relationship) bool { return a.From == b.From && a.To == b.To }

func containerKey(c Container) string { return c.ID }

func sameContainer(a, b Container) bool { return a.ID == b.ID }

func layerKey(l Layer) string { return l.ID }

func sameLayer(a, b Layer) bool {
	return a.ID == b.ID &&
		a.Directory == b.Directory &&
		a.Isolated == b.Isolated &&
		sameStrings(a.Uses, b.Uses) &&
		sameItems(a.External, b.External, externalKey, sameExternal)
}

func externalKey(e External) string { return e.Path }

func sameExternal(a, b External) bool { return a.Path == b.Path }

func componentKey(c Component) string { return c.ID }

func sameComponent(a, b Component) bool {
	return a.ID == b.ID &&
		sameStrings(a.Containers, b.Containers) &&
		sameStrings(a.Packages, b.Packages) &&
		sameStrings(a.DependsOn, b.DependsOn) &&
		sameStrings(a.Modules, b.Modules)
}

func ruleKey(r Rule) string { return r.ID }

func sameRule(a, b Rule) bool {
	return a.ID == b.ID &&
		a.Scope.TestFiles == b.Scope.TestFiles &&
		sameStrings(a.Scope.Layers, b.Scope.Layers) &&
		sameStrings(a.Scope.Components, b.Scope.Components) &&
		sameStrings(a.Scope.Packages, b.Scope.Packages) &&
		sameStrings(a.ForbidImports, b.ForbidImports) &&
		sameStrings(a.ForbidSymbols, b.ForbidSymbols) &&
		sameStrings(a.ForbidReachable, b.ForbidReachable) &&
		sameStrings(a.ForbidCallPaths, b.ForbidCallPaths) &&
		sameItems(a.ForbidMethods, b.ForbidMethods, Method.String, sameMethod) &&
		sameStrings(a.PermitPackages, b.PermitPackages) &&
		sameStrings(a.ExceptComponents, b.ExceptComponents) &&
		sameStrings(a.ExceptPackages, b.ExceptPackages) &&
		sameStrings(a.ExceptTestComponents, b.ExceptTestComponents)
}

func sameMethod(a, b Method) bool { return a == b }

func apiConfigurationKey(c APIConfiguration) string { return c.ID }

func sameAPIConfiguration(a, b APIConfiguration) bool {
	return a.ID == b.ID && a.GOOS == b.GOOS && a.GOARCH == b.GOARCH && sameStrings(a.Tags, b.Tags)
}
