package code

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/autarchy-ai/starchart/internal/model"
)

// PackageGroup is one candidate boundary derived from production imports.
type PackageGroup struct {
	ID           string             `json:"id"`
	Packages     []GroupMember      `json:"packages"`
	Owners       []string           `json:"owners"`
	UsedBy       []string           `json:"usedBy"`
	Uses         []string           `json:"uses"`
	Imports      []ComponentImport  `json:"imports"`
	Limits       []string           `json:"limits"`
	Alternatives []GroupAlternative `json:"alternatives"`
}

// GroupMember is one production package in a candidate group.
type GroupMember struct {
	Path      string  `json:"path"`
	Directory string  `json:"directory"`
	Component *string `json:"component"`
	Reason    string  `json:"reason"`
}

// GroupAlternative is an importing group that a shared group head can join.
type GroupAlternative struct {
	Join   string   `json:"join"`
	Cycle  []string `json:"cycle"`
	Limits []string `json:"limits"`
}

const (
	reasonRootPackage           = "root-package"
	reasonMainPackage           = "main-package"
	reasonNoImporter            = "no-importer"
	reasonSeveralImporterGroups = "several-importer-groups"
	reasonProgramImporter       = "program-importer"
	reasonOneImporterGroup      = "one-importer-group"
)

type groupAnalysis struct {
	mod         string
	model       *model.Model
	prodPkgs    []InspectionPackage
	prodPaths   []string
	pkgPeers    map[string][]string
	pkgGroup    map[string]string
	pkgReason   map[string]string
	pkgDir      map[string]string
	pkgComp     map[string]string
	pkgUnres    map[string]string
	groups      []PackageGroup
	connections []ComponentEdge
}

func buildImportGroups(ctx context.Context, inventory Inspection, m *model.Model) ([]PackageGroup, []ComponentEdge, []BoundaryDifference, []BoundaryCycle, error) {
	mod := inventory.Scope.Module
	prodPkgs, byPath, prodPaths, err := productionPackages(mod, inventory.Packages, m)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	importers, err := collectImporters(ctx, prodPkgs, byPath, m)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	pkgGroup, pkgReason, err := assignGroups(ctx, mod, prodPaths, byPath, importers)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	connections, within, err := measureBoundaries(ctx, prodPkgs, m, pkgGroup, false)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	pkgDir, pkgComp, pkgUnres, err := productionMetadata(ctx, mod, prodPaths, m)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	ga := &groupAnalysis{
		mod:         mod,
		model:       m,
		prodPkgs:    prodPkgs,
		prodPaths:   prodPaths,
		pkgPeers:    packagePeers(importers),
		pkgGroup:    pkgGroup,
		pkgReason:   pkgReason,
		pkgDir:      pkgDir,
		pkgComp:     pkgComp,
		pkgUnres:    pkgUnres,
		connections: connections,
	}
	groups, err := ga.assembleGroups(ctx, within)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	ga.groups = groups
	differences, cycles, err := compareGroupBoundaries(ctx, ga)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return groups, connections, differences, cycles, nil
}

func productionPackages(mod string, packages []InspectionPackage, m *model.Model) ([]InspectionPackage, map[string]InspectionPackage, []string, error) {
	var prod []InspectionPackage
	byPath := make(map[string]InspectionPackage, len(packages))
	var paths []string
	for _, p := range packages {
		if p.Variant != productionVariant {
			continue
		}
		if m != nil && isTestSupport(m, p.Path) {
			continue
		}
		if p.Path != mod && !strings.HasPrefix(p.Path, mod+"/") {
			return nil, nil, nil, ErrInspectionIncomplete
		}
		prod = append(prod, p)
		byPath[p.Path] = p
		paths = append(paths, p.Path)
	}
	slices.Sort(paths)
	return prod, byPath, paths, nil
}

func collectImporters(ctx context.Context, pkgs []InspectionPackage, byPath map[string]InspectionPackage, m *model.Model) (map[string][]string, error) {
	seen := make(map[string]map[string]bool, len(pkgs))
	for _, p := range pkgs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := addPackageImporters(p, byPath, m, seen); err != nil {
			return nil, err
		}
	}
	importers := make(map[string][]string, len(seen))
	for target, fromSet := range seen {
		importers[target] = slices.Sorted(maps.Keys(fromSet))
	}
	return importers, nil
}

func addPackageImporters(p InspectionPackage, byPath map[string]InspectionPackage, m *model.Model, seen map[string]map[string]bool) error {
	for _, f := range p.Files {
		if err := addFileImporters(p.Path, f, byPath, m, seen); err != nil {
			return err
		}
	}
	return nil
}

