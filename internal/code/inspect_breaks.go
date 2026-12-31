package code

import (
	"cmp"
	"context"
	"slices"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

// BreakSelection identifies one component or the endpoints of one dependency.
type BreakSelection struct {
	Component *string `json:"component"`
	From      *string `json:"from"`
	To        *string `json:"to"`
}

// ComponentBreaks compares sets of imports on one production build.
type ComponentBreaks struct {
	Query       string            `json:"query"`
	Version     string            `json:"version"`
	Scope       InspectionScope   `json:"scope"`
	Gaps        []string          `json:"gaps"`
	TestSupport []string          `json:"testSupport"`
	Selection   BreakSelection    `json:"selection"`
	Unevaluated []string          `json:"unevaluated"`
	Search      BreakSearch       `json:"search"`
	Findings    []finding.Finding `json:"findings"`
	Path        []ComponentEdge   `json:"path"`
	Omissions   []SingleOmission  `json:"omissions"`
	Options     []BreakOption     `json:"options"`
}

// BreakSearch records the stopping conditions of the search.
type BreakSearch struct {
	Examined    int  `json:"examined"`
	Limit       int  `json:"limit"`
	OptionLimit int  `json:"optionLimit"`
	Complete    bool `json:"complete"`
}

// SingleOmission shows a surviving path when one package pair is insufficient.
type SingleOmission struct {
	Omitted   ComponentImport `json:"omitted"`
	Breaks    bool            `json:"breaks"`
	Remaining []ComponentEdge `json:"remaining"`
}

// BreakOption gives the cost in pairs and sites and the effects of one trial.
type BreakOption struct {
	Pairs    int              `json:"pairs"`
	Sites    int              `json:"sites"`
	Remove   []ComponentEdge  `json:"remove"`
	Cycles   []ComponentCycle `json:"cycles"`
	Findings FindingChanges   `json:"findings"`
}

// BreakComponents loads the production build once to compare possible omissions.
func BreakComponents(ctx context.Context, dir string, m *model.Model, s BreakSelection) (ComponentBreaks, error) {
	if len(m.Components) == 0 {
		return ComponentBreaks{}, ErrComponentsEmpty
	}
	if err := s.validate(m); err != nil {
		return ComponentBreaks{}, err
	}
	build, err := Inspect(ctx, dir, false)
	if err != nil {
		return ComponentBreaks{}, err
	}
	return breakComponents(ctx, build, m, s)
}

func (s BreakSelection) validate(m *model.Model) error {
	if s.Component != nil && s.From == nil && s.To == nil {
		return checkComponentIDs(m, *s.Component)
	}
	if s.Component == nil && s.From != nil && s.To != nil {
		return checkComponentIDs(m, *s.From, *s.To)
	}
	return ErrComponentUnknown
}

func breakComponents(ctx context.Context, b Inspection, m *model.Model, s BreakSelection) (ComponentBreaks, error) {
	var selected componentPair
	if s.From != nil {
		selected = componentPair{*s.From, *s.To}
	}
	before, err := measureTrial(ctx, b, m, selected)
	if err != nil {
		return ComponentBreaks{}, err
	}
	edges := before.report.Edges
	r := ComponentBreaks{Query: "component-breaks", Version: "1", Scope: b.Scope, Gaps: []string{}, TestSupport: before.report.TestSupport, Selection: s, Unevaluated: unevaluatedChecks(), Findings: before.findings, Options: []BreakOption{}}
	if r.Findings == nil {
		r.Findings = []finding.Finding{}
	}
	if r.Path, err = s.path(ctx, edges); err != nil {
		return ComponentBreaks{}, err
	}
	if r.Omissions, err = s.omissions(ctx, edges, r.Path); err != nil {
		return ComponentBreaks{}, err
	}
	sets, stats, err := s.search(ctx, edges)
	if err != nil {
		return ComponentBreaks{}, err
	}
	r.Search = stats
	for _, set := range sets {
		option, err := before.option(ctx, set)
		if err != nil {
			return ComponentBreaks{}, err
		}
		r.Options = append(r.Options, option)
	}
	return r, nil
}

func (v *trialView) option(ctx context.Context, set breakSet) (BreakOption, error) {
	var trial Trial
	for _, i := range set.indexes {
		for _, imp := range v.report.Edges[i].Imports {
			trial.Omit = append(trial.Omit, PackagePair{imp.From, imp.To})
		}
	}
	r, err := v.compare(ctx, trial)
	if err != nil {
		return BreakOption{}, err
	}
	o := BreakOption{Pairs: set.pairs, Sites: set.sites, Remove: r.Edges.Removed, Findings: r.Findings, Cycles: []ComponentCycle{}}
	for _, c := range r.Cycles {
		if c.Current != nil {
			o.Cycles = append(o.Cycles, *c.Current)
		}
	}
	return o, nil
}

// path returns an empty list when the selection no longer shares a cycle.
func (s BreakSelection) path(ctx context.Context, edges []ComponentEdge) ([]ComponentEdge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.Component == nil {
		w, err := witnessCycle(ctx, edges, componentPair{*s.From, *s.To})
		if !w.Found {
			return []ComponentEdge{}, err
		}
		return slices.Concat(w.ForwardPath, w.ReturnPath), nil
	}
	var outgoing []ComponentEdge
	for _, e := range edges {
		if e.From == *s.Component {
			outgoing = append(outgoing, e)
		}
	}
	explained, err := explainEdges(ctx, edges, outgoing)
	if err != nil {
		return nil, err
	}
	best := []ComponentEdge{}
	for _, e := range explained {
		if len(e.ReturnPath) > 0 && (len(best) == 0 || 1+len(e.ReturnPath) < len(best)) {
			best = e.closedPath()
		}
	}
	return best, nil
}

func (s BreakSelection) omissions(ctx context.Context, edges, path []ComponentEdge) ([]SingleOmission, error) {
	out := []SingleOmission{}
	seen := map[componentPair]bool{}
	for _, e := range path {
		if seen[edgePair(e)] {
			continue
		}
		seen[edgePair(e)] = true
		for _, imp := range e.Imports {
			remaining, err := s.path(ctx, omitImports(edges, []ComponentImport{imp}))
			if err != nil {
				return nil, err
			}
			for i := range remaining {
				remaining[i].Imports = remaining[i].Imports[:1]
			}
			out = append(out, SingleOmission{Omitted: imp, Breaks: len(remaining) == 0, Remaining: remaining})
		}
	}
	return out, nil
}

// A breakSet removes whole dependencies. Indexes refer to the sorted original edges.
type breakSet struct {
	indexes      []int
	pairs, sites int
}

func compareSets(a, b breakSet) int {
	return cmp.Or(cmp.Compare(a.pairs, b.pairs), cmp.Compare(a.sites, b.sites), slices.Compare(a.indexes, b.indexes))
}

func (set breakSet) extend(i int, e ComponentEdge) breakSet {
	at, _ := slices.BinarySearch(set.indexes, i)
	set.indexes = slices.Insert(slices.Clone(set.indexes), at, i)
	set.pairs += len(e.Imports)
	for _, p := range e.Imports {
		set.sites += len(p.Sites)
	}
	return set
}

func (set breakSet) contains(other breakSet) bool {
	for _, i := range other.indexes {
		if _, ok := slices.BinarySearch(set.indexes, i); !ok {
			return false
		}
	}
	return true
}

func (set breakSet) remaining(edges []ComponentEdge) []ComponentEdge {
	kept := make([]ComponentEdge, 0, len(edges)-len(set.indexes))
	start := 0
	for _, i := range set.indexes {
		kept = append(kept, edges[start:i]...)
		start = i + 1
	}
	return append(kept, edges[start:]...)
}

// search branches only on the current witness. Every solution must remove
// one of its edges. Each extension increases the pair count, so equal sets
// meet in the queue before either can be examined.
func (s BreakSelection) search(ctx context.Context, edges []ComponentEdge) ([]breakSet, BreakSearch, error) {
	stats := BreakSearch{Limit: 1000, OptionLimit: 10}
	index := make(map[componentPair]int, len(edges))
	for i, e := range edges {
		index[edgePair(e)] = i
	}
	var options []breakSet
	queue := []breakSet{{}}
	for len(queue) > 0 && stats.Examined < stats.Limit && len(options) < stats.OptionLimit {
		set := queue[0]
		queue = queue[1:]
		stats.Examined++
		if slices.ContainsFunc(options, set.contains) {
			continue
		}
		path, err := s.path(ctx, set.remaining(edges))
		if err != nil {
			return nil, stats, err
		}
		if len(path) == 0 {
			if len(set.indexes) > 0 {
				options = append(options, set)
			}
			continue
		}
		queue = set.enqueue(queue, path, index)
	}
	stats.Complete = len(queue) == 0
	return options, stats, nil
}

func (set breakSet) enqueue(queue []breakSet, path []ComponentEdge, index map[componentPair]int) []breakSet {
	for _, e := range path {
		next := set.extend(index[edgePair(e)], e)
		if at, found := slices.BinarySearchFunc(queue, next, compareSets); !found {
			queue = slices.Insert(queue, at, next)
		}
	}
	return queue
}
