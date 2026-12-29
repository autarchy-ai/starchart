package code

import (
	"context"
	"slices"
)

// Changes of one cycle between two reports.
const (
	cycleExisting = "existing"
	cycleNew      = "new"
	cycleExpanded = "expanded"
	cycleSplit    = "split"
	cycleResolved = "resolved"
)

// Causes of a new or expanded cycle.
const (
	causeCode      = "code"
	causeOwnership = "ownership"
)

// ComponentCycle is a largest set of components in which each component has a path to each other one.
type ComponentCycle struct {
	Members []string `json:"members"`
	// Path starts and ends at the same component. It is one witness and can omit members.
	Path []ComponentEdge `json:"path"`
}

// CycleChange compares one current cycle with the base cycles that share a member with it.
// A nil current cycle means that the base cycle is resolved.
type CycleChange struct {
	Change string `json:"change"`
	// Cause is nil if the cycle is neither new nor expanded.
	Cause   *string          `json:"cause"`
	Base    []ComponentCycle `json:"base"`
	Current *ComponentCycle  `json:"current"`
}

// Regressed reports whether a cycle is new or has a new member.
func (r *ComponentComparison) Regressed() bool {
	return slices.ContainsFunc(r.Cycles, func(c CycleChange) bool { return c.Change == cycleNew || c.Change == cycleExpanded })
}

// componentCycles gives the cycles in the order of their first members.
// The path of each cycle starts with its first edge.
func componentCycles(ctx context.Context, edges []ComponentEdge) ([]ComponentCycle, error) {
	groups, err := groupCyclicEdges(ctx, edges)
	if err != nil {
		return nil, err
	}
	cycles := make([]ComponentCycle, 0, len(groups))
	for _, group := range groups {
		members := map[string]bool{}
		for _, e := range group {
			members[e.Edge.From] = true
		}
		cycles = append(cycles, ComponentCycle{Members: sortedKeys(members), Path: group[0].closedPath()})
	}
	return cycles, nil
}

// closedPath gives the edge and its return path.
func (e ExplainedEdge) closedPath() []ComponentEdge {
	return append([]ComponentEdge{e.Edge}, e.ReturnPath...)
}

// compareCycles classifies each current cycle and each resolved base cycle.
// The edges and the imports are the new ones of the current report.
func compareCycles(ctx context.Context, base, current ComponentInspection, edges []ExplainedEdge, imports []ComponentImport) ([]CycleChange, error) {
	withoutImports, err := componentCycles(ctx, omitImports(current.Edges, imports))
	if err != nil {
		return nil, err
	}
	changes := []CycleChange{}
	for _, cycle := range current.Cycles {
		c := classifyCycle(base.Cycles, cycle)
		if c.Change == cycleNew || c.Change == cycleExpanded {
			c.Current.Path = changedPath(c, edges)
			cause := causeCode
			if inOneCycle(withoutImports, cycle.Members...) {
				cause = causeOwnership
			}
			c.Cause = &cause
		}
		changes = append(changes, c)
	}
	for _, cycle := range base.Cycles {
		if len(sharedCycles(current.Cycles, cycle)) == 0 {
			changes = append(changes, CycleChange{Change: cycleResolved, Base: []ComponentCycle{cycle}})
		}
	}
	return changes, nil
}

func classifyCycle(base []ComponentCycle, current ComponentCycle) CycleChange {
	c := CycleChange{Change: cycleExpanded, Base: sharedCycles(base, current), Current: &current}
	switch {
	case len(c.Base) == 0:
		c.Change = cycleNew
	case !inOneCycle(c.Base, current.Members...):
	case len(c.Base[0].Members) == len(current.Members):
		c.Change = cycleExisting
	default:
		c.Change = cycleSplit
	}
	return c
}

// sharedCycles gives the cycles that have a member of the selected cycle.
func sharedCycles(cycles []ComponentCycle, selected ComponentCycle) []ComponentCycle {
	shared := []ComponentCycle{}
	for _, c := range cycles {
		if slices.ContainsFunc(c.Members, func(id string) bool { return slices.Contains(selected.Members, id) }) {
			shared = append(shared, c)
		}
	}
	return shared
}

// inOneCycle reports whether one cycle has all the components.
func inOneCycle(cycles []ComponentCycle, ids ...string) bool {
	return slices.ContainsFunc(cycles, func(c ComponentCycle) bool {
		return !slices.ContainsFunc(ids, func(id string) bool { return !slices.Contains(c.Members, id) })
	})
}

// changedPath starts with the first new edge that joins two members, if no base cycle has both.
// Without such an edge, one base cycle would have all members.
func changedPath(c CycleChange, edges []ExplainedEdge) []ComponentEdge {
	current := []ComponentCycle{*c.Current}
	i := slices.IndexFunc(edges, func(e ExplainedEdge) bool {
		return inOneCycle(current, e.Edge.From, e.Edge.To) && !inOneCycle(c.Base, e.Edge.From, e.Edge.To)
	})
	return edges[i].closedPath()
}

// omitImports gives the edges that remain without the package pairs.
func omitImports(edges []ComponentEdge, omitted []ComponentImport) []ComponentEdge {
	kept := []ComponentEdge{}
	for _, e := range edges {
		if e.Imports = missing(e.Imports, omitted, importPair); len(e.Imports) > 0 {
			kept = append(kept, e)
		}
	}
	return kept
}
