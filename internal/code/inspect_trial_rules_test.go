package code

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/go/packages"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

func setTrialEnv(t *testing.T) {
	t.Helper()
	t.Setenv("GOOS", "linux")
	t.Setenv("GOARCH", "amd64")
	t.Setenv("CGO_ENABLED", "0")
}

func trialRuleModel(rules ...model.Rule) *model.Model {
	return &model.Model{
		Version:     2,
		Module:      policyModule,
		TestSupport: []string{policyModule + "/testkit/..."},
		Layers: []model.Layer{
			{ID: "app", Directory: "p"},
		},
		Components: []model.Component{
			{ID: "api", Packages: []string{policyModule + "/p/service"}, DependsOn: []string{"mid", "store"}},
			{ID: "mid", Packages: []string{policyModule + "/p/cache", policyModule + "/p/queue"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
		Rules: rules,
	}
}

func TestTrialRulesRemainingPath(t *testing.T) {
	setTrialEnv(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":           "module " + policyModule + "\n\ngo 1.25\n",
		"p/service/s.go":   importing("service", "p/cache", "p/queue"),
		"p/cache/c.go":     importing("cache", "p/store"),
		"p/queue/q.go":     importing("queue", "p/store"),
		"p/store/store.go": "package store\n",
	})
	m := trialRuleModel(model.Rule{
		ID:              "no-store",
		Description:     "No store path.",
		Fix:             "Use a port.",
		Scope:           model.Scope{Components: []string{"api"}},
		ForbidReachable: []string{policyModule + "/p/store"},
	})

	// Removing the displayed path (cache -> store) retains the finding with the alternate path (queue -> store).
	r, err := TryComponents(t.Context(), dir, m, Trial{
		OmitFrom: policyModule + "/p/cache",
		OmitTo:   policyModule + "/p/store",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings.Removed) != 0 {
		t.Fatalf("Removed = %+v, want empty when alternate path remains", r.Findings.Removed)
	}
	if len(r.Findings.Changed) != 1 {
		t.Fatalf("Changed = %+v, want 1 changed finding", r.Findings.Changed)
	}
	ch := r.Findings.Changed[0]
	if ch.Before.Rule != "no-store" || !strings.Contains(ch.Before.Message, "p/cache") || !strings.Contains(ch.After.Message, "p/queue") {
		t.Fatalf("Changed[0] = %+v, want before via p/cache and after via p/queue", ch)
	}
	wantDiff(t, "requires", []string{"changed source", "new build"}, r.Requires)

	// Removing the alternate path that was not displayed (queue -> store) keeps the finding identical (neither removed nor changed).
	r2, err := TryComponents(t.Context(), dir, m, Trial{
		OmitFrom: policyModule + "/p/queue",
		OmitTo:   policyModule + "/p/store",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r2.Findings.Removed) != 0 || len(r2.Findings.Changed) != 0 || len(r2.Findings.Added) != 0 {
		t.Fatalf("alternate path omission Findings = %+v, want no added/removed/changed findings", r2.Findings)
	}
}

func TestTrialRulesLastPath(t *testing.T) {
	setTrialEnv(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":           "module " + policyModule + "\n\ngo 1.25\n",
		"p/service/s.go":   importing("service", "p/cache"),
		"p/cache/c.go":     importing("cache", "p/store"),
		"p/queue/q.go":     "package queue\n",
		"p/store/store.go": "package store\n",
	})
	m := trialRuleModel(model.Rule{
		ID:              "no-store",
		Description:     "No store path.",
		Fix:             "Use a port.",
		Scope:           model.Scope{Components: []string{"api"}},
		ForbidReachable: []string{policyModule + "/p/store"},
	})
	r, err := TryComponents(t.Context(), dir, m, Trial{
		OmitFrom: policyModule + "/p/cache",
		OmitTo:   policyModule + "/p/store",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(r.Findings.Removed, func(f finding.Finding) bool {
		return f.Rule == "no-store" && strings.Contains(f.Message, "p/cache")
	}) {
		t.Fatalf("Removed = %+v, want resolved no-store path finding", r.Findings.Removed)
	}
	if len(r.Findings.Changed) != 0 {
		t.Fatalf("Changed = %+v, want empty", r.Findings.Changed)
	}
}

func TestTrialRulesLostException(t *testing.T) {
	setTrialEnv(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + policyModule + "\n\ngo 1.25\n",
		"p/store/store.go": `package store
type Store struct{}
func (Store) Delete() {}
func PurgeAll() {}
`,
		"p/purge/purge.go": `package purge
import "` + policyModule + `/p/store"
func Run(s store.Store) {
	s.Delete()
	store.PurgeAll()
}
`,
	})
	base := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  []model.Layer{{ID: "app", Directory: "p"}},
		Components: []model.Component{
			{ID: "admin", Packages: []string{policyModule + "/p/purge"}, DependsOn: []string{"store"}},
			{ID: "api", Packages: []string{policyModule + "/p/api"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
		Rules: []model.Rule{
			{
				ID:               "no-delete",
				Description:      "Only admin deletes data.",
				Fix:              "Call admin.",
				Scope:            model.Scope{Layers: []string{"app"}},
				ExceptComponents: []string{"admin"},
				ForbidMethods:    []model.Method{{Package: policyModule + "/p/store", Receiver: "Store", Name: "Delete"}},
			},
			{
				ID:               "no-purge",
				Description:      "Only admin purges data.",
				Fix:              "Call admin.",
				Scope:            model.Scope{Layers: []string{"app"}},
				ExceptComponents: []string{"admin"},
				ForbidSymbols:    []string{policyModule + "/p/store.PurgeAll"},
			},
		},
	}
	proposed := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  base.Layers,
		Components: []model.Component{
			{ID: "admin", Packages: []string{policyModule + "/p/admin"}, DependsOn: []string{"store"}},
			{ID: "api", Packages: []string{policyModule + "/p/purge"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
		Rules: base.Rules,
	}
	r, err := TryComponents(t.Context(), dir, base, Trial{Model: proposed, ModelName: "proposed.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	wantDiff(t, "requires", []string{}, r.Requires)
	hasMethod := slices.ContainsFunc(r.Findings.Added, func(f finding.Finding) bool {
		return f.Rule == "no-delete" && f.Location == "p/purge/purge.go:4"
	})
	hasSymbol := slices.ContainsFunc(r.Findings.Added, func(f finding.Finding) bool {
		return f.Rule == "no-purge" && f.Location == "p/purge/purge.go:5"
	})
	if !hasMethod || !hasSymbol {
		t.Fatalf("Added = %+v, want no-delete at p/purge/purge.go:4 and no-purge at p/purge/purge.go:5", r.Findings.Added)
	}
	if len(r.Uses) != 2 || r.Uses[0].Before || !r.Uses[0].After || r.Uses[1].Before || !r.Uses[1].After {
		t.Fatalf("Uses = %+v, want 2 uses with before=false after=true", r.Uses)
	}
}

func TestTrialRulesGainedException(t *testing.T) {
	setTrialEnv(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + policyModule + "\n\ngo 1.25\n",
		"p/store/store.go": `package store
type Store struct{}
func (Store) Delete() {}
`,
		"p/purge/purge.go": `package purge
import "` + policyModule + `/p/store"
func Run(s store.Store) {
	s.Delete()
}
`,
	})
	base := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  []model.Layer{{ID: "app", Directory: "p"}},
		Components: []model.Component{
			{ID: "admin", Packages: []string{policyModule + "/p/admin"}, DependsOn: []string{"store"}},
			{ID: "api", Packages: []string{policyModule + "/p/purge"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
		Rules: []model.Rule{
			{
				ID:               "no-delete",
				Description:      "Only admin deletes data.",
				Fix:              "Call admin.",
				Scope:            model.Scope{Layers: []string{"app"}},
				ExceptComponents: []string{"admin"},
				ForbidMethods:    []model.Method{{Package: policyModule + "/p/store", Receiver: "Store", Name: "Delete"}},
			},
		},
	}
	gained := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  base.Layers,
		Components: []model.Component{
			{ID: "admin", Packages: []string{policyModule + "/p/purge"}, DependsOn: []string{"store"}},
			{ID: "api", Packages: []string{policyModule + "/p/api"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
		Rules: base.Rules,
	}
	r, err := TryComponents(t.Context(), dir, base, Trial{Model: gained, ModelName: "gained.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings.Removed) != 1 || r.Findings.Removed[0].Rule != "no-delete" {
		t.Fatalf("Removed = %+v, want removed no-delete finding", r.Findings.Removed)
	}
	if len(r.Uses) != 1 || r.Uses[0].Check != "forbid_methods" || !r.Uses[0].Before || r.Uses[0].After {
		t.Fatalf("Uses = %+v, want one forbid_methods use with before=true after=false", r.Uses)
	}

	// Changing only the rule description must not produce false uses entries.
	reworded := *base
	reworded.Rules = slices.Clone(base.Rules)
	reworded.Rules[0].Description = "Updated wording."
	r2, err := TryComponents(t.Context(), dir, base, Trial{Model: &reworded, ModelName: "reworded.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r2.Uses) != 0 {
		t.Fatalf("description-only change Uses = %+v, want empty", r2.Uses)
	}
}

func TestTrialRulesMatchCheck(t *testing.T) {
	setTrialEnv(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + policyModule + "\n\ngo 1.25\n",
		"p/store/store.go": `package store
type Store struct{}
func (Store) Delete() {}
func Save() {}
`,
		"p/mid/mid.go": `package mid
import "` + policyModule + `/p/store"
func Relay() { store.Save() }
`,
		"p/app/app.go": `package app
import (
	"` + policyModule + `/p/mid"
	"` + policyModule + `/p/store"
)
func Run(s store.Store) {
	s.Delete()
	store.Save()
	mid.Relay()
}
`,
	})
	base := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  []model.Layer{{ID: "core", Directory: "p"}},
		Components: []model.Component{
			{ID: "app", Packages: []string{policyModule + "/p/app"}, DependsOn: []string{"mid", "store"}},
			{ID: "mid", Packages: []string{policyModule + "/p/mid"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
	}
	proposed := *base
	proposed.Rules = []model.Rule{
		{
			ID:            "r-sym",
			Description:   "No Save.",
			Fix:           "Avoid Save.",
			Scope:         model.Scope{Components: []string{"app"}},
			ForbidSymbols: []string{policyModule + "/p/store.Save"},
		},
		{
			ID:            "r-meth",
			Description:   "No Delete.",
			Fix:           "Avoid Delete.",
			Scope:         model.Scope{Components: []string{"app"}},
			ForbidMethods: []model.Method{{Package: policyModule + "/p/store", Receiver: "Store", Name: "Delete"}},
		},
		{
			ID:              "r-reach",
			Description:     "No reach.",
			Fix:             "Break path.",
			Scope:           model.Scope{Components: []string{"app"}},
			ForbidReachable: []string{policyModule + "/p/store"},
		},
		{
			ID:              "r-call",
			Description:     "No call.",
			Fix:             "Remove call.",
			Scope:           model.Scope{Components: []string{"app"}},
			ForbidCallPaths: []string{policyModule + "/p/store"},
		},
	}
	r, err := TryComponents(t.Context(), dir, base, Trial{Model: &proposed, ModelName: "proposed.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	graph, err := Load(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	wantCheck := Check(&proposed, "proposed.yaml", graph)
	activeRes, err := CheckActive(t.Context(), dir, &proposed)
	if err != nil {
		t.Fatal(err)
	}
	ruleIDs := map[string]bool{"r-sym": true, "r-meth": true, "r-reach": true, "r-call": true}
	var want []finding.Finding
	for _, f := range slices.Concat(wantCheck, activeRes.Findings) {
		if ruleIDs[f.Rule] {
			want = append(want, f)
		}
	}
	want = finding.Sort(want)
	var got []finding.Finding
	for _, f := range r.Findings.Added {
		if ruleIDs[f.Rule] {
			got = append(got, f)
		}
	}
	got = finding.Sort(got)
	if len(want) < 4 {
		t.Fatalf("fixture produced only %d rule findings, want >= 4: %+v", len(want), want)
	}
	wantDiff(t, "trial matches ordinary check", want, got)
}

func TestTrialRulesOmissionKeepsUses(t *testing.T) {
	setTrialEnv(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + policyModule + "\n\ngo 1.25\n",
		"p/log/log.go": `package log
func Info() {}
`,
		"p/store/store.go": `package store
type Store struct{}
func (Store) Delete() {}
func Save() {}
`,
		"p/facade/facade.go": `package facade
import "` + policyModule + `/p/store"
func New() store.Store { return store.Store{} }
`,
		"p/service/s.go": `package service
import (
	"` + policyModule + `/p/facade"
	"` + policyModule + `/p/log"
	"` + policyModule + `/p/store"
)
func Run(s store.Store) {
	log.Info()
	s.Delete()
	store.Save()
	facade.New().Delete()
	panic("boom")
}
`,
	})
	m := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  []model.Layer{{ID: "core", Directory: "p"}},
		Components: []model.Component{
			{ID: "api", Packages: []string{policyModule + "/p/service"}, DependsOn: []string{"facade", "log", "store"}},
			{ID: "facade", Packages: []string{policyModule + "/p/facade"}, DependsOn: []string{"store"}},
			{ID: "log", Packages: []string{policyModule + "/p/log"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
		Rules: []model.Rule{
			{ID: "r-reach", Description: "No reach.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidReachable: []string{policyModule + "/p/log"}},
			{ID: "r-sym", Description: "No Save.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidSymbols: []string{policyModule + "/p/store.Save"}},
			{ID: "r-panic", Description: "No panic.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidSymbols: []string{"panic"}},
			{ID: "r-meth", Description: "No Delete.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidMethods: []model.Method{{Package: policyModule + "/p/store", Receiver: "Store", Name: "Delete"}}},
			{ID: "r-call", Description: "No call.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidCallPaths: []string{policyModule + "/p/store"}},
		},
	}

	// Omitting service -> log removes r-reach for log, and must NOT blame store uses or builtin panic.
	rLog, err := TryComponents(t.Context(), dir, m, Trial{
		OmitFrom: policyModule + "/p/service",
		OmitTo:   policyModule + "/p/log",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rLog.Findings.Removed, func(f finding.Finding) bool { return f.Rule == "r-reach" }) {
		t.Fatalf("Removed = %+v, want removed r-reach finding", rLog.Findings.Removed)
	}
	if len(rLog.Uses) != 0 {
		t.Fatalf("omitting unrelated log produced Uses = %+v, want empty", rLog.Uses)
	}
	if len(rLog.Uncertain) != 0 {
		t.Fatalf("omitting unrelated log produced Uncertain = %+v, want empty", rLog.Uncertain)
	}

	// Omitting service -> store keeps symbol, method, and call path findings, lists them in Uses with before=true after=true,
	// marks changed-source for each, and does NOT blame builtin panic.
	rStore, err := TryComponents(t.Context(), dir, m, Trial{
		OmitFrom: policyModule + "/p/service",
		OmitTo:   policyModule + "/p/store",
	})
	if err != nil {
		t.Fatal(err)
	}
	requireStoreOmissionResult(t, rStore)
}

func requireStoreOmissionResult(t *testing.T, r ComponentTrial) {
	t.Helper()
	keptRules := []string{"r-sym", "r-meth", "r-call", "r-panic"}
	for _, f := range r.Findings.Removed {
		if slices.Contains(keptRules, f.Rule) {
			t.Fatalf("omission removed %s finding: %+v", f.Rule, f)
		}
	}
	for _, u := range r.Uses {
		if u.Rule == "r-panic" || !u.Before || !u.After {
			t.Fatalf("unexpected omission use: %+v", u)
		}
	}
	for _, rule := range []string{"r-sym", "r-meth", "r-call"} {
		requireOmissionUseAndUncertain(t, r, rule)
	}
	if slices.ContainsFunc(r.Uncertain, func(u TrialUncertain) bool { return u.Rule == "r-panic" }) {
		t.Errorf("builtin panic falsely marked uncertain: %+v", r.Uncertain)
	}
}

func requireOmissionUseAndUncertain(t *testing.T, r ComponentTrial, rule string) {
	t.Helper()
	if !slices.ContainsFunc(r.Uses, func(u TrialUse) bool { return u.Rule == rule }) {
		t.Errorf("missing use for rule %q; got %+v", rule, r.Uses)
	}
	if !slices.ContainsFunc(r.Uncertain, func(u TrialUncertain) bool {
		return u.Rule == rule && u.Reason == "changed-source"
	}) {
		t.Errorf("missing changed-source uncertain entry for %q; got %+v", rule, r.Uncertain)
	}
}

func TestTrialRulesIndirectUse(t *testing.T) {
	setTrialEnv(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + policyModule + "\n\ngo 1.25\n",
		"p/store/store.go": `package store
type Store struct{}
func (Store) Delete() {}
`,
		"p/facade/facade.go": `package facade
import "` + policyModule + `/p/store"
func New() store.Store { return store.Store{} }
`,
		"p/indirect/i.go": `package indirect
import "` + policyModule + `/p/facade"
func Run() { facade.New().Delete() }
`,
		"p/direct/d.go": `package direct
import (
	"` + policyModule + `/p/facade"
	"` + policyModule + `/p/store"
)
func Run(s store.Store) {
	s.Delete()
	facade.New().Delete()
}
`,
	})
	m := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  []model.Layer{{ID: "core", Directory: "p"}},
		Components: []model.Component{
			{ID: "api", Packages: []string{policyModule + "/p/indirect", policyModule + "/p/direct"}, DependsOn: []string{"facade", "store"}},
			{ID: "facade", Packages: []string{policyModule + "/p/facade"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
		Rules: []model.Rule{
			{ID: "no-delete", Description: "No Delete.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidMethods: []model.Method{{Package: policyModule + "/p/store", Receiver: "Store", Name: "Delete"}}},
		},
	}

	// Indirect use through facade is detected when omitting indirect -> facade.
	rInd, err := TryComponents(t.Context(), dir, m, Trial{
		OmitFrom: policyModule + "/p/indirect",
		OmitTo:   policyModule + "/p/facade",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rInd.Uses) != 1 || rInd.Uses[0].Check != "forbid_methods" || !rInd.Uses[0].Before || !rInd.Uses[0].After {
		t.Fatalf("indirect omission Uses = %+v, want 1 forbid_methods use", rInd.Uses)
	}

	// Direct package imports store directly, so omitting direct -> facade does NOT list store.Store.Delete.
	rDir, err := TryComponents(t.Context(), dir, m, Trial{
		OmitFrom: policyModule + "/p/direct",
		OmitTo:   policyModule + "/p/facade",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rDir.Uses) != 0 {
		t.Fatalf("direct-import omission Uses = %+v, want empty", rDir.Uses)
	}
}

func TestTrialRulesUncertain(t *testing.T) {
	setTrialEnv(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + policyModule + "\n\ngo 1.25\n",
		"p/store/store.go": `package store
func Save() {}
`,
		"p/service/s.go": `package service
import "` + policyModule + `/p/store"
type Runner interface { Run() }
func Call(r Runner) {
	r.Run()
	store.Save()
}
`,
	})
	// Model with ONLY forbid_imports and test_files: true must still emit test-files uncertainty.
	importsOnly := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  []model.Layer{{ID: "core", Directory: "p"}},
		Components: []model.Component{
			{ID: "api", Packages: []string{policyModule + "/p/service"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
		Rules: []model.Rule{
			{ID: "no-store-imp", Description: "No store.", Fix: "Fix.", Scope: model.Scope{Layers: []string{"core"}, TestFiles: true}, ForbidImports: []string{policyModule + "/p/store"}},
		},
	}
	rImp, err := TryComponents(t.Context(), dir, importsOnly, Trial{Model: importsOnly, ModelName: "same.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rImp.Uncertain, func(u TrialUncertain) bool {
		return u.Check == "forbid_imports" && u.Reason == "test-files" && u.Rule == "no-store-imp"
	}) {
		t.Fatalf("forbid_imports-only Uncertain = %+v, want test-files entry", rImp.Uncertain)
	}

	// Complete rule with test_files: false and no dynamic calls produces empty Uncertain.
	complete := *importsOnly
	complete.Rules = []model.Rule{
		{ID: "no-save", Description: "No Save.", Fix: "Fix.", Scope: model.Scope{Layers: []string{"core"}}, ForbidSymbols: []string{policyModule + "/p/store.Save"}},
	}
	rClean, err := TryComponents(t.Context(), dir, &complete, Trial{Model: &complete, ModelName: "clean.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rClean.Uncertain) != 0 {
		t.Fatalf("complete rule Uncertain = %+v, want empty", rClean.Uncertain)
	}

	// Call path rule with interface call produces unresolved-call entry.
	withCall := *importsOnly
	withCall.Rules = []model.Rule{
		{ID: "no-call", Description: "No call.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidCallPaths: []string{policyModule + "/p/store"}},
	}
	rCall, err := TryComponents(t.Context(), dir, &withCall, Trial{Model: &withCall, ModelName: "call.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rCall.Uncertain, func(u TrialUncertain) bool {
		return u.Check == "forbid_call_paths" && u.Reason == "unresolved-call" && u.Rule == "no-call" && u.Location == "p/service/s.go:5"
	}) {
		t.Fatalf("unresolved call Uncertain = %+v, want unresolved-call at p/service/s.go:5", rCall.Uncertain)
	}
}

func TestTrialRulesUncertainCgo(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + policyModule + "\n\ngo 1.25\n",
		"p/store/store.go": `package store
type Store struct{}
func (Store) Delete() {}
func Save() {}
`,
		"p/service/cgo.go": `package service
/* int n = 1; */
import "C"
func CgoVal() int { return int(C.n) }
`,
		"p/service/s.go": `package service
import "` + policyModule + `/p/store"
func Run(s store.Store) {
	s.Delete()
	store.Save()
}
`,
	})
	t.Setenv("GOOS", "linux")
	t.Setenv("GOARCH", "amd64")
	t.Setenv("CGO_ENABLED", "1")
	if _, err := load(&packages.Config{Context: t.Context(), Dir: dir, Mode: packages.LoadAllSyntax | packages.NeedModule | packages.NeedForTest}, "./..."); err != nil {
		if strings.Contains(err.Error(), "C compiler") && strings.Contains(err.Error(), "not found") {
			t.Skip("no C compiler")
		}
		t.Fatal(err)
	}
	base := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  []model.Layer{{ID: "core", Directory: "p"}},
		Components: []model.Component{
			{ID: "api", Packages: []string{policyModule + "/p/service"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
	}
	proposed := *base
	proposed.Rules = []model.Rule{
		{ID: "r-sym", Description: "No Save.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidSymbols: []string{policyModule + "/p/store.Save"}},
		{ID: "r-meth", Description: "No Delete.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidMethods: []model.Method{{Package: policyModule + "/p/store", Receiver: "Store", Name: "Delete"}}},
		{ID: "r-call", Description: "No call.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidCallPaths: []string{policyModule + "/p/store"}},
	}
	r, err := TryComponents(t.Context(), dir, base, Trial{Model: &proposed, ModelName: "proposed.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	// Known uses in the typed file s.go are still reported despite the cgo file.
	if len(r.Findings.Added) < 3 {
		t.Fatalf("Added = %+v, want known findings from typed file alongside cgo", r.Findings.Added)
	}
	for _, want := range [][2]string{
		{"forbid_symbols", "r-sym"},
		{"forbid_methods", "r-meth"},
		{"forbid_call_paths", "r-call"},
	} {
		if !slices.ContainsFunc(r.Uncertain, func(u TrialUncertain) bool {
			return u.Check == want[0] && u.Reason == "untyped-source" && u.Rule == want[1] && u.Location == ""
		}) {
			t.Errorf("missing untyped-source entry for %v; got %+v", want, r.Uncertain)
		}
	}
}

func TestTrialRulesReadOnly(t *testing.T) {
	setTrialEnv(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":           "module " + policyModule + "\n\ngo 1.25\n",
		"p/service/s.go":   importing("service", "p/cache", "p/queue"),
		"p/cache/c.go":     importing("cache", "p/store"),
		"p/queue/q.go":     importing("queue", "p/store"),
		"p/store/store.go": "package store\n",
	})
	m := trialRuleModel(model.Rule{
		ID:              "no-store",
		Description:     "No store.",
		Fix:             "Fix.",
		Scope:           model.Scope{Components: []string{"api"}},
		ForbidReachable: []string{policyModule + "/p/store"},
	})
	beforeTree := snapshotTree(t, dir)
	_, _, graph, err := loadInspectionBuildGraph(t.Context(), dir, false, load)
	if err != nil {
		t.Fatal(err)
	}
	src := InspectionSelector{Path: policyModule + "/p/cache", Variant: productionVariant}
	beforeEdges := slices.Clone(graph.edges[src])
	_ = omitPathGraphEdge(graph, policyModule+"/p/cache", policyModule+"/p/store")
	if diff := cmp.Diff(beforeEdges, graph.edges[src]); diff != "" {
		t.Fatalf("omitPathGraphEdge mutated view-1 graph:\n%s", diff)
	}
	if _, err := TryComponents(t.Context(), dir, m, Trial{OmitFrom: policyModule + "/p/cache", OmitTo: policyModule + "/p/store"}); err != nil {
		t.Fatal(err)
	}
	if _, err := TryComponents(t.Context(), dir, m, Trial{OmitFrom: policyModule + "/p/store", OmitTo: policyModule + "/p/cache"}); !errors.Is(err, ErrPackageImport) {
		t.Fatalf("expected ErrPackageImport, got %v", err)
	}
	if diff := cmp.Diff(beforeTree, snapshotTree(t, dir)); diff != "" {
		t.Fatalf("module files changed:\n%s", diff)
	}
}

func TestTrialRulesCanceled(t *testing.T) {
	setTrialEnv(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + policyModule + "\n\ngo 1.25\n",
		"p/store/store.go": `package store
type Store struct{}
func (Store) Delete() {}
func Save() {}
`,
		"p/service/s.go": `package service
import "` + policyModule + `/p/store"
func Run(s store.Store) {
	s.Delete()
	store.Save()
}
`,
	})
	m := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  []model.Layer{{ID: "core", Directory: "p"}},
		Components: []model.Component{
			{ID: "api", Packages: []string{policyModule + "/p/service"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
		Rules: []model.Rule{
			{ID: "r-sym", Description: "No Save.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidSymbols: []string{policyModule + "/p/store.Save"}},
			{ID: "r-meth", Description: "No Delete.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidMethods: []model.Method{{Package: policyModule + "/p/store", Receiver: "Store", Name: "Delete"}}},
			{ID: "r-reach", Description: "No reach.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidReachable: []string{policyModule + "/p/store"}},
			{ID: "r-call", Description: "No call.", Fix: "Fix.", Scope: model.Scope{Components: []string{"api"}}, ForbidCallPaths: []string{policyModule + "/p/store"}},
		},
	}
	loaded, evidence, graph, err := loadInspectionBuildGraph(t.Context(), dir, false, load)
	if err != nil {
		t.Fatal(err)
	}
	trial := Trial{OmitFrom: policyModule + "/p/service", OmitTo: policyModule + "/p/store"}
	for budget := range 1000 {
		ctx := &checkpointContext{remaining: budget, done: make(chan struct{})}
		r, err := tryComponents(ctx, loaded.report, m, trial)
		if err == nil {
			err = evaluateTrialRules(ctx, loaded, evidence, graph, m, trial, &r)
		}
		if err == nil {
			if budget < 10 {
				t.Errorf("trial with rules made only %d context checks", budget)
			}
			return
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("budget %d err = %v, want context.Canceled", budget, err)
		}
	}
	t.Error("trial with rules never completed")
}

func TestTrialRulesSameLineMethodUses(t *testing.T) {
	setTrialEnv(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + policyModule + "\n\ngo 1.25\n",
		"p/store/store.go": `package store
type Store struct{}
func (Store) Delete() {}
`,
		"p/purge/purge.go": `package purge
import "` + policyModule + `/p/store"
func Run(a, b store.Store) { a.Delete(); b.Delete() }
`,
	})
	excepted := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  []model.Layer{{ID: "app", Directory: "p"}},
		Components: []model.Component{
			{ID: "admin", Packages: []string{policyModule + "/p/purge"}, DependsOn: []string{"store"}},
			{ID: "api", Packages: []string{policyModule + "/p/api"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
		Rules: []model.Rule{
			{
				ID:               "no-delete",
				Description:      "Only admin deletes data.",
				Fix:              "Call admin.",
				Scope:            model.Scope{Layers: []string{"app"}},
				ExceptComponents: []string{"admin"},
				ForbidMethods:    []model.Method{{Package: policyModule + "/p/store", Receiver: "Store", Name: "Delete"}},
			},
		},
	}
	restricted := &model.Model{
		Version: 2,
		Module:  policyModule,
		Layers:  excepted.Layers,
		Components: []model.Component{
			{ID: "admin", Packages: []string{policyModule + "/p/admin"}, DependsOn: []string{"store"}},
			{ID: "api", Packages: []string{policyModule + "/p/purge"}, DependsOn: []string{"store"}},
			{ID: "store", Packages: []string{policyModule + "/p/store"}},
		},
		Rules: excepted.Rules,
	}

	// Lost exception: both calls on line 3 appear in Findings.Added and Uses.
	lost, err := TryComponents(t.Context(), dir, excepted, Trial{Model: restricted, ModelName: "restricted.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	if len(lost.Findings.Added) != 2 || len(lost.Uses) != 2 {
		t.Fatalf("lost exception: Added=%d Uses=%d (%+v), want 2 and 2", len(lost.Findings.Added), len(lost.Uses), lost.Uses)
	}

	// Gained exception: both calls on line 3 appear in Findings.Removed and Uses with before=true after=false.
	gained, err := TryComponents(t.Context(), dir, restricted, Trial{Model: excepted, ModelName: "excepted.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	if len(gained.Findings.Removed) != 2 || len(gained.Uses) != 2 {
		t.Fatalf("gained exception: Removed=%d Uses=%d (%+v), want 2 and 2", len(gained.Findings.Removed), len(gained.Uses), gained.Uses)
	}
	for _, u := range gained.Uses {
		if !u.Before || u.After {
			t.Errorf("gained use = %+v, want before=true after=false", u)
		}
	}
}
