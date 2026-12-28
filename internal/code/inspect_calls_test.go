package code

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/go/packages"
)

const callsModule = "module example.com/m\n\ngo 1.27.0\n"

func callQuery(t *testing.T, callers bool, selector, to string) CallQuery {
	t.Helper()
	q := CallQuery{Selector: selected(t, "example.com/m"+selector, true), Callers: callers}
	if to != "" {
		q.To = selected(t, to, true)
	}
	return q
}

func inspectCalls(t *testing.T, dir string, tests bool, q CallQuery) CallInspection {
	t.Helper()
	r, err := InspectCalls(t.Context(), dir, tests, q)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func loadCallRoots(t *testing.T, dir string, tests bool) []*packages.Package {
	t.Helper()
	roots, err := load(&packages.Config{Context: t.Context(), Dir: dir, Env: append(os.Environ(), "GOPACKAGESDRIVER=off"), Tests: tests, Mode: packages.LoadAllSyntax | packages.NeedModule | packages.NeedForTest}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	return roots
}

func identityText(i InspectionIdentity) string {
	if i.ForTest != nil {
		return i.Path + ":" + i.Variant + ":" + *i.ForTest
	}
	return i.Path
}

func declarationText(d *InspectionDeclaration) string {
	if d == nil {
		return "null"
	}
	name := d.Name
	if d.Receiver != nil {
		name = *d.Receiver + "." + name
	}
	return identityText(d.Package) + "." + name
}

// callTexts shows the caller, callee, use and site of each record.
func callTexts(calls []InspectionCall) []string {
	texts := []string{}
	for _, c := range calls {
		from := c.From.Kind
		if c.From.Name != nil {
			from = *c.From.Name
		}
		if c.From.Receiver != nil {
			from = *c.From.Receiver + "." + from
		}
		texts = append(texts, fmt.Sprintf("%s.%s -> %s %s %s:%d:%d", identityText(c.Package), from, declarationText(c.Callee), c.Use, c.Site.File, c.Site.Line, c.Site.Column))
	}
	return texts
}

func checkCalls(t *testing.T, name string, got []InspectionCall, want ...string) {
	t.Helper()
	if diff := cmp.Diff(append([]string{}, want...), callTexts(got)); diff != "" {
		t.Errorf("%s: %s", name, diff)
	}
}

func handlerFixture(t *testing.T) string {
	t.Helper()
	t.Setenv("GOOS", "linux")
	t.Setenv("GOARCH", "amd64")
	return inspectFixture(t, map[string]string{
		"go.mod":         callsModule,
		"handler.go":     "package m\nimport \"example.com/m/helper\"\nfunc Handle() {\n\thelper.Store()\n}\nfunc Other() { helper.Drop() }\n",
		"helper/h.go":    "package helper\nimport (\n\t\"strings\"\n\t\"example.com/m/store\"\n)\nfunc Store() {\n\t(&store.A{}).Save()\n}\nfunc Drop() { store.B{}.Save() }\nfunc Trim() { strings.TrimSpace(\"\") }\n",
		"store/store.go": "package store\ntype A struct{}\nfunc (*A) Save() {}\ntype B struct{}\nfunc (B) Save() {}\n",
	})
}

func TestCallsBothDirections(t *testing.T) {
	dir := handlerFixture(t)
	const (
		toHelper = "example.com/m.Handle -> example.com/m/helper.Store call handler.go:4:9"
		toSave   = "example.com/m/helper.Store -> example.com/m/store.A.Save call helper/h.go:7:15"
	)
	for _, tc := range []struct {
		name, query, selector, to, wantTo string
		found                             *bool
	}{
		{"callees", "callees", ".Handle", "", "null", nil},
		{"callers", "callers", "/store.A.Save", "", "null", nil},
		{"path to callee", "callees", ".Handle", "example.com/m/store.A.Save", "example.com/m/store.A.Save", new(true)},
		{"path from caller", "callers", "/store.A.Save", "example.com/m.Handle", "example.com/m.Handle", new(true)},
	} {
		r := inspectCalls(t, dir, false, callQuery(t, tc.query == "callers", tc.selector, tc.to))
		if len(r.Results) != 1 || r.Version != "1" || r.Query != tc.query || len(r.Gaps) != 0 {
			t.Fatalf("%s=%+v", tc.name, r)
		}
		result := r.Results[0]
		if declarationText(&result.Declaration) != "example.com/m"+tc.selector || result.Declaration.Site == nil {
			t.Errorf("%s declaration=%+v", tc.name, result.Declaration)
		}
		if declarationText(result.To) != tc.wantTo || !cmp.Equal(result.Found, tc.found) {
			t.Errorf("%s to=%+v found=%v", tc.name, result.To, result.Found)
		}
		checkCalls(t, tc.name, result.Calls, toHelper, toSave)
		checkCalls(t, tc.name+" unresolved", result.Unresolved)
	}
	r := inspectCalls(t, dir, false, callQuery(t, true, "/store.B.Save", ""))
	checkCalls(t, "other receiver", r.Results[0].Calls,
		"example.com/m.Other -> example.com/m/helper.Drop call handler.go:6:23",
		"example.com/m/helper.Drop -> example.com/m/store.B.Save call helper/h.go:9:25")
	r = inspectCalls(t, dir, false, callQuery(t, false, "/helper.Trim", "strings.TrimSpace"))
	checkCalls(t, "dependency", r.Results[0].Calls, "example.com/m/helper.Trim -> strings.TrimSpace call helper/h.go:10:23")
	if site := r.Results[0].To.Site; site != nil || !slices.Equal(r.Gaps, []string{"site"}) {
		t.Errorf("dependency site=%v gaps=%v", site, r.Gaps)
	}
}

func TestCallsRecursion(t *testing.T) {
	dir := inspectFixture(t, map[string]string{
		"go.mod": callsModule,
		"p.go":   "package m\nfunc Self() { Self() }\nfunc Even() { Odd() }\nfunc Odd() { Even() }\nfunc Start() { Even() }\n",
	})
	self := "example.com/m.Self -> example.com/m.Self call p.go:2:15"
	cycle := []string{"example.com/m.Even -> example.com/m.Odd call p.go:3:15", "example.com/m.Odd -> example.com/m.Even call p.go:4:14"}
	for _, callers := range []bool{false, true} {
		checkCalls(t, "self", inspectCalls(t, dir, false, callQuery(t, callers, ".Self", "")).Results[0].Calls, self)
	}
	checkCalls(t, "callees", inspectCalls(t, dir, false, callQuery(t, false, ".Even", "")).Results[0].Calls, cycle...)
	checkCalls(t, "callers", inspectCalls(t, dir, false, callQuery(t, true, ".Even", "")).Results[0].Calls,
		append(slices.Clone(cycle), "example.com/m.Start -> example.com/m.Even call p.go:5:16")...)
}

func TestCallsGenericOrigin(t *testing.T) {
	dir := inspectFixture(t, map[string]string{
		"go.mod": callsModule,
		"p.go":   "package m\nfunc Map[T any](v T) {}\ntype Box[T any] struct{}\nfunc (b *Box[T]) Put() { Map(b) }\nfunc Use() {\n\tMap(1)\n\tMap[string](\"\")\n\t(&Box[int]{}).Put()\n}\n",
	})
	use := []string{
		"example.com/m.Box.Put -> example.com/m.Map call p.go:4:26",
		"example.com/m.Use -> example.com/m.Map call p.go:6:2",
		"example.com/m.Use -> example.com/m.Map call p.go:7:2",
		"example.com/m.Use -> example.com/m.Box.Put call p.go:8:16",
	}
	for _, q := range []CallQuery{callQuery(t, true, ".Map", ""), callQuery(t, false, ".Use", "")} {
		r := inspectCalls(t, dir, false, q)
		checkCalls(t, r.Query, r.Results[0].Calls, use...)
	}
	r := inspectCalls(t, dir, false, callQuery(t, false, ".Use", "example.com/m.Map"))
	checkCalls(t, "path", r.Results[0].Calls, use[1])
}

const unresolvedSource = `package m
type T struct{ Field func() }
func (T) M() {}
type I interface{ M() }
type E interface{ I }
func F() {}
func Result() func() { return nil }
func Seq(yield func(int) bool) {}
func Use(t T, i I, e E, err error, fs []func()) {
	v := t.M
	v()
	_ = T.M
	t.Field()
	fs[0]()
	Result()()
	for range Seq {
	}
	i.M()
	e.M()
	_ = err.Error()
	var local interface{ N() }
	local.N()
	Param(t)
}
func Param[P I](p P) { p.M() }
var Global = F
var Called = func() int { F(); return 0 }()
`

func TestCallsUnresolved(t *testing.T) {
	dir := inspectFixture(t, map[string]string{"go.mod": callsModule, "p.go": unresolvedSource})
	const use = "example.com/m.Use -> "
	r := inspectCalls(t, dir, false, callQuery(t, false, ".Use", ""))
	checkCalls(t, "calls", r.Results[0].Calls,
		use+"example.com/m.Result call p.go:15:2",
		use+"example.com/m.Param call p.go:23:2")
	unresolved := []string{
		use + "example.com/m.T.M value p.go:10:9",
		use + "null dynamic-call p.go:11:2",
		use + "example.com/m.T.M value p.go:12:8",
		use + "null dynamic-call p.go:13:4",
		use + "null dynamic-call p.go:14:7",
		use + "null dynamic-call p.go:15:10",
		use + "null dynamic-call p.go:16:6",
		use + "example.com/m.Seq value p.go:16:12",
		use + "example.com/m.I.M dynamic-call p.go:18:4",
		use + "example.com/m.I.M dynamic-call p.go:19:4",
		use + "null dynamic-call p.go:20:10",
		use + "null dynamic-call p.go:22:8",
		"example.com/m.Param -> example.com/m.I.M dynamic-call p.go:25:26",
	}
	checkCalls(t, "unresolved", r.Results[0].Unresolved, unresolved...)
	for _, to := range []string{"example.com/m.T.M", "example.com/m.I.M", "example.com/m.Seq"} {
		r = inspectCalls(t, dir, false, callQuery(t, false, ".Use", to))
		if *r.Results[0].Found {
			t.Errorf("path to %s=%+v", to, r.Results[0])
		}
		checkCalls(t, "no calls", r.Results[0].Calls)
		checkCalls(t, "no path", r.Results[0].Unresolved, unresolved...)
	}
	r = inspectCalls(t, dir, false, callQuery(t, true, ".F", ""))
	checkCalls(t, "initializer call", r.Results[0].Calls, "example.com/m.package -> example.com/m.F call p.go:27:27")
	checkCalls(t, "initializer value", r.Results[0].Unresolved, "example.com/m.package -> example.com/m.F value p.go:26:14")
}

func TestCallsRangeOverTypeParameter(t *testing.T) {
	dir := inspectFixture(t, map[string]string{
		"go.mod": callsModule,
		"p.go": "package m\ntype Seq interface{ ~func(yield func(int) bool) }\ntype Mixed interface{ Seq | ~[]int }\ntype Items interface{ Mixed; ~[]int }\n" +
			"func Literal[S ~func(yield func(int) bool)](s S) { for range s {} }\n" +
			"func Embedded[S interface{ any; Seq; Mixed }](s S) { for range s {} }\n" +
			"func Slice[S ~[]int](s S) { for range s {} }\n" +
			"func Excluded[S Items](s S) { for range s {} }\n" +
			"func Open[S interface{ any | ~[]int; Seq }](s S) { for range s {} }\n",
	})
	for name, want := range map[string][]string{
		"Literal":  {"example.com/m.Literal -> null dynamic-call p.go:5:56"},
		"Embedded": {"example.com/m.Embedded -> null dynamic-call p.go:6:58"},
		"Open":     {"example.com/m.Open -> null dynamic-call p.go:9:56"},
		"Slice":    nil,
		"Excluded": nil,
	} {
		r := inspectCalls(t, dir, false, callQuery(t, false, "."+name, ""))
		checkCalls(t, name, r.Results[0].Unresolved, want...)
	}
}

func TestCallsIgnoresConversionsAndBuiltins(t *testing.T) {
	dir := inspectFixture(t, map[string]string{
		"go.mod": callsModule,
		"p.go":   "package m\nimport \"unsafe\"\ntype N int\nfunc F(){}\nfunc Use(s string) {\n\t_ = []byte(s)\n\t_ = (N)(1)\n\t_ = len(s) + int(unsafe.Sizeof(s))\n\tfor range s {\n\t}\n\tfunc() { F() }()\n\tdefer (func() { F() })()\n}\n",
	})
	r := inspectCalls(t, dir, false, callQuery(t, false, ".Use", ""))
	checkCalls(t, "calls", r.Results[0].Calls,
		"example.com/m.Use -> example.com/m.F call p.go:11:11",
		"example.com/m.Use -> example.com/m.F call p.go:12:18")
	checkCalls(t, "unresolved", r.Results[0].Unresolved)
}

func TestCallersShowPossibleInterfaceCall(t *testing.T) {
	dir := inspectFixture(t, map[string]string{
		"go.mod": callsModule,
		"p.go": "package m\ntype T struct{}\nfunc (T) Run(int) error { return nil }\nfunc (T) hide() {}\n" +
			"type I interface{ Run(int) error; hide() }\ntype Other interface{ Run() error }\n" +
			"func Use(i I, o Other, f func()) {\n\t_ = i.Run(1)\n\t_ = o.Run()\n\tf()\n\tv := i.Run\n\t_ = v\n\ti.hide()\n}\n",
		"q/q.go": "package q\ntype I interface{ hide() }\nfunc Use(i I) { i.hide() }\n",
	})
	run := inspectCalls(t, dir, false, callQuery(t, true, ".T.Run", "")).Results[0]
	checkCalls(t, "calls", run.Calls)
	checkCalls(t, "possible calls", run.Unresolved,
		"example.com/m.Use -> example.com/m.I.Run dynamic-call p.go:8:8",
		"example.com/m.Use -> example.com/m.I.Run value p.go:11:9")
	hide := inspectCalls(t, dir, false, callQuery(t, true, ".T.hide", "")).Results[0]
	checkCalls(t, "private method", hide.Unresolved, "example.com/m.Use -> example.com/m.I.hide dynamic-call p.go:13:4")
	member := inspectCalls(t, dir, false, callQuery(t, true, ".Other.Run", "")).Results[0]
	checkCalls(t, "interface method", member.Unresolved, "example.com/m.Use -> example.com/m.Other.Run dynamic-call p.go:9:8")
}

// callVariantFixture has a helper that each of two tests compiles again.
func callVariantFixture(t *testing.T) string {
	t.Helper()
	return inspectFixture(t, map[string]string{
		"go.mod":          callsModule,
		"p.go":            "package m\nfunc F() {}\n",
		"p_test.go":       "package m\nfunc Internal() { F() }\n",
		"x_test.go":       "package m_test\nimport \"example.com/m/helper\"\nfunc External() { helper.Use() }\n",
		"helper/h.go":     "package helper\nimport \"example.com/m\"\ntype T struct{}\nfunc (T) Run() {}\ntype I interface{ Run() }\nfunc Use() { m.F() }\nfunc Call(i I) { i.Run() }\n",
		"other/o.go":      "package other\nimport \"example.com/m/helper\"\nfunc Go() { helper.Use() }\n",
		"other/x_test.go": "package other_test\nimport \"example.com/m/other\"\nfunc Outer() { other.Go() }\n",
	})
}

func TestCallsTestCaller(t *testing.T) {
	dir := callVariantFixture(t)
	const variant = ":internal:example.com/m"
	r := inspectCalls(t, dir, false, callQuery(t, true, ".F", ""))
	if len(r.Results) != 1 || strings.Contains(strings.Join(callTexts(r.Results[0].Calls), " "), "_test") {
		t.Fatalf("production=%+v", r.Results)
	}
	r = inspectCalls(t, dir, true, callQuery(t, true, ".F", ""))
	if len(r.Results) != 2 {
		t.Fatalf("variants=%+v", r.Results)
	}
	checkCalls(t, "internal", r.Results[0].Calls,
		"example.com/m"+variant+".Internal -> example.com/m"+variant+".F call p_test.go:2:19",
		"example.com/m/helper:recompiled:example.com/m.Use -> example.com/m"+variant+".F call helper/h.go:6:16",
		"example.com/m_test:external:example.com/m.External -> example.com/m/helper:recompiled:example.com/m.Use call x_test.go:3:26",
	)
	checkCalls(t, "production", r.Results[1].Calls,
		"example.com/m/helper.Use -> example.com/m.F call helper/h.go:6:16",
		"example.com/m/other.Go -> example.com/m/helper.Use call other/o.go:3:20",
		"example.com/m/other_test:external:example.com/m/other.Outer -> example.com/m/other.Go call other/x_test.go:3:22",
	)
}

func TestCallsIncompatibleVariants(t *testing.T) {
	dir := callVariantFixture(t)
	r := inspectCalls(t, dir, true, callQuery(t, false, "/helper.Use", "example.com/m.F"))
	got := []string{}
	for _, result := range r.Results {
		got = append(got, fmt.Sprintf("%s to %s %t %d", declarationText(&result.Declaration), declarationText(result.To), *result.Found, len(result.Calls)))
	}
	want := []string{
		"example.com/m/helper.Use to example.com/m:internal:example.com/m.F false 0",
		"example.com/m/helper.Use to example.com/m.F true 1",
		"example.com/m/helper:recompiled:example.com/m.Use to example.com/m:internal:example.com/m.F true 1",
		"example.com/m/helper:recompiled:example.com/m.Use to example.com/m.F false 0",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
	r = inspectCalls(t, dir, true, callQuery(t, true, "/helper.T.Run", ""))
	if len(r.Results) != 2 {
		t.Fatalf("methods=%+v", r.Results)
	}
	checkCalls(t, "production interface call", r.Results[0].Unresolved, "example.com/m/helper.Call -> example.com/m/helper.I.Run dynamic-call helper/h.go:7:20")
	checkCalls(t, "test interface call", r.Results[1].Unresolved, "example.com/m/helper:recompiled:example.com/m.Call -> example.com/m/helper:recompiled:example.com/m.I.Run dynamic-call helper/h.go:7:20")
}

func TestCallsEqualPaths(t *testing.T) {
	dir := inspectFixture(t, map[string]string{
		"go.mod":   callsModule,
		"p.go":     "package m\nimport (\n\t\"example.com/m/a\"\n\t\"example.com/m/b\"\n)\nfunc Start() {\n\tb.Go()\n\ta.Go()\n\tb.Go()\n\ta.Go()\n}\n",
		"a/a.go":   "package a\nimport \"example.com/m/end\"\nfunc Go() { end.Stop() }\n",
		"b/b.go":   "package b\nimport \"example.com/m/end\"\nfunc Go() { end.Stop() }\n",
		"end/e.go": "package end\nfunc Stop() {}\n",
	})
	roots := loadCallRoots(t, dir, false)
	for range 4 {
		for _, q := range []CallQuery{callQuery(t, false, ".Start", "example.com/m/end.Stop"), callQuery(t, true, "/end.Stop", "example.com/m.Start")} {
			r, err := inspectCallsWithLoader(t.Context(), dir, false, q, graphLoader(roots))
			if err != nil {
				t.Fatal(err)
			}
			checkCalls(t, "first path", r.Results[0].Calls,
				"example.com/m.Start -> example.com/m/a.Go call p.go:8:4",
				"example.com/m/a.Go -> example.com/m/end.Stop call a/a.go:3:17")
		}
		roots = append(roots[1:], roots[0])
	}
}

func TestCallsNoPathAndSelf(t *testing.T) {
	dir := handlerFixture(t)
	r := inspectCalls(t, dir, false, callQuery(t, false, ".Handle", "example.com/m/store.B.Save"))
	if *r.Results[0].Found || r.Results[0].Calls == nil || r.Results[0].Unresolved == nil || len(r.Results[0].Calls) != 0 {
		t.Errorf("no path=%+v", r.Results[0])
	}
	for _, callers := range []bool{false, true} {
		r = inspectCalls(t, dir, false, callQuery(t, callers, ".Handle", "example.com/m.Handle"))
		if !*r.Results[0].Found || len(r.Results[0].Calls) != 0 {
			t.Errorf("same declaration=%+v", r.Results[0])
		}
	}
}

func TestCallsActiveBuild(t *testing.T) {
	dir := inspectFixture(t, map[string]string{
		"go.mod":       callsModule,
		"p.go":         "package m\nfunc Start() { port() }\nfunc Linux() {}\nfunc Windows() {}\n",
		"p_linux.go":   "package m\nfunc port() { Linux() }\n",
		"p_windows.go": "package m\nfunc port() { Windows() }\n",
	})
	t.Setenv("GOARCH", "amd64")
	for goos, target := range map[string]string{"linux": "Linux", "windows": "Windows"} {
		t.Setenv("GOOS", goos)
		r := inspectCalls(t, dir, false, callQuery(t, false, ".Start", ""))
		checkCalls(t, goos, r.Results[0].Calls,
			"example.com/m.Start -> example.com/m.port call p.go:2:16",
			"example.com/m.port -> example.com/m."+target+" call p_"+goos+".go:2:15")
	}
}

func TestCallsSelectionErrors(t *testing.T) {
	dir := inspectFixture(t, map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.27.0\nrequire example.com/m.T v0.0.0\nreplace example.com/m.T => ./dotted\n",
		"p.go":          "package m\nimport d \"example.com/m.T\"\ntype T struct{}\nfunc (T) M() {}\ntype I interface{ N() }\nvar V func()\nfunc F() { d.M() }\n",
		"dotted/go.mod": "module example.com/m.T\n\ngo 1.27.0\n",
		"dotted/p.go":   "package dotted\nfunc M() { Inner() }\nfunc Inner() {}\n",
	})
	for _, tc := range []struct {
		callers      bool
		selector, to string
		want         error
	}{
		{false, ".Missing", "", ErrInspectionNoMatch},
		{false, ".F", "example.com/m.Missing", ErrInspectionNoMatch},
		{true, ".T.M", "", ErrInspectionAmbiguous},
		{false, ".T", "", ErrInspectionFunction},
		{true, ".V", "", ErrInspectionFunction},
		{false, ".F", "example.com/m.V", ErrInspectionFunction},
		{false, ".I.N", "", ErrInspectionFunction},
		{true, ".F", "example.com/m.I.N", ErrInspectionFunction},
		{true, ".I.N", "", nil},
		{false, ".T.Inner", "", ErrInspectionSource},
		{true, ".F", "example.com/m.T.Inner", ErrInspectionSource},
		{true, ".T.Inner", "", nil},
		{false, ".V", "example.com/m.Missing", ErrInspectionFunction},
	} {
		r, err := InspectCalls(t.Context(), dir, false, callQuery(t, tc.callers, tc.selector, tc.to))
		if !errors.Is(err, tc.want) || err != nil && !cmp.Equal(r, CallInspection{}) {
			t.Errorf("%+v = %+v, %v", tc, r, err)
		}
		if err == nil {
			checkCalls(t, tc.selector, r.Results[0].Calls)
		}
	}
}

func TestCallsLoadFailure(t *testing.T) {
	dir := handlerFixture(t)
	q := callQuery(t, false, ".Handle", "")
	roots := loadCallRoots(t, dir, false)
	for _, p := range roots {
		if p.PkgPath == "example.com/m/store" {
			p.TypesInfo.Selections = nil
		}
	}
	for name, tc := range map[string]struct {
		query inspectionLoader
		want  error
	}{
		"load": {func(*packages.Config, ...string) ([]*packages.Package, error) {
			return nil, errors.New("private marker")
		}, ErrInspectionLoad},
		"type map": {graphLoader(roots), ErrInspectionIncomplete},
	} {
		if r, err := inspectCallsWithLoader(t.Context(), dir, false, q, tc.query); !errors.Is(err, tc.want) || !cmp.Equal(r, CallInspection{}) {
			t.Errorf("%s=%+v %v", name, r, err)
		}
	}
	writeFiles(t, dir, map[string]string{"broken.go": "package m\nvar _ = missing\n"})
	if r, err := InspectCalls(t.Context(), dir, false, q); err == nil || !cmp.Equal(r, CallInspection{}) {
		t.Errorf("type error=%+v %v", r, err)
	}
}

func TestCallsCgoGap(t *testing.T) {
	dir := inspectFixture(t, map[string]string{
		"go.mod": callsModule,
		"cgo.go": "package m\n/* int number = 1; */\nimport \"C\"\nvar _ = C.number\nfunc Cgo() { F() }\n",
		"p.go":   "package m\nfunc F() {}\nfunc Use() { F(); Cgo() }\n",
	})
	t.Setenv("CGO_ENABLED", "1")
	roots, err := load(&packages.Config{Context: t.Context(), Dir: dir, Mode: packages.LoadAllSyntax | packages.NeedModule | packages.NeedForTest}, "./...")
	if err != nil {
		if strings.Contains(err.Error(), "C compiler") && strings.Contains(err.Error(), "not found") {
			t.Skip("no C compiler")
		}
		t.Fatal(err)
	}
	r, err := inspectCallsWithLoader(t.Context(), dir, false, callQuery(t, false, ".Use", ""), graphLoader(roots))
	if err != nil || !slices.Contains(r.Gaps, "syntax") || slices.Contains(r.Gaps, "site") {
		t.Fatalf("cgo=%+v %v", r, err)
	}
	checkCalls(t, "typed source", r.Results[0].Calls,
		"example.com/m.Use -> example.com/m.F call p.go:3:14",
		"example.com/m.Use -> example.com/m.Cgo call p.go:3:19")
}

func TestCallsCancelRetry(t *testing.T) {
	dir := handlerFixture(t)
	roots := loadCallRoots(t, dir, false)
	q := callQuery(t, false, ".Handle", "")
	ctx, cancel := context.WithCancel(t.Context())
	canceling := func(c *packages.Config, patterns ...string) ([]*packages.Package, error) {
		cancel()
		return graphLoader(roots)(c, patterns...)
	}
	if r, err := inspectCallsWithLoader(ctx, dir, false, q, canceling); !errors.Is(err, context.Canceled) || !cmp.Equal(r, CallInspection{}) {
		t.Fatalf("canceled=%+v %v", r, err)
	}
	if r, err := inspectCallsWithLoader(t.Context(), dir, false, q, graphLoader(roots)); err != nil || len(r.Results[0].Calls) != 2 {
		t.Fatalf("retry=%+v %v", r, err)
	}
}
