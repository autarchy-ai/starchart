package code

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/go/packages"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/internal/model"
)

func callRule(id string, tests bool, patterns ...string) model.Rule {
	return policyRule(id, tests, func(r *model.Rule) { r.ForbidCallPaths = patterns })
}

func callModel(rules ...model.Rule) *model.Model {
	m := policyModel(rules...)
	m.Version = 3
	return m
}

func requireUnresolved(t *testing.T, unresolved []finding.Finding, want ...string) {
	t.Helper()
	var got []string
	for _, f := range finding.Sort(unresolved) {
		if f.Fix != unresolvedFix {
			t.Errorf("unresolved = %+v, want fix %q", f, unresolvedFix)
		}
		got = append(got, f.Location+" "+f.Rule+" "+f.Message)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("unresolved (-want +got):\n%s", diff)
	}
}

// TestPolicyCallPathsRequiredIntermediary tests an approved route through the
// facade and a longer route omitting the facade in the same build.
func TestPolicyCallPathsRequiredIntermediary(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/s.go": `package service
import (
	"example.com/m/facade"
	"example.com/m/service/helper"
)
func Approved() { facade.Put() }
func Bypass()   { helper.Put() }
`,
		"facade/f.go": `package facade
import "example.com/m/store"
func Put() { store.Save() }
`,
		"service/helper/h.go": `package helper
import "example.com/m/service/bridge"
func Put() { bridge.Put() }
`,
		"service/bridge/b.go": `package bridge
import "example.com/m/store"
func Put() { store.Save() }
`,
		"store/s.go": `package store
func Save() {}
`,
	})
	rule := callRule("storage-facade", false, policyModule+"/store/...")
	rule.Scope.Packages = []string{policyModule + "/service"}
	rule.PermitPackages = []string{policyModule + "/facade"}
	got, err := CheckActive(t.Context(), dir, callModel(rule))
	if err != nil {
		t.Fatal(err)
	}
	requireFindings(t, got.Findings,
		"service/s.go:7 storage-facade call path example.com/m/service.Bypass -> example.com/m/service/helper.Put at service/s.go:7:26 -> example.com/m/service/bridge.Put at service/helper/h.go:3:21 -> example.com/m/store.Save at service/bridge/b.go:3:20",
	)
	requireUnresolved(t, got.Unresolved)
}

// TestPolicyCallPathsMultiFuncTarget verifies the search stops at the first
// prohibited function rather than reporting internal callees or noise inside
// the prohibited package.
func TestPolicyCallPathsMultiFuncTarget(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/s.go": `package service
import "example.com/m/store"
func Run() { store.Save() }
`,
		"store/s.go": `package store
func Save() { encode() }
func encode() { write(nil) }
func write(fn func()) { fn() }
`,
	})
	rule := callRule("r", false, policyModule+"/store")
	got, err := CheckActive(t.Context(), dir, callModel(rule))
	if err != nil {
		t.Fatal(err)
	}
	requireFindings(t, got.Findings,
		"service/s.go:3 r call path example.com/m/service.Run -> example.com/m/store.Save at service/s.go:3:20",
	)
	requireUnresolved(t, got.Unresolved)
}

// TestPolicyCallPathsTwoIntermediaries verifies that routes through either
// permitted intermediary pass, while a third route is rejected.
func TestPolicyCallPathsTwoIntermediaries(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/s.go": `package service
import (
	"example.com/m/facade/one"
	"example.com/m/facade/two"
	"example.com/m/facade/bypass"
)
func A() { one.Put() }
func B() { two.Put() }
func C() { bypass.Put() }
`,
		"facade/one/o.go":    "package one\nimport \"example.com/m/store\"\nfunc Put() { store.Save() }\n",
		"facade/two/t.go":    "package two\nimport \"example.com/m/store\"\nfunc Put() { store.Save() }\n",
		"facade/bypass/b.go": "package bypass\nimport \"example.com/m/store\"\nfunc Put() { store.Save() }\n",
		"store/s.go":         "package store\nfunc Save() {}\n",
	})
	rule := callRule("r", false, policyModule+"/store")
	rule.PermitPackages = []string{policyModule + "/facade/one", policyModule + "/facade/two"}
	requireActive(t, dir, callModel(rule),
		"service/s.go:9 r call path example.com/m/service.C -> example.com/m/facade/bypass.Put at service/s.go:9:19 -> example.com/m/store.Save at facade/bypass/b.go:3:20",
	)
}

// TestPolicyCallPathsSeparateFromImports checks that import rules and call
// path rules evaluate distinct relationships, including a value returned by
// the facade and a promoted method on an embedded storage type.
func TestPolicyCallPathsSeparateFromImports(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/returned/r.go": `package returned
import "example.com/m/facade"
func Use() {
	facade.Open().Save()
}
`,
		"service/promoted/p.go": `package promoted
import "example.com/m/facade"
func Use() {
	var e facade.Wrapper
	e.Save()
}
`,
		"service/importonly/i.go": `package importonly
import _ "example.com/m/store"
func Idle() {}
`,
		"facade/f.go": `package facade
import "example.com/m/store"
type Wrapper struct{ store.Client }
func Open() store.Client { return store.Client{} }
`,
		"store/s.go": `package store
type Client struct{}
func (Client) Save() {}
`,
	})
	callOnly := callRule("calls", false, policyModule+"/store")
	callOnly.PermitPackages = []string{policyModule + "/facade"}
	importOnly := reachRule("imports", false, policyModule+"/store")
	importOnly.PermitPackages = []string{policyModule + "/facade"}
	got, err := CheckActive(t.Context(), dir, callModel(callOnly, importOnly))
	if err != nil {
		t.Fatal(err)
	}
	requireFindings(t, got.Findings,
		"service/importonly/i.go:2 imports path example.com/m/service/importonly -> example.com/m/store at service/importonly/i.go:2:10",
		"service/promoted/p.go:5 calls call path example.com/m/service/promoted.Use -> example.com/m/store.Client.Save at service/promoted/p.go:5:4",
		"service/returned/r.go:4 calls call path example.com/m/service/returned.Use -> example.com/m/store.Client.Save at service/returned/r.go:4:16",
	)
	requireUnresolved(t, got.Unresolved)
}

// TestPolicyCallPathsDirect checks direct calls, function literals, init,
// package variable initializers, and calls that stay inside the source package.
func TestPolicyCallPathsDirect(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/s.go": `package service
import "example.com/m/store"
var _ = store.Init()
func init() { store.Boot() }
func Local() { helper() }
func helper() {
	f := func() { store.Lit() }
	f()
}
func InternalOnly() { stayLocal() }
func stayLocal() {}
`,
		"store/s.go": `package store
func Init() int { return 0 }
func Boot() {}
func Lit() {}
`,
	})
	rule := callRule("r", false, policyModule+"/store")
	got, err := CheckActive(t.Context(), dir, callModel(rule))
	if err != nil {
		t.Fatal(err)
	}
	requireFindings(t, got.Findings,
		"service/s.go:3 r call path example.com/m/service -> example.com/m/store.Init at service/s.go:3:15",
		"service/s.go:4 r call path example.com/m/service.init -> example.com/m/store.Boot at service/s.go:4:21",
		"service/s.go:7 r call path example.com/m/service.helper -> example.com/m/store.Lit at service/s.go:7:22",
	)
}

// TestPolicyCallPathsRecursion checks that recursive cycles terminate cleanly
// both without a target and when a cycle reaches a prohibited target.
func TestPolicyCallPathsRecursion(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/safe/s.go": `package safe
import "example.com/m/facade/loop"
func Start() { loop.A(false) }
`,
		"service/bad/s.go": `package bad
import "example.com/m/facade/loopbad"
func Start() { loopbad.A(true) }
`,
		"facade/loop/l.go": `package loop
func A(b bool) { if b { B() } }
func B() { A(false) }
`,
		"facade/loopbad/l.go": `package loopbad
import "example.com/m/store"
func A(b bool) { if b { B() } }
func B() { A(false); store.Save() }
`,
		"store/s.go": "package store\nfunc Save() {}\n",
	})
	rule := callRule("r", false, policyModule+"/store")
	requireActive(t, dir, callModel(rule),
		"service/bad/s.go:3 r call path example.com/m/service/bad.Start -> example.com/m/facade/loopbad.A at service/bad/s.go:3:24 -> example.com/m/facade/loopbad.B at facade/loopbad/l.go:3:25 -> example.com/m/store.Save at facade/loopbad/l.go:4:28",
	)
}

// TestPolicyCallPathsExclusiveBuilds checks that mutually exclusive build
// files never join edges across incompatible builds.
func TestPolicyCallPathsExclusiveBuilds(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/s.go": `package service
import "example.com/m/facade"
func Run() { facade.Step() }
`,
		"facade/linux.go": `//go:build linux

package facade
func Step() {}
`,
		"facade/windows.go": `//go:build windows

package facade
import "example.com/m/store"
func Step() { store.Save() }
`,
		"store/s.go": "package store\nfunc Save() {}\n",
	})
	rule := callRule("r", false, policyModule+"/store")
	t.Setenv("GOOS", "linux")
	requireActive(t, dir, callModel(rule))
	t.Setenv("GOOS", "windows")
	requireActive(t, dir, callModel(rule),
		"service/s.go:3 r call path example.com/m/service.Run -> example.com/m/facade.Step at service/s.go:3:21 -> example.com/m/store.Save at facade/windows.go:5:21",
	)
}

// TestPolicyCallPathsVariants checks that separate test package copies do not
// join edges across incompatible variants and that external tests belong to
// the package under test.
func TestPolicyCallPathsVariants(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/s.go": `package service
import "example.com/m/facade"
func Run() { facade.Call() }
`,
		"service/ext_test.go": `package service_test
import "example.com/m/store"
func extCall() { store.Save() }
`,
		"facade/f.go": `package facade
type Base struct{}
func (Base) Put() {}
type T struct{ Base }
func Call() { T{}.Put() }
`,
		"facade/f_test.go": `package facade
import "example.com/m/store"
func (T) Put() { store.Save() }
`,
		"store/s.go": "package store\nfunc Save() {}\n",
	})
	rule := callRule("r", true, policyModule+"/store")
	// Production service calls facade.Call() -> Base.Put(), NOT the test copy's
	// T.Put() -> store.Save(). Only service_test directly calls store.Save().
	requireActive(t, dir, callModel(rule),
		"service/ext_test.go:3 r call path example.com/m/service_test.extCall -> example.com/m/store.Save at service/ext_test.go:3:24",
	)
}

// TestPolicyCallPathsProductionStopsAtTestSupport verifies that a production
// rule does not continue searching through a test support package.
func TestPolicyCallPathsProductionStopsAtTestSupport(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/s.go": "package service\nimport \"example.com/m/testkit\"\nfunc Run() { testkit.Help() }\n",
		"testkit/t.go": "package testkit\nimport \"example.com/m/store\"\nfunc Help() { store.Save() }\n",
		"store/s.go":   "package store\nfunc Save() {}\n",
	})
	requireActive(t, dir, callModel(callRule("r", false, policyModule+"/store")))
	requireActive(t, dir, callModel(callRule("r", true, policyModule+"/store")),
		"service/s.go:3 r call path example.com/m/service.Run -> example.com/m/testkit.Help at service/s.go:3:22 -> example.com/m/store.Save at testkit/t.go:3:21",
	)
}

// TestPolicyCallPathsTestException checks that except_test_components exempts
// test calls while production calls still fail.
func TestPolicyCallPathsTestException(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/s.go":      "package service\nimport \"example.com/m/store\"\nfunc Prod() { store.Save() }\n",
		"service/s_test.go": "package service\nimport \"example.com/m/store\"\nfunc testCall() { store.Save() }\n",
		"store/s.go":        "package store\nfunc Save() {}\n",
	})
	rule := callRule("r", true, policyModule+"/store")
	rule.ExceptTestComponents = []string{"service"}
	requireActive(t, dir, callModel(rule),
		"service/s.go:3 r call path example.com/m/service.Prod -> example.com/m/store.Save at service/s.go:3:21",
	)
}

// TestPolicyCallPathsUnresolved checks that dynamic calls, function values,
// error.Error and functions used as values are reported separately, and that
// unresolved uses behind permitted or prohibited packages are omitted.
func TestPolicyCallPathsUnresolved(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/s.go": `package service
import (
	"example.com/m/facade"
	"example.com/m/store"
)
type Saver interface { Save() }
func Run(s Saver, fn func(), err error) {
	s.Save()
	fn()
	_ = err.Error()
	_ = store.Save
	facade.Ok(s)
}
`,
		"facade/f.go": `package facade
type S interface { Save() }
func Ok(s S) { s.Save() }
`,
		"store/s.go": "package store\nfunc Save() {}\n",
	})
	rule := callRule("r", false, policyModule+"/store")
	rule.PermitPackages = []string{policyModule + "/facade"}
	got, err := CheckActive(t.Context(), dir, callModel(rule))
	if err != nil {
		t.Fatal(err)
	}
	requireFindings(t, got.Findings)
	requireUnresolved(t, got.Unresolved,
		"service/s.go:10 r unresolved dynamic-call at service/s.go:10:10",
		"service/s.go:11 r unresolved value of example.com/m/store.Save at service/s.go:11:12",
		"service/s.go:8 r unresolved dynamic-call of example.com/m/service.Saver.Save at service/s.go:8:4",
		"service/s.go:9 r unresolved dynamic-call at service/s.go:9:2",
	)
}

// TestPolicyCallPathsCgoGap checks that an untyped cgo file stops the check
// only when the search needs that package, and that a cgo file in the target
// or behind an intermediary does not hide an offending path.
func TestPolicyCallPathsCgoGap(t *testing.T) {
	dir := pathFixture(t, map[string]string{
		"service/s.go": `package service
import (
	"example.com/m/facade"
	"example.com/m/store"
)
func ViaFacade() { facade.Put() }
func Direct()    { store.Save() }
`,
		"facade/f.go": `package facade
/* int n = 1; */
import "C"
import "example.com/m/store"
func Put() { _ = C.n; store.Save() }
`,
		"store/s.go": `package store
/* int m = 2; */
import "C"
func Save() { _ = C.m }
`,
		"testkit/t.go": `package testkit
/* int k = 3; */
import "C"
func Unused() { _ = C.k }
`,
	})
	t.Setenv("CGO_ENABLED", "1")
	if _, err := load(&packages.Config{Context: t.Context(), Dir: dir, Mode: packages.LoadAllSyntax | packages.NeedModule | packages.NeedForTest}, "./..."); err != nil {
		if strings.Contains(err.Error(), "C compiler") && strings.Contains(err.Error(), "not found") {
			t.Skip("no C compiler")
		}
		t.Fatal(err)
	}
	// When facade is permitted, the search stops at facade and stops at store.Save,
	// so neither cgo file prevents reporting the direct violation.
	permitted := callRule("r", false, policyModule+"/store")
	permitted.PermitPackages = []string{policyModule + "/facade"}
	requireActive(t, dir, callModel(permitted),
		"service/s.go:7 r call path example.com/m/service.Direct -> example.com/m/store.Save at service/s.go:7:26",
	)
	// Without permitting facade, the search must continue through facade, which
	// has an untyped cgo file, so the check stops with ErrInspectionIncomplete.
	unpermitted := callRule("r", false, policyModule+"/store")
	got, err := CheckActive(t.Context(), dir, callModel(unpermitted))
	if !errors.Is(err, ErrInspectionIncomplete) || len(got.Findings) != 0 || len(got.Unresolved) != 0 {
		t.Errorf("CheckActive() = %v, %v, want only %v", got, err, ErrInspectionIncomplete)
	}
}

// TestPolicyCallPathsForeignModule checks that a peer module with a path
// below the selected module is never treated as a module package by path prefix.
func TestPolicyCallPathsForeignModule(t *testing.T) {
	dir := inspectFixture(t, map[string]string{
		"go.work":               "go 1.27.0\nuse (\n ./selected\n ./peer\n)\n",
		"selected/go.mod":       "module example.com/m\n\ngo 1.27.0\n",
		"selected/service/s.go": "package service\nimport \"example.com/m/peer\"\nfunc Run() { peer.Step() }\n",
		"selected/store/s.go":   "package store\nfunc Save() {}\n",
		"peer/go.mod":           "module example.com/m/peer\n\ngo 1.27.0\n",
		"peer/p.go":             "package peer\nimport \"example.com/m/store\"\nfunc Step() { store.Save() }\n",
	})
	t.Setenv("GOWORK", dir+"/go.work")
	// The peer has a path below the module, but it is another module.
	got, err := CheckActive(t.Context(), dir+"/selected", callModel(callRule("r", false, policyModule+"/...")))
	if err != nil {
		t.Fatal(err)
	}
	requireFindings(t, got.Findings)
	requireUnresolved(t, got.Unresolved)
}
