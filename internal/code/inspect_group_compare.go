package code

import (
	"cmp"
	"context"
	"maps"
	"slices"
)

// BoundaryDifference compares import groups against directory or component boundaries.
type BoundaryDifference struct {
	Basis   string            `json:"basis"`
	Kind    string            `json:"kind"`
	ID      string            `json:"id"`
	Parts   []string          `json:"parts"`
	Imports []ComponentImport `json:"imports"`
}

// BoundaryCycle reports connected cyclic edges between boundaries and alternatives.
type BoundaryCycle struct {
	Basis       string          `json:"basis"`
	Join        []string        `json:"join"`
	JoinLimits  []string        `json:"joinLimits"`
	Divide      []string        `json:"divide"`
	Connections []ComponentEdge `json:"connections"`
}

func compareGroupBoundaries(ctx context.Context, ga *groupAnalysis) ([]BoundaryDifference, []BoundaryCycle, error) {
	dirBetween, dirWithin, err := measureBoundaries(ctx, ga.prodPkgs, ga.model, ga.pkgDir, false)
	if err != nil {
		return nil, nil, err
	}
	diffs := basisDifferences("directory", ga.groups, ga.pkgGroup, ga.pkgDir, dirWithin)
	cycles, err := basisCycles(ctx, ga, "directory", dirBetween, ga.pkgDir)
	if err != nil {
		return nil, nil, err
	}
	if ga.model != nil {
		_, compWithin, err := measureBoundaries(ctx, ga.prodPkgs, ga.model, ga.pkgComp, true)
		if err != nil {
			return nil, nil, err
		}
		diffs = append(diffs, basisDifferences("component", ga.groups, ga.pkgGroup, ga.pkgComp, compWithin)...)
		compCycleOwners := componentCycleBoundaries(ga)
		compBetween, _, err := measureBoundaries(ctx, ga.prodPkgs, ga.model, compCycleOwners, false)
		if err != nil {
			return nil, nil, err
		}
		compCycles, err := basisCycles(ctx, ga, "component", compBetween, compCycleOwners)
		if err != nil {
			return nil, nil, err
		}
		cycles = append(cycles, compCycles...)
	}
	slices.SortFunc(diffs, compareGroupDifferences)
	slices.SortFunc(cycles, compareGroupCycles)
	return diffs, cycles, nil
}

func componentCycleBoundaries(ga *groupAnalysis) map[string]string {
	groupSoleOwner := make(map[string]string, len(ga.groups))
	for _, g := range ga.groups {
		if len(g.Owners) == 1 {
			groupSoleOwner[g.ID] = g.Owners[0]
		}
	}
	owners := make(map[string]string, len(ga.prodPaths))
	for _, pkg := range ga.prodPaths {
		switch {
		case ga.pkgComp[pkg] != "":
			owners[pkg] = ga.pkgComp[pkg]
		case pkg == ga.mod:
			owners[pkg] = "."
		case groupSoleOwner[ga.pkgGroup[pkg]] != "":
			owners[pkg] = groupSoleOwner[ga.pkgGroup[pkg]]
		default:
			owners[pkg] = ga.pkgGroup[pkg]
		}
	}
	return owners
}

func basisDifferences(basis string, groups []PackageGroup, pkgGroup, pkgBoundary map[string]string, boundaryWithin []ComponentEdge) []BoundaryDifference {
	diffs := []BoundaryDifference{}
	boundaryGroups := map[string]map[string]bool{}
	for _, g := range groups {
		parts := map[string]bool{}
		for _, member := range g.Packages {
			b, ok := pkgBoundary[member.Path]
			if !ok {
				continue
			}
			parts[b] = true
			if boundaryGroups[b] == nil {
				boundaryGroups[b] = map[string]bool{}
			}
			boundaryGroups[b][g.ID] = true
		}
		if len(parts) >= 2 {
			diffs = append(diffs, BoundaryDifference{
				Basis:   basis,
				Kind:    "group-spans",
				ID:      g.ID,
				Parts:   sortedKeys(parts),
				Imports: crossBoundaryImports(g.Imports, pkgBoundary),
			})
		}
	}
	withinByBoundary := make(map[string][]ComponentImport, len(boundaryWithin))
	for _, e := range boundaryWithin {
		withinByBoundary[e.From] = e.Imports
	}
	for _, b := range slices.Sorted(maps.Keys(boundaryGroups)) {
		if len(boundaryGroups[b]) >= 2 {
			diffs = append(diffs, BoundaryDifference{
				Basis:   basis,
				Kind:    "boundary-splits",
				ID:      b,
				Parts:   sortedKeys(boundaryGroups[b]),
				Imports: crossBoundaryImports(withinByBoundary[b], pkgGroup),
			})
		}
	}
	return diffs
}

