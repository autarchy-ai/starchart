package code

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/autarchy-ai/starchart/internal/model"
)

func breakFixture() (Inspection, *model.Model) {
	return trialBuild("p/client>p/store", "p/jobs>p/store", "p/store>p/types", "p/store>p/queue", "p/queue>p/types", "p/a>p/b", "p/b>p/c", "p/lone>p/types"), trialModel("api=client,jobs,types", "store=store", "queue=queue", "left=a,c", "right=b", "lone=lone")
}

func TestBreaksOptions(t *testing.T) {
	build, m := breakFixture()
	for _, sel := range []BreakSelection{{Component: new("api")}, {From: new("api"), To: new("store")}} {
		r, err := breakComponents(t.Context(), build, m, sel)
		if err != nil {
			t.Fatal(err)
		}
		if !r.Search.Complete || len(r.Options) != 3 || len(r.Omissions) != 3 || len(r.Findings) == 0 {
			t.Fatalf("report %+v", r)
		}
		checkBreakOptions(t, r)
	}
	orig, modelCopy := breakFixture()
	wantDiff(t, "model", modelCopy, m)
	wantDiff(t, "build", orig, build)
}

func checkBreakOptions(t *testing.T, r ComponentBreaks) {
	t.Helper()
	for i, o := range r.Omissions {
		want := "api>store store>api"
		if i == 2 {
			want = "api>store store>queue queue>api"
		}
		if o.Breaks || edgeNames(o.Remaining) != want || o.Remaining[0].Imports[0].From == o.Omitted.From {
			t.Errorf("omission %d: %+v", i, o)
		}
	}
	for i, edges := range []string{"api>store", "queue>api store>api", "store>api store>queue"} {
		o := r.Options[i]
		if o.Pairs != 2 || o.Sites != 2 || edgeNames(o.Remove) != edges {
			t.Errorf("option %d: %+v", i, o)
		}
		wantDiff(t, "disjoint", []string{"left", "right"}, o.Cycles[0].Members)
		if len(o.Cycles) != 1 {
			t.Error(o.Cycles)
		}
	}
	if len(r.Options[0].Findings.Removed) != 2 {
		t.Error(r.Options[0])
	}
}

func TestBreaksReproduce(t *testing.T) {
	build, m := breakFixture()
	r, err := breakComponents(t.Context(), build, m, BreakSelection{Component: new("api")})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range r.Options {
		trial := Trial{From: "api", To: "store"}
		for _, e := range o.Remove {
			for _, p := range e.Imports {
				trial.Omit = append(trial.Omit, PackagePair{p.From, p.To})
			}
		}
		slices.Reverse(trial.Omit)
		replay := runTrial(t, build, m, trial)
		if replay.Version != "5" || replay.Cycle.After.Found {
			t.Fatal(replay)
		}
		wantDiff(t, "pairs", replay.Imports.Removed, replay.Assumption.Pairs)
		wantDiff(t, "remove", o.Remove, replay.Edges.Removed)
		wantDiff(t, "findings", o.Findings, replay.Findings)
		wantDiff(t, "cycle", o.Cycles[0], *replay.Cycles[0].Current)
		trial.Omit = trial.Omit[:1]
		if !runTrial(t, build, m, trial).Cycle.After.Found {
			t.Error("one pair broke cycle")
		}
		trial.Omit = append(trial.Omit, PackagePair{"absent", "other"})
		checkTrialError(t, "stale", build, m, trial, ErrPackageImport)
	}
}

func TestBreaksSelection(t *testing.T) {
	build, m := breakFixture()
	for _, sel := range []BreakSelection{{Component: new("lone")}, {From: new("lone"), To: new("api")}} {
		r, err := breakComponents(t.Context(), build, m, sel)
		if err != nil || r.Search.Examined != 1 || !r.Search.Complete || len(r.Options)+len(r.Omissions)+len(r.Path) != 0 {
			t.Error(r, err)
		}
	}
	_, err := breakComponents(t.Context(), build, m, BreakSelection{From: new("api"), To: new("lone")})
	if !errors.Is(err, ErrComponentEdge) {
		t.Error(err)
	}
	for _, id := range []string{"unknown", ""} {
		_, err = BreakComponents(t.Context(), "missing", m, BreakSelection{Component: new(id)})
		if !errors.Is(err, ErrComponentUnknown) {
			t.Error(err)
		}
	}
	_, err = BreakComponents(t.Context(), "missing", &model.Model{}, BreakSelection{})
	if !errors.Is(err, ErrComponentsEmpty) {
		t.Error(err)
	}
}