func addFileImporters(from string, f InspectionFile, byPath map[string]InspectionPackage, m *model.Model, seen map[string]map[string]bool) error {
	for _, imp := range f.Imports {
		switch imp.Kind {
		case standardImportKind, dependencyImportKind, cgoImportKind:
			continue
		case inspectionMain:
		default:
			return ErrInspectionIncomplete
		}
		if m != nil && isTestSupport(m, imp.Path) {
			continue
		}
		if _, ok := byPath[imp.Path]; !ok || f.Path == nil || imp.Line == nil || imp.Column == nil {
			return ErrInspectionIncomplete
		}
		if seen[imp.Path] == nil {
			seen[imp.Path] = map[string]bool{}
		}
		seen[imp.Path][from] = true
	}
	return nil
}

func assignGroups(ctx context.Context, mod string, paths []string, byPath map[string]InspectionPackage, importers map[string][]string) (map[string]string, map[string]string, error) {
	state := make(map[string]uint8, len(paths))
	groupOf := make(map[string]string, len(paths))
	reasonOf := make(map[string]string, len(paths))
	var visit func(string) (string, error)
	visit = func(pkg string) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if state[pkg] == 1 {
			return "", ErrInspectionIncomplete
		}
		if state[pkg] == 2 {
			return groupOf[pkg], nil
		}
		state[pkg] = 1
		impGroups := map[string]bool{}
		for _, imp := range importers[pkg] {
			g, err := visit(imp)
			if err != nil {
				return "", err
			}
			impGroups[g] = true
		}
		group, reason := classifyPackage(mod, pkg, byPath, impGroups)
		state[pkg] = 2
		groupOf[pkg], reasonOf[pkg] = group, reason
		return group, nil
	}
	for _, pkg := range paths {
		if _, err := visit(pkg); err != nil {
			return nil, nil, err
		}
	}
	return groupOf, reasonOf, nil
}

func classifyPackage(mod, pkg string, byPath map[string]InspectionPackage, impGroups map[string]bool) (string, string) {
	switch {
	case pkg == mod:
		return pkg, reasonRootPackage
	case byPath[pkg].Name == "main":
		return pkg, reasonMainPackage
	case len(impGroups) == 0:
		return pkg, reasonNoImporter
	case len(impGroups) >= 2:
		return pkg, reasonSeveralImporterGroups
	}
	var sole string
	for g := range impGroups {
		sole = g
	}
	if sole == mod || byPath[sole].Name == "main" {
		return pkg, reasonProgramImporter
	}
	return sole, reasonOneImporterGroup
}

func measureBoundaries(ctx context.Context, pkgs []InspectionPackage, m *model.Model, owners map[string]string, ignoreUnowned bool) ([]ComponentEdge, []ComponentEdge, error) {
	cm := newComponentMeasurement(m)
	cm.owners = owners
	cm.ignoreUnowned = ignoreUnowned
	for _, p := range pkgs {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if err := cm.addPackage(p); err != nil {
			return nil, nil, err
		}
	}
	between, within := cm.edges()
	return between, within, nil
}

func productionMetadata(ctx context.Context, mod string, paths []string, m *model.Model) (map[string]string, map[string]string, map[string]string, error) {
	pkgDir := make(map[string]string, len(paths))
	pkgComp := make(map[string]string, len(paths))
	pkgUnres := make(map[string]string, len(paths))
	for _, pkg := range paths {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, err
		}
		dir, comp, unres, err := packageMetadata(mod, pkg, paths, m)
		if err != nil {
			return nil, nil, nil, err
		}
		pkgDir[pkg] = dir
		if comp != "" {
			pkgComp[pkg] = comp
		}
		if unres != "" {
			pkgUnres[pkg] = unres
		}
	}
	return pkgDir, pkgComp, pkgUnres, nil
}

func packageMetadata(mod, pkg string, paths []string, m *model.Model) (dir, comp, unres string, err error) {
	rel := "."
	if pkg != mod {
		rel = strings.TrimPrefix(pkg, mod+"/")
	}
	cand := directoryCandidate(mod, rel, paths)
	if m != nil {
		if layer, found := model.LayerOf(m, pkg); found {
			if owner, owned := componentOwner(m, pkg); owned {
				return layer.Directory, owner.ID, "", nil
			}
			cand = OwnershipCandidate{Directory: layer.Directory, Layer: &layer.ID, Reason: missingComponent}
		}
	}
	reason, conflictErr := candidateConflict(m, pkg, cand)
	if conflictErr != nil {
		return "", "", "", ErrInspectionIncomplete
	}
	return cand.Directory, "", reason, nil
}