func crossBoundaryImports(imports []ComponentImport, boundary map[string]string) []ComponentImport {
	out := []ComponentImport{}
	for _, imp := range imports {
		fromB, okFrom := boundary[imp.From]
		toB, okTo := boundary[imp.To]
		if okFrom && okTo && fromB != toB {
			out = append(out, imp)
		}
	}
	return out
}

func basisCycles(ctx context.Context, ga *groupAnalysis, basis string, edges []ComponentEdge, pkgBoundary map[string]string) ([]BoundaryCycle, error) {
	components, err := groupCyclicEdges(ctx, edges)
	if err != nil {
		return nil, err
	}
	cycles := make([]BoundaryCycle, 0, len(components))
	for _, explained := range components {
		compEdges := make([]ComponentEdge, 0, len(explained))
		for _, e := range explained {
			compEdges = append(compEdges, e.Edge)
		}
		cycle, err := buildBoundaryCycle(ga, basis, compEdges, pkgBoundary)
		if err != nil {
			return nil, err
		}
		cycles = append(cycles, cycle)
	}
	return cycles, nil
}

func buildBoundaryCycle(ga *groupAnalysis, basis string, compEdges []ComponentEdge, pkgBoundary map[string]string) (BoundaryCycle, error) {
	slices.SortFunc(compEdges, func(a, b ComponentEdge) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To))
	})
	joinSet := map[string]bool{}
	divideSet := map[string]bool{}
	for _, e := range compEdges {
		joinSet[e.From] = true
		joinSet[e.To] = true
		for _, imp := range e.Imports {
			divideSet[ga.pkgGroup[imp.From]] = true
			divideSet[ga.pkgGroup[imp.To]] = true
		}
	}
	var joinedPaths []string
	for _, pkg := range ga.prodPaths {
		if joinSet[pkgBoundary[pkg]] {
			joinedPaths = append(joinedPaths, pkg)
		}
	}
	joinLimits, err := ga.packageSetLimits(joinedPaths)
	if err != nil {
		return BoundaryCycle{}, err
	}
	return BoundaryCycle{
		Basis:       basis,
		Join:        sortedKeys(joinSet),
		JoinLimits:  joinLimits,
		Divide:      sortedKeys(divideSet),
		Connections: compEdges,
	}, nil
}

// groupCyclicEdges gives the edges of each set of mutually reachable boundaries.
// Each edge has its return path and keeps its order.
func groupCyclicEdges(ctx context.Context, edges []ComponentEdge) ([][]ExplainedEdge, error) {
	explained, err := explainEdges(ctx, edges, edges)
	if err != nil {
		return nil, err
	}
	explained = slices.DeleteFunc(explained, func(e ExplainedEdge) bool { return len(e.ReturnPath) == 0 })
	nodes, pairs := map[string]bool{}, make([]componentPair, 0, len(explained))
	for _, e := range explained {
		nodes[e.Edge.From], nodes[e.Edge.To] = true, true
		pairs = append(pairs, edgePair(e.Edge))
	}
	sets := connectedSets(sortedKeys(nodes), pairs)
	setOf := make(map[string]int, len(nodes))
	for i, set := range sets {
		for _, node := range set {
			setOf[node] = i
		}
	}
	grouped := make([][]ExplainedEdge, len(sets))
	for _, e := range explained {
		id := setOf[e.Edge.From]
		grouped[id] = append(grouped[id], e)
	}
	return grouped, nil
}