func TestBreaksIncompleteBuild(t *testing.T) {
	for i := range 6 {
		b, m := breakFixture()
		switch i {
		case 0:
			b.Scope.GoVersion = nil
		case 1:
			b.Scope.GOOS = nil
		case 2:
			b.Scope.GOARCH = nil
		case 3:
			b.Scope.Tags = nil
		case 4:
			b.Scope.Cgo = nil
		case 5:
			b.Gaps = []string{"missing"}
		}
		if _, err := breakComponents(t.Context(), b, m, BreakSelection{Component: new("api")}); err == nil {
			t.Error(i)
		}
	}
}

func TestBreaksCanceled(t *testing.T) {
	b, m := breakFixture()
	for i := 1; i < 5000; i++ {
		ctx := &checkpointContext{remaining: i, done: make(chan struct{})}
		r, err := breakComponents(ctx, b, m, BreakSelection{From: new("api"), To: new("store")})
		if err == nil {
			return
		}
		if !errors.Is(err, context.Canceled) || r.Query != "" {
			t.Fatal(i, r, err)
		}
	}
	t.Fatal("never completed")
}

func TestBreaksBounds(t *testing.T) {
	for _, n := range []int{5, 11} {
		edges := denseEdges(n)
		s := BreakSelection{Component: new("0")}
		sets, stats, err := s.search(t.Context(), edges)
		if err != nil || stats.Complete {
			t.Fatal(stats, err)
		}
		if n == 5 && len(sets) != 10 || n == 11 && stats.Examined != 1000 {
			t.Error(n, len(sets), stats, err)
		}
	}
}

func denseEdges(n int) []ComponentEdge {
	var edges []ComponentEdge
	for i := range n {
		for j := range n {
			if i == j {
				continue
			}
			a, b := strconv.Itoa(i), strconv.Itoa(j)
			edges = append(edges, testEdge(a, b, testImport(a, b, 1)))
		}
	}
	return edges
}

// TestBreaksOrder checks every subset of a three-component graph against
// the cycle report. An extra site breaks ties between equal pair counts.
func TestBreaksOrder(t *testing.T) {
	edges := denseEdges(3)
	edges[0].Imports[0].Sites = append(edges[0].Imports[0].Sites, InspectionSite{File: "other.go"})
	for _, s := range []BreakSelection{{Component: new("0")}, {From: new("0"), To: new("1")}} {
		got, stats, err := s.search(t.Context(), edges)
		if err != nil || !stats.Complete {
			t.Fatal(stats, err)
		}
		ids := []string{"0"}
		if s.From != nil {
			ids = append(ids, "1")
		}
		want := exhaustiveBreaks(t, edges, ids)
		if !slices.EqualFunc(want, got, func(a, b breakSet) bool { return slices.Equal(a.indexes, b.indexes) }) {
			t.Errorf("got %v, want %v", got, want)
		}
	}
}

func TestBreaksSinglePair(t *testing.T) {
	b := trialBuild("p/client>p/store", "p/client>p/store", "p/store>p/types")
	r, err := breakComponents(t.Context(), b, apiAndStore(), BreakSelection{Component: new("api")})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Options) != 2 || r.Options[0].Sites != 1 || r.Options[1].Sites != 2 || !r.Omissions[0].Breaks || len(r.Omissions[0].Remaining) != 0 {
		t.Error(r)
	}
}

func exhaustiveBreaks(t *testing.T, edges []ComponentEdge, ids []string) []breakSet {
	t.Helper()
	var want []breakSet
	for mask := range 1 << len(edges) {
		var set breakSet
		var remaining []ComponentEdge
		for i, e := range edges {
			if mask&(1<<i) != 0 {
				set = set.extend(i, e)
			} else {
				remaining = append(remaining, e)
			}
		}
		cycles, err := componentCycles(t.Context(), remaining)
		if err != nil {
			t.Fatal(err)
		}
		if !inOneCycle(cycles, ids...) && !slices.ContainsFunc(want, set.contains) {
			want = append(want, set)
		}
	}
	slices.SortFunc(want, compareSets)
	return want
}