func (ga *groupAnalysis) assembleGroups(ctx context.Context, within []ComponentEdge) ([]PackageGroup, error) {
	withinByID := make(map[string][]ComponentImport, len(within))
	for _, e := range within {
		withinByID[e.From] = e.Imports
	}
	membersByGroup := map[string][]GroupMember{}
	ownersByGroup := map[string]map[string]bool{}
	for _, pkg := range ga.prodPaths {
		gID := ga.pkgGroup[pkg]
		member := GroupMember{Path: pkg, Directory: ga.pkgDir[pkg], Reason: ga.pkgReason[pkg]}
		if comp, ok := ga.pkgComp[pkg]; ok {
			member.Component = new(comp)
			if ownersByGroup[gID] == nil {
				ownersByGroup[gID] = map[string]bool{}
			}
			ownersByGroup[gID][comp] = true
		}
		membersByGroup[gID] = append(membersByGroup[gID], member)
	}
	ids := slices.Sorted(maps.Keys(membersByGroup))
	couplings := couplingsByID(componentCouplings(ids, ga.connections))
	steps := edgeStepMap(ga.connections)

	groups := make([]PackageGroup, 0, len(ids))
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c := couplings[id]
		g := PackageGroup{
			ID:           id,
			Packages:     membersByGroup[id],
			Owners:       sortedKeys(ownersByGroup[id]),
			UsedBy:       c.IncomingFrom,
			Uses:         c.OutgoingTo,
			Imports:      nonNilImports(withinByID[id]),
			Limits:       []string{},
			Alternatives: []GroupAlternative{},
		}
		limits, err := ga.packageSetLimits(memberPaths(g.Packages))
		if err != nil {
			return nil, err
		}
		g.Limits = limits
		alts, err := ga.groupAlternatives(ctx, g, membersByGroup, steps)
		if err != nil {
			return nil, err
		}
		g.Alternatives = alts
		groups = append(groups, g)
	}
	return groups, nil
}

func packagePeers(importers map[string][]string) map[string][]string {
	peers := map[string][]string{}
	for to, froms := range importers {
		for _, from := range froms {
			peers[from] = append(peers[from], to)
			peers[to] = append(peers[to], from)
		}
	}
	return peers
}

func memberPaths(members []GroupMember) []string {
	paths := make([]string, len(members))
	for i, m := range members {
		paths[i] = m.Path
	}
	return paths
}

// packageSetLimits evaluates the model limits for declaring all listed
// packages as one component.
func (ga *groupAnalysis) packageSetLimits(paths []string) ([]string, error) {
	set := map[string]bool{}
	owners := map[string]bool{}
	for _, pkg := range paths {
		if reason, ok := ga.pkgUnres[pkg]; ok {
			set[reason] = true
		}
		if comp, ok := ga.pkgComp[pkg]; ok {
			owners[comp] = true
		}
	}
	if len(owners) >= 2 {
		set["several-components"] = true
	}
	if len(paths) >= 2 {
		noCommon, err := commonLayerLimit(ga.mod, ga.model, paths)
		if err != nil {
			return nil, err
		}
		if noCommon {
			set["no-common-layer"] = true
		}
	}
	if ga.hasIsolatedExternalPeer(paths) {
		set["isolated-layer"] = true
	}
	return sortedKeys(set), nil
}

func (ga *groupAnalysis) hasIsolatedExternalPeer(paths []string) bool {
	if ga.model == nil {
		return false
	}
	layer, ok := soleDeclaredLayer(ga.model, paths)
	if !ok || !layer.Isolated {
		return false
	}
	inSet := make(map[string]bool, len(paths))
	for _, pkg := range paths {
		inSet[pkg] = true
	}
	for _, pkg := range paths {
		for _, peer := range ga.pkgPeers[pkg] {
			if inSet[peer] {
				continue
			}
			if other, exists := model.LayerOf(ga.model, peer); exists && other.ID == layer.ID {
				return true
			}
		}
	}
	return false
}

func soleDeclaredLayer(m *model.Model, paths []string) (model.Layer, bool) {
	var found *model.Layer
	for _, pkg := range paths {
		l, ok := model.LayerOf(m, pkg)
		if !ok || (found != nil && found.ID != l.ID) {
			return model.Layer{}, false
		}
		found = &l
	}
	if found == nil {
		return model.Layer{}, false
	}
	return *found, true
}

// commonLayerLimit reports whether a multi-package set cannot sit in one
// valid, non-overlapping layer.
func commonLayerLimit(mod string, m *model.Model, paths []string) (bool, error) {
	declared, unowned := declaredLayerCounts(m, paths)
	if declared >= 2 || (declared == 1 && unowned > 0) {
		return true, nil
	}
	if declared == 1 {
		return false, nil
	}
	common := longestCommonDir(mod, paths)
	if common == "" {
		return true, nil
	}
	version := 2
	if m != nil {
		version = m.Version
	}
	valid, err := model.ValidLayerDirectory(version, common)
	if err != nil {
		return false, ErrInspectionIncomplete
	}
	if !valid {
		return true, nil
	}
	return overlapsDeclaredLayer(m, common), nil
}

func declaredLayerCounts(m *model.Model, paths []string) (declared, unowned int) {
	if m == nil {
		return 0, len(paths)
	}
	layers := map[string]bool{}
	for _, pkg := range paths {
		if l, ok := model.LayerOf(m, pkg); ok {
			layers[l.ID] = true
		} else {
			unowned++
		}
	}
	return len(layers), unowned
}

func overlapsDeclaredLayer(m *model.Model, dir string) bool {
	if m == nil {
		return false
	}
	return slices.ContainsFunc(m.Layers, func(l model.Layer) bool {
		return model.Within(l.Directory, dir) || model.Within(dir, l.Directory)
	})
}

func longestCommonDir(mod string, paths []string) string {
	var prefix []string
	for i, pkg := range paths {
		rel, ok := strings.CutPrefix(pkg, mod+"/")
		if !ok {
			return ""
		}
		parts := strings.Split(rel, "/")
		if i == 0 {
			prefix = parts
			continue
		}
		limit := min(len(prefix), len(parts))
		match := 0
		for match < limit && prefix[match] == parts[match] {
			match++
		}
		prefix = prefix[:match]
		if len(prefix) == 0 {
			return ""
		}
	}
	return strings.Join(prefix, "/")
}

func (ga *groupAnalysis) groupAlternatives(ctx context.Context, g PackageGroup, membersByGroup map[string][]GroupMember, steps map[InspectionSelector][]InspectionStep) ([]GroupAlternative, error) {
	headReason, headComp := ga.pkgReason[g.ID], ga.pkgComp[g.ID]
	if headComp != "" || (headReason != reasonSeveralImporterGroups && headReason != reasonProgramImporter) {
		return []GroupAlternative{}, nil
	}
	alts := make([]GroupAlternative, 0, len(g.UsedBy))
	for _, join := range g.UsedBy {
		cycle, err := alternativeCycle(ctx, steps, join, g.ID)
		if err != nil {
			return nil, err
		}
		joined := combinedMemberPaths(g.Packages, membersByGroup[join])
		limits, err := ga.packageSetLimits(joined)
		if err != nil {
			return nil, err
		}
		alts = append(alts, GroupAlternative{Join: join, Cycle: cycle, Limits: limits})
	}
	return alts, nil
}

func combinedMemberPaths(a, b []GroupMember) []string {
	paths := make([]string, 0, len(a)+len(b))
	for _, m := range a {
		paths = append(paths, m.Path)
	}
	for _, m := range b {
		paths = append(paths, m.Path)
	}
	return paths
}

func alternativeCycle(ctx context.Context, steps map[InspectionSelector][]InspectionStep, join, head string) ([]string, error) {
	from := InspectionSelector{Path: join}
	to := InspectionSelector{Path: head}
	found := false
	next := func(p InspectionSelector) []InspectionStep {
		all := steps[p]
		if p != from {
			return all
		}
		filtered := make([]InspectionStep, 0, len(all))
		for _, s := range all {
			if s.To.Path != head {
				filtered = append(filtered, s)
			}
		}
		return filtered
	}
	previous, _, err := searchInspectionPaths(ctx, from, next, func(p InspectionSelector) bool {
		found = p == to
		return found
	})
	if err != nil {
		return nil, err
	}
	if !found {
		return []string{}, nil
	}
	pathSteps, _, err := reconstructInspectionPath(ctx, previous, from, to)
	if err != nil {
		return nil, err
	}
	nodes := make([]string, 0, len(pathSteps)+1)
	nodes = append(nodes, join)
	for _, s := range pathSteps {
		nodes = append(nodes, s.To.Path)
	}
	return nodes, nil
}

func edgeStepMap(graph []ComponentEdge) map[InspectionSelector][]InspectionStep {
	steps := map[InspectionSelector][]InspectionStep{}
	for _, e := range graph {
		from := InspectionSelector{Path: e.From}
		steps[from] = append(steps[from], InspectionStep{To: InspectionEndpoint{Path: e.To}})
	}
	return steps
}

func sortedKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return []string{}
	}
	return slices.Sorted(maps.Keys(m))
}

func nonNilImports(s []ComponentImport) []ComponentImport {
	if len(s) == 0 {
		return []ComponentImport{}
	}
	return s
}

func compareGroupDifferences(a, b BoundaryDifference) int {
	return cmp.Or(cmp.Compare(a.Basis, b.Basis), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
}

func compareGroupCycles(a, b BoundaryCycle) int {
	return cmp.Or(cmp.Compare(a.Basis, b.Basis), slices.Compare(a.Join, b.Join))
}
