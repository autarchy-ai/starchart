package code

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/go/packages"
)

func implementationFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	t.Setenv("GOOS", "linux")
	t.Setenv("GOARCH", "amd64")
	files["go.mod"] = callsModule
	return inspectFixture(t, files)
}

func inspectImplementations(t *testing.T, dir string, tests bool, selector string) ImplementationsInspection {
	t.Helper()
	r, err := InspectImplementations(t.Context(), dir, tests, selected(t, selector, false))
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != "1" || r.Query != "implementations" {
		t.Fatalf("report=%+v", r)
	}
	return r
}

// typeTextsOf shows the arguments, the match and the declaring type of each method.
func typeTextsOf(r InspectionImplementationResult) []string {
	texts := []string{}
	for _, item := range r.Types {
		parts := []string{fmt.Sprintf("%s%v value=%t pointer=%t", declarationText(&item.Declaration), item.TypeArguments, item.Value, item.Pointer)}
		for _, m := range item.Methods {
			parts = append(parts, m.Name+"="+declarationText(m.Declaration))
		}
		texts = append(texts, strings.Join(parts, " "))
	}
	return texts
}

func checkTypes(t *testing.T, name string, r InspectionImplementationResult, want ...string) {
	t.Helper()
	if diff := cmp.Diff(append([]string{}, want...), typeTextsOf(r)); diff != "" {
		t.Errorf("%s types: %s", name, diff)
	}
}

// useTexts shows the kind and the site of each use.
func useTexts(uses []InspectionReference) []string {
	texts := []string{}
	for _, u := range uses {
		from := u.From.Kind
		if u.From.Name != nil {
			from = *u.From.Name
		}
		texts = append(texts, fmt.Sprintf("%s %s:%d:%d %s", u.Use, u.Site.File, u.Site.Line, u.Site.Column, from))
	}
	return texts
}

func checkUses(t *testing.T, name string, got []InspectionReference, want ...string) {
	t.Helper()
	if diff := cmp.Diff(append([]string{}, want...), useTexts(got)); diff != "" {
		t.Errorf("%s uses: %s", name, diff)
	}
}

func usesOf(t *testing.T, r InspectionImplementationResult, name string) []InspectionReference {
	t.Helper()
	for _, item := range r.Types {
		if item.Declaration.Name == name {
			return item.Uses
		}
	}
	t.Fatalf("no type %s in %v", name, typeTextsOf(r))
	return nil
}

func TestImplementationTypes(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"api/api.go": "package api\ntype Getter interface { Get() int }\ntype Wide interface { Getter; Close() error }\n",
		"base/b.go":  "package base\ntype Base struct{}\nfunc (Base) Get() int { return 1 }\ntype Pointer struct{}\nfunc (*Pointer) Get() int { return 1 }\n",
		"m.go": `package m
import (
	"example.com/m/api"
	"example.com/m/base"
)
type Promoted struct { base.Base }
type Deep struct { *Promoted }
type ByPointer struct { base.Pointer }
type Embedded struct { api.Getter }
type literal = interface { Get() int }
type Literal struct { literal }
type Wrong struct{}
func (Wrong) Get() string { return "" }
type Extra struct{}
func (Extra) Get(int) int { return 0 }
type Ambiguous struct { base.Base; base.Pointer }
type Other interface { Get() int }
type Alias = Promoted
type none struct{}
func Local() { type Inner struct { base.Base }; _ = Inner{} }
`,
	})
	r := inspectImplementations(t, dir, false, "example.com/m/api.Getter")
	if len(r.Results) != 1 || len(r.Gaps) != 0 {
		t.Fatalf("report=%+v", r)
	}
	checkTypes(t, "getter", r.Results[0],
		"example.com/m.ByPointer[] value=false pointer=true Get=example.com/m/base.Pointer.Get",
		"example.com/m.Deep[] value=true pointer=true Get=example.com/m/base.Base.Get",
		"example.com/m.Embedded[] value=true pointer=true Get=example.com/m/api.Getter.Get",
		"example.com/m.Literal[] value=true pointer=true Get=null",
		"example.com/m.Promoted[] value=true pointer=true Get=example.com/m/base.Base.Get",
		"example.com/m/base.Base[] value=true pointer=true Get=example.com/m/base.Base.Get",
		"example.com/m/base.Pointer[] value=false pointer=true Get=example.com/m/base.Pointer.Get",
	)
	method := r.Results[0].Types[4].Methods[0].Declaration
	if diff := cmp.Diff(&InspectionSite{File: "base/b.go", Line: 3, Column: 13}, method.Site); diff != "" || method.Kind != declarationMethod {
		t.Errorf("promoted method=%+v %s", method, diff)
	}
	if kind := r.Results[0].Types[2].Methods[0].Declaration.Kind; kind != declarationInterfaceMethod {
		t.Errorf("embedded interface method=%s", kind)
	}
	for _, item := range r.Results[0].Types {
		if item.Uses == nil || len(item.Uses) != 0 {
			t.Errorf("%s has uses %v", item.Declaration.Name, item.Uses)
		}
	}
	r = inspectImplementations(t, dir, false, "example.com/m/api.Wide")
	checkTypes(t, "wide", r.Results[0])
	if _, err := InspectImplementations(t.Context(), dir, false, selected(t, "example.com/m.Promoted", false)); !errors.Is(err, ErrInspectionInterface) {
		t.Errorf("concrete selector=%v", err)
	}
	if _, err := InspectImplementations(t.Context(), dir, false, selected(t, "example.com/m.Missing", false)); !errors.Is(err, ErrInspectionNoMatch) {
		t.Errorf("missing selector=%v", err)
	}
}

const useSource = `package m
import "strconv"
type I interface { M() }
type Same interface { M() }
type Wide interface { I; N() }
type Twin interface { Same; I }
type Def I
type T struct{}
func (T) M() {}
func (T) N() {}
type P struct{}
func (*P) M() {}
type Unused struct{}
func (Unused) M() {}
func take(I, ...I) {}
func pair() (T, *P) { return T{}, nil }
func both(I, I) {}
var global I = T{}
func Assign(m map[string]T, c chan T) {
	var i I
	i = &P{}
	i, ok := T{}, true
	i, ok = m[""]
	i, ok = <-c
	i, i = pair()
	for _, i = range []T{{}} {
	}
	for i = range c {
	}
	for i = range func(func(T) bool) {} {
	}
	_, _ = i, ok
}
func Argument() {
	take(T{}, &P{}, T{})
	take(nil, []I{T{}}...)
	both(pair())
	_ = append([]I{}, T{})
	I.M(T{})
}
func Return() (I, error) {
	_ = func() Same { return T{} }
	_ = func() I { return &P{} }
	return T{}, strconv.ErrRange
}
func Several() (I, I) { return pair() }
func Literal(c chan<- I) {
	_ = struct { A I; B Same }{T{}, T{}}
	_ = struct { A I }{A: T{}}
	_ = []*struct { A I }{{A: T{}}}
	_ = map[I]I{T{}: &P{}}
	_ = [2]I{1: T{}}
	c <- T{}
}
func Convert() { _ = I(T{}); _ = I(I(T{})) }
func Embeds() {
	var _ Wide = T{}
	var _ Def = T{}
	var _ Twin = T{}
	var _ Same = T{}
}
func Elsewhere() {
	type local struct { T }
	var _ I = local{}
	var _ I = struct { T }{}
	var w Wide
	var _ I = w
	var _ I = Same(nil)
}
func generic[A I](a A) { var _ I = a }
func Compare(v any, i I) {
	generic(T{})
	_, _ = v.(I)
	_ = i == T{}
	switch v.(type) { case I: }
}
`

func TestImplementationUses(t *testing.T) {
	dir := implementationFixture(t, map[string]string{"u.go": useSource})
	r := inspectImplementations(t, dir, false, "example.com/m.I")
	if len(r.Gaps) != 0 {
		t.Errorf("gaps=%v", r.Gaps)
	}
	checkUses(t, "T", usesOf(t, r.Results[0], "T"),
		"assignment u.go:18:16 package",
		"assignment u.go:22:11 Assign",
		"assignment u.go:23:10 Assign",
		"assignment u.go:24:10 Assign",
		"assignment u.go:25:9 Assign",
		"assignment u.go:26:19 Assign",
		"assignment u.go:28:16 Assign",
		"assignment u.go:30:16 Assign",
		"argument u.go:35:7 Argument",
		"argument u.go:35:18 Argument",
		"assignment u.go:36:16 Argument",
		"argument u.go:37:7 Argument",
		"argument u.go:38:20 Argument",
		"argument u.go:39:6 Argument",
		"return u.go:44:9 Return",
		"return u.go:46:32 Several",
		"assignment u.go:48:29 Literal",
		"assignment u.go:49:24 Literal",
		"assignment u.go:50:28 Literal",
		"assignment u.go:51:14 Literal",
		"assignment u.go:52:14 Literal",
		"assignment u.go:53:7 Literal",
		"conversion u.go:55:24 Convert",
		"conversion u.go:55:38 Convert",
		"assignment u.go:57:15 Embeds",
		"assignment u.go:58:14 Embeds",
		"assignment u.go:59:15 Embeds",
		"type-argument u.go:72:2 Compare",
	)
	checkUses(t, "P", usesOf(t, r.Results[0], "P"),
		"assignment u.go:21:6 Assign",
		"assignment u.go:25:9 Assign",
		"argument u.go:35:12 Argument",
		"argument u.go:37:7 Argument",
		"return u.go:43:24 Return",
		"return u.go:46:32 Several",
		"assignment u.go:51:19 Literal",
	)
	checkUses(t, "Unused", usesOf(t, r.Results[0], "Unused"))
	checkUses(t, "other", r.Results[0].OtherUses, "assignment u.go:64:12 Elsewhere", "assignment u.go:65:12 Elsewhere")
	checkCalls(t, "unresolved", r.Results[0].Unresolved, "example.com/m.Argument -> example.com/m.I.M dynamic-call u.go:39:4")
	r = inspectImplementations(t, dir, false, "example.com/m.Same")
	checkUses(t, "Same", usesOf(t, r.Results[0], "T"),
		"return u.go:42:27 Return", "assignment u.go:48:34 Literal", "assignment u.go:59:15 Embeds", "assignment u.go:60:15 Embeds")
}

func TestImplementationUnresolved(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"i.go": "package m\ntype Base interface { Close() }\ntype I interface { Base; M() }\ntype T struct{}\nfunc (T) M() {}\nfunc (T) Close() {}\n",
		"u.go": "package m\nfunc Use(i I, b Base) {\n\ti.M()\n\tf := i.M\n\tf()\n\tb.Close()\n\tT{}.M()\n}\ntype S struct { I }\nfunc (s S) Run() { s.M() }\n",
	})
	r := inspectImplementations(t, dir, false, "example.com/m.I")
	checkTypes(t, "embedding", r.Results[0],
		"example.com/m.S[] value=true pointer=true Close=example.com/m.Base.Close M=example.com/m.I.M",
		"example.com/m.T[] value=true pointer=true Close=example.com/m.T.Close M=example.com/m.T.M")
	for _, item := range r.Results[0].Types {
		checkUses(t, item.Declaration.Name, item.Uses)
	}
	checkCalls(t, "unresolved", r.Results[0].Unresolved,
		"example.com/m.Use -> example.com/m.I.M dynamic-call u.go:3:4",
		"example.com/m.Use -> example.com/m.I.M value u.go:4:9",
		"example.com/m.Use -> example.com/m.Base.Close dynamic-call u.go:6:4",
		"example.com/m.S.Run -> example.com/m.I.M dynamic-call u.go:10:22")
}

const genericSource = `package m
type Store[A any] interface { Get() A }
type IntStore = Store[int]
type Named Store[int]
type Constraint interface { ~int; Get() int }
type Comparable interface { comparable }
type All[A any] struct{}
func (All[A]) Get() int { return 0 }
type Box[A any] struct { v A }
func (b *Box[A]) Get() A { return b.v }
type Bad[A any] struct{}
func (Bad[A]) Get() string { return "" }
type Absent[A any] struct{}
func (Absent[A]) Set(A) {}
type Outer[A any] struct { inner Box[A] }
type BoxAlias[A any] = Box[A]
type IntBox = BoxAlias[int]
var _ Box[string]
var _ IntStore = &(&Outer[int]{}).inner
func Use(a Store[int], b Store[string]) { a.Get(); b.Get() }
func Open[A any]() { var _ Store[A] = &Box[A]{} }
func OpenMatch[A any]() { var _ IntStore = All[A]{} }
type Phantom[A, B any] struct{}
func (Phantom[A, B]) Get() A { var a A; return a }
func OpenPhantom[B any]() { var _ IntStore = Phantom[int, []B]{} }
`

func TestImplementationGenerics(t *testing.T) {
	dir := implementationFixture(t, map[string]string{"g.go": genericSource})
	r := inspectImplementations(t, dir, false, "example.com/m.IntStore")
	if !slices.Equal(r.Gaps, []string{"instances"}) || r.Results[0].Interface.Name != "IntStore" {
		t.Errorf("interface=%+v gaps=%v", r.Results[0].Interface, r.Gaps)
	}
	checkTypes(t, "alias", r.Results[0],
		"example.com/m.All[] value=true pointer=true Get=example.com/m.All.Get",
		"example.com/m.Box[int] value=false pointer=true Get=example.com/m.Box.Get")
	checkUses(t, "All", usesOf(t, r.Results[0], "All"), "assignment g.go:22:44 OpenMatch")
	checkUses(t, "Box", usesOf(t, r.Results[0], "Box"), "assignment g.go:19:18 package")
	checkUses(t, "open instance", r.Results[0].OtherUses, "assignment g.go:25:46 OpenPhantom")
	checkCalls(t, "instance", r.Results[0].Unresolved, "example.com/m.Use -> example.com/m.Store.Get dynamic-call g.go:20:45")
	for _, unsupported := range []string{"Store", "Constraint", "Comparable"} {
		r = inspectImplementations(t, dir, false, "example.com/m."+unsupported)
		result := r.Results[0]
		if !slices.Equal(r.Gaps, []string{"types"}) || len(result.Types)+len(result.OtherUses)+len(result.Unresolved) != 0 || result.Types == nil || result.OtherUses == nil || result.Unresolved == nil {
			t.Errorf("%s=%+v", unsupported, r)
		}
	}
	dir = implementationFixture(t, map[string]string{
		"g.go": "package m\ntype I interface { Get() int }\ntype Bad[A any] struct{}\nfunc (Bad[A]) Get() string { return \"\" }\ntype Absent[A any] struct{}\nfunc (Absent[A]) Get(A) {}\ntype J interface { I; Set() }\n",
	})
	if r = inspectImplementations(t, dir, false, "example.com/m.J"); len(r.Gaps) != 0 || len(r.Results[0].Types) != 0 {
		t.Errorf("impossible instances=%+v", r)
	}
}

// TestImplementationInferredInstance finds an instance that only a use site has.
func TestImplementationInferredInstance(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"g.go": "package m\ntype I interface { Get() int }\ntype Box[A any] struct { v A }\nfunc (b Box[A]) Get() A { return b.v }\ntype Holder[A any] struct { B Box[A] }\nvar H Holder[int]\nvar _ I = H.B\nvar _ I = H.B\n",
	})
	r := inspectImplementations(t, dir, false, "example.com/m.I")
	checkTypes(t, "inferred", r.Results[0], "example.com/m.Box[int] value=true pointer=true Get=example.com/m.Box.Get")
	checkUses(t, "inferred", r.Results[0].Types[0].Uses, "assignment g.go:7:11 package", "assignment g.go:8:11 package")
}

func TestImplementationVariants(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"m.go":         "package m\ntype V struct{}\ntype I interface { M(V) }\ntype T struct{}\nfunc (T) M(V) {}\nvar _ I = T{}\n",
		"in_test.go":   "package m\ntype Fake struct{}\nfunc (Fake) M(V) {}\nfunc use() { var _ I = Fake{} }\n",
		"ex_test.go":   "package m_test\nimport \"example.com/m\"\ntype Outside struct{}\nfunc (Outside) M(m.V) {}\n",
		"other/o.go":   "package other\ntype Free struct{}\nfunc (Free) Read([]byte) (int, error) { return 0, nil }\n",
		"o2/o_test.go": "package o2\ntype TestReader struct{}\nfunc (TestReader) Read([]byte) (int, error) { return 0, nil }\n",
	})
	const production, internal, external = "example.com/m", "example.com/m:internal:example.com/m", "example.com/m_test:external:example.com/m"
	r := inspectImplementations(t, dir, false, "example.com/m.I")
	if len(r.Results) != 1 || r.Scope.Tests {
		t.Fatalf("production=%+v", r)
	}
	r = inspectImplementations(t, dir, true, "example.com/m.I")
	if len(r.Results) != 2 || !r.Scope.Tests {
		t.Fatalf("variants=%+v", r)
	}
	for _, result := range r.Results {
		if result.Interface.Package.Variant == productionVariant {
			checkTypes(t, "production", result, production+".T[] value=true pointer=true M="+production+".T.M")
			checkUses(t, "production", usesOf(t, result, "T"), "assignment m.go:6:11 package")
			continue
		}
		checkTypes(t, "internal", result,
			internal+".Fake[] value=true pointer=true M="+internal+".Fake.M",
			internal+".T[] value=true pointer=true M="+internal+".T.M",
			external+".Outside[] value=true pointer=true M="+external+".Outside.M")
		checkUses(t, "internal", usesOf(t, result, "Fake"), "assignment in_test.go:4:24 use")
	}
	r = inspectImplementations(t, dir, true, "io.Reader")
	if len(r.Results) != 1 || !slices.Equal(r.Gaps, []string{"site"}) {
		t.Fatalf("dependency=%+v", r)
	}
	checkTypes(t, "dependency", r.Results[0],
		"example.com/m/o2:internal:example.com/m/o2.TestReader[] value=true pointer=true Read=example.com/m/o2:internal:example.com/m/o2.TestReader.Read",
		"example.com/m/other.Free[] value=true pointer=true Read=example.com/m/other.Free.Read")
}

// TestImplementationIncompatibleCopies keeps an empty interface apart from the types of other builds.
func TestImplementationIncompatibleCopies(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"m.go":      "package m\ntype I interface { M() }\ntype T struct{}\nfunc (T) M() {}\n",
		"m_test.go": "package m\ntype Fake struct{}\nfunc (Fake) M() {}\n",
	})
	r := inspectImplementations(t, dir, true, "example.com/m.I")
	for _, result := range r.Results {
		for _, item := range result.Types {
			if diff := cmp.Diff(result.Interface.Package, item.Declaration.Package); diff != "" {
				t.Errorf("mixed copies: %s", diff)
			}
		}
	}
	if len(r.Results) != 2 || len(r.Results[0].Types)+len(r.Results[1].Types) != 3 {
		t.Errorf("results=%+v", r.Results)
	}
}

func TestImplementationEmptyInterface(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"m.go": "package m\ntype Empty interface{}\ntype T struct{}\ntype P *T\nvar _ Empty = T{}\nvar _ any = T{}\nvar _ Empty = 1\nvar _ Empty = new(new(T))\nvar i Empty\nfunc F() { for i = range 3 {}; for i = range \"s\" {}; for i, i = range [1]T{} {}; for i = range map[string]int{} {}; for i, i = range &[1]int{} {} }\nfunc Panic() { panic(T{}) }\n",
	})
	r := inspectImplementations(t, dir, false, "example.com/m.Empty")
	checkTypes(t, "empty", r.Results[0], "example.com/m.P[] value=true pointer=true", "example.com/m.T[] value=true pointer=true")
	checkUses(t, "empty", usesOf(t, r.Results[0], "T"), "assignment m.go:5:15 package", "assignment m.go:10:71 F")
	checkUses(t, "other", r.Results[0].OtherUses,
		"assignment m.go:7:15 package", "assignment m.go:8:15 package",
		"assignment m.go:10:26 F", "assignment m.go:10:46 F", "assignment m.go:10:71 F",
		"assignment m.go:10:96 F", "assignment m.go:10:134 F", "assignment m.go:10:134 F")
}

func TestImplementationCgo(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"cgo.go": "package m\n/* struct number { int n; }; */\nimport \"C\"\ntype FromC struct { v C.struct_number }\n",
		"p.go":   "package m\ntype Empty interface{}\ntype T struct{}\n",
	})
	t.Setenv("CGO_ENABLED", "1")
	r, err := InspectImplementations(t.Context(), dir, false, selected(t, "example.com/m.Empty", false))
	if errors.Is(err, ErrInspectionLoad) {
		t.Skip("no C compiler")
	}
	if err != nil {
		t.Fatal(err)
	}
	checkTypes(t, "cgo", r.Results[0], "example.com/m.FromC[] value=true pointer=true", "example.com/m.T[] value=true pointer=true")
	if !slices.Equal(r.Gaps, []string{"site", "syntax"}) {
		t.Errorf("gaps=%v", r.Gaps)
	}
}

func TestImplementationFailures(t *testing.T) {
	dir := implementationFixture(t, map[string]string{"u.go": useSource})
	roots := loadCallRoots(t, dir)
	iface := selected(t, "example.com/m.I", false)
	first, err := inspectImplementationsWithLoader(t.Context(), dir, false, iface, graphLoader(roots))
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	again, err := json.Marshal(inspectImplementations(t, dir, false, "example.com/m.I"))
	if err != nil || strings.Contains(string(want), dir) {
		t.Fatalf("report=%s %v", want, err)
	}
	var a, b ImplementationsInspection
	if json.Unmarshal(want, &a) != nil || json.Unmarshal(again, &b) != nil || !cmp.Equal(a.Results, b.Results) {
		t.Errorf("reports differ: %s", cmp.Diff(a.Results, b.Results))
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = inspectImplementationsWithLoader(ctx, dir, false, iface, graphLoader(roots)); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled=%v", err)
	}
	corrupt := func(name string, change func(*packages.Package)) {
		p := *roots[0]
		info := *p.TypesInfo
		p.TypesInfo = &info
		change(&p)
		if _, err := inspectImplementationsWithLoader(t.Context(), dir, false, iface, graphLoader([]*packages.Package{&p})); !errors.Is(err, ErrInspectionIncomplete) {
			t.Errorf("%s=%v", name, err)
		}
	}
	corrupt("instances", func(p *packages.Package) { p.TypesInfo.Instances = nil })
	corrupt("types", func(p *packages.Package) { p.TypesInfo.Types = map[ast.Expr]types.TypeAndValue{} })
	corrupt("dependency", func(p *packages.Package) {
		dependency := *p.Imports["strconv"]
		dependency.TypesInfo = nil
		p.Imports = map[string]*packages.Package{"strconv": &dependency}
	})
	corrupt("invalid type", func(p *packages.Package) {
		p.Types.Scope().Insert(types.NewTypeName(token.NoPos, p.Types, "BadNil", nil))
	})
}

// TestImplementationOverlap selects each of two embedded interfaces with one method name.
func TestImplementationOverlap(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"m.go": "package m\ntype A interface { M() }\ntype B interface { M() }\ntype Both interface { A; B }\ntype T struct{}\nfunc (T) M() {}\nvar _ Both = T{}\nfunc Use(b Both, o interface{ M() }) { b.M(); o.M() }\ntype G struct{}\nfunc (G) Do[X any](x X, a A) {}\nfunc Generic() { G{}.Do(1, T{}) }\n",
	})
	for name, uses := range map[string][]string{
		"A": {"assignment m.go:7:14 package", "argument m.go:11:28 Generic"},
		"B": {"assignment m.go:7:14 package"},
	} {
		r := inspectImplementations(t, dir, false, "example.com/m."+name)
		checkUses(t, name, usesOf(t, r.Results[0], "T"), uses...)
		if got := r.Results[0].Unresolved; len(got) != 1 || got[0].Site.Column != 42 || got[0].Callee.Kind != declarationInterfaceMethod {
			t.Errorf("%s unresolved=%v", name, callTexts(got))
		}
	}
}

// TestImplementationTypeArguments keeps an instance with a type parameter out of the list.
func TestImplementationTypeArguments(t *testing.T) {
	arguments := []string{"%s", "Pair[%s]", "PairAlias[%s]", "map[%s]int", "map[string]%s", "[]%s", "func(%s)", "func() %s", "struct { X %s }", "interface { M(%s) }"}
	open := []string{"package m\ntype I interface { Get() int }\ntype Box[A, B any] struct{}\nfunc (Box[A, B]) Get() (a A) { return a }\ntype Pair[A any] struct{}\ntype PairAlias[A any] = Pair[A]\nfunc Open[P comparable]() {"}
	closed := []string{"package m\nfunc Closed() {"}
	want := []string{}
	for i, argument := range arguments {
		open = append(open, "\tvar _ I = Box[int, "+fmt.Sprintf(argument, "P")+"]{}")
		closed = append(closed, "\tvar _ I = Box[int, "+fmt.Sprintf(argument, "bool")+"]{}")
		want = append(want, fmt.Sprintf("assignment open.go:%d:12 Open", i+8))
	}
	dir := implementationFixture(t, map[string]string{
		"open.go": strings.Join(open, "\n") + "\n}\n", "closed.go": strings.Join(closed, "\n") + "\n}\n",
	})
	r := inspectImplementations(t, dir, false, "example.com/m.I")
	checkUses(t, "open", r.Results[0].OtherUses, want...)
	texts := []string{}
	for _, item := range r.Results[0].Types {
		texts = append(texts, item.TypeArguments[1])
		if len(item.Uses) == 0 {
			t.Errorf("no use of %v", item.TypeArguments)
		}
	}
	// The alias and its type are one instance.
	if diff := cmp.Diff([]string{
		"[]bool", "bool", "example.com/m.Pair[bool]", "func() bool", "func(bool)", "interface{M(bool)}", "map[bool]int", "map[string]bool", "struct{X bool}",
	}, texts); diff != "" {
		t.Errorf("type arguments: %s", diff)
	}
}

func TestImplementationVariadic(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"m.go": "package m\ntype I interface { M() }\ntype T struct{}\nfunc (T) M() {}\nfunc pair() (T, T) { return T{}, T{} }\nfunc many(...I) {}\nfunc Use[F func(I)](f F, ts []T) {\n\tmany(pair())\n\tmany()\n\tf(T{})\n\tfor _, i := range ts { _ = i }\n\t_ = append([]byte(nil), \"text\"...)\n}\nfunc Range[S []T](s S) { var i I; for _, i = range s { _ = i } }\n",
	})
	r := inspectImplementations(t, dir, false, "example.com/m.I")
	checkUses(t, "variadic", usesOf(t, r.Results[0], "T"), "argument m.go:8:7 Use", "argument m.go:8:7 Use")
}

// TestImplementationPhantomInstance uses an interface whose method signature does not show its instance.
func TestImplementationPhantomInstance(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"m.go": "package m\ntype Marker[A any] interface { M() }\ntype IntMarker = Marker[int]\ntype Wide[A any] interface { Marker[A] }\ntype T struct{}\nfunc (T) M() {}\nfunc Open[A any]() { var i Marker[A] = T{}; i.M() }\nfunc Other(i Marker[string]) { i.M(); i = T{} }\nfunc Same(i Marker[int], w Wide[int]) { i.M(); w.M(); i = T{}; w = T{} }\n",
	})
	r := inspectImplementations(t, dir, false, "example.com/m.IntMarker")
	checkUses(t, "T", usesOf(t, r.Results[0], "T"), "assignment m.go:9:59 Same", "assignment m.go:9:68 Same")
	checkCalls(t, "unresolved", r.Results[0].Unresolved,
		"example.com/m.Same -> example.com/m.Marker.M dynamic-call m.go:9:43",
		"example.com/m.Same -> example.com/m.Marker.M dynamic-call m.go:9:50")
}

// TestImplementationIdenticalInstances reverses the order of two identical type arguments.
func TestImplementationIdenticalInstances(t *testing.T) {
	const (
		declarations = "package m\ntype I interface { Get() int }\ntype Box[A, B any] struct{}\nfunc (Box[A, B]) Get() (a A) { return a }\ntype Marker[A any] interface { N() }\n"
		open         = "package m\nfunc Open[P any]() { var _ I = Box[int, interface{ Marker[P] }]{} }\n"
		closed       = "package m\nfunc Closed() { var _ I = Box[int, interface{ Marker[bool] }]{} }\n"
	)
	for _, files := range []map[string]string{
		{"a.go": open, "b.go": closed, "m.go": declarations},
		{"a.go": closed, "b.go": open, "m.go": declarations},
	} {
		r := inspectImplementations(t, implementationFixture(t, files), false, "example.com/m.I")
		if len(r.Results[0].Types) != 1 || len(r.Results[0].Types[0].Uses) != 2 || len(r.Results[0].OtherUses) != 0 {
			t.Errorf("results=%+v", r.Results)
			continue
		}
		if got := r.Results[0].Types[0].TypeArguments; !slices.Equal(got, []string{"int", "interface{N()}"}) {
			t.Errorf("type arguments=%q", got)
		}
	}
}

// TestImplementationRelation separates a declared relation from a shared method.
func TestImplementationRelation(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"m.go": `package m
import "io"
type RW struct { io.ReadWriteCloser }
type Closer interface { io.Closer }
type FromCloser Closer
type A interface { X() }
type B interface { X() }
type Both interface { A; B }
type Empty interface {}
type FromEmpty Empty
type V struct{}
func (V) X() {}
var _ io.ReadWriteCloser = RW{}
var _ io.Closer = RW{}
var _ Closer = RW{}
var _ FromCloser = RW{}
var _ A = V{}
var _ B = V{}
var _ Both = V{}
var _ Empty = V{}
var _ FromEmpty = V{}
var _ any = V{}
type S struct { Both }
func Calls[Q Both](s *S, q Q) { s.X(); q.X() }
`,
	})
	loader := graphLoader(loadCallRoots(t, dir))
	inspect := func(selector string) InspectionImplementationResult {
		r, err := inspectImplementationsWithLoader(t.Context(), dir, false, selected(t, selector, false), loader)
		if err != nil {
			t.Fatal(err)
		}
		return r.Results[0]
	}
	for selector, want := range map[string][]string{
		"io.ReadWriter":            {},
		"io.Closer":                {"assignment m.go:13:28 package", "assignment m.go:14:19 package", "assignment m.go:15:16 package", "assignment m.go:16:20 package"},
		"example.com/m.Closer":     {"assignment m.go:15:16 package", "assignment m.go:16:20 package"},
		"example.com/m.FromCloser": {"assignment m.go:16:20 package"},
	} {
		checkUses(t, selector, usesOf(t, inspect(selector), "RW"), want...)
	}
	for name, want := range map[string][]string{
		"A":         {"assignment m.go:17:11 package", "assignment m.go:19:14 package"},
		"B":         {"assignment m.go:18:11 package", "assignment m.go:19:14 package"},
		"Both":      {"assignment m.go:19:14 package"},
		"Empty":     {"assignment m.go:20:15 package", "assignment m.go:21:19 package"},
		"FromEmpty": {"assignment m.go:21:19 package"},
	} {
		r := inspect("example.com/m." + name)
		checkUses(t, name, usesOf(t, r, "V"), want...)
		wantCalls := 2
		if strings.HasSuffix(name, "Empty") {
			wantCalls = 0
		}
		if calls := r.Unresolved; len(calls) != wantCalls {
			t.Errorf("%s calls=%v", name, callTexts(calls))
		}
	}
}

// TestImplementationConstraints records the type arguments that a constraint requires.
func TestImplementationConstraints(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"m.go": `package m
type I interface { M() }
type Number interface { ~int; I }
type T struct{}
func (T) M() {}
type N int
func (N) M() {}
type Set[E I] struct{}
func (*Set[E]) Add(E) {}
type SetAlias[E I] = Set[E]
func Run[A I, B any](a A, b B) { Run(a, b) }
func Sum[A Number](A) {}
func Use() {
	Run(T{}, T{})
	_ = Run[*T, T]
	(&Set[T]{}).Add(T{})
	var _ SetAlias[T]
	Sum(N(1))
	Set[T]{}.Do(T{})
}
func (Set[E]) Do[X I](X) {}
func Any[A any](A) {}
func NoUse() { Any(T{}) }
`,
	})
	r := inspectImplementations(t, dir, false, "example.com/m.I")
	checkUses(t, "T", usesOf(t, r.Results[0], "T"),
		"type-argument m.go:14:2 Use", "type-argument m.go:15:6 Use", "type-argument m.go:16:4 Use",
		"type-argument m.go:17:8 Use", "type-argument m.go:19:2 Use", "type-argument m.go:19:11 Use")
	checkUses(t, "N", usesOf(t, r.Results[0], "N"), "type-argument m.go:18:2 Use")
	checkUses(t, "other", r.Results[0].OtherUses)
}

// TestImplementationInstanceArguments applies the type arguments of a generic
// declaration to its constraints and its source type.
func TestImplementationInstanceArguments(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"m.go": `package m
type Store[A any] interface { Get() A }
type Def[A any] Store[A]
type Twice[A any] Def[A]
type Lit[A any] interface { Store[A] }
type Alias[A any] = Store[A]
type List[A any] Store[[]A]
type T struct{}
func (T) Get() (v int) { return }
type L struct{}
func (L) Get() (v []int) { return }
type Set[E any] struct{}
func (Set[E]) Do[S Store[E]](S) {}
func Load[E any, S Store[E]](S) {}
func Embed[E any, S interface { Lit[E] }](S) {}
func Same[E any, S Alias[E]](S) {}
func Slice[E any, S Store[[]E]](S) {}
func Open[P any](d Def[P], s Store[P]) { d = s; Load[P](s) }
var _ Def[int] = T{}
var _ Twice[int] = T{}
var _ Lit[int] = T{}
var _ List[int] = L{}
func Use() {
	Load[int](T{})
	Embed[int](T{})
	Same[int](T{})
	Set[int]{}.Do(T{})
	Slice[int](L{})
	Load[[]int](L{})
}
`,
		"forms.go": `package m
type IntStore = Store[int]
type ListStore = Store[[]int]
type TextStore = Store[string]
`,
	})
	loader := graphLoader(loadCallRoots(t, dir))
	for selector, want := range map[string]struct {
		name string
		uses []string
	}{
		"IntStore": {"T", []string{
			"assignment m.go:19:18 package", "assignment m.go:20:20 package", "assignment m.go:21:18 package",
			"type-argument m.go:24:2 Use", "type-argument m.go:25:2 Use", "type-argument m.go:26:2 Use", "type-argument m.go:27:13 Use",
		}},
		"ListStore": {"L", []string{"assignment m.go:22:19 package", "type-argument m.go:28:2 Use", "type-argument m.go:29:2 Use"}},
	} {
		r, err := inspectImplementationsWithLoader(t.Context(), dir, false, selected(t, "example.com/m."+selector, false), loader)
		if err != nil {
			t.Fatal(err)
		}
		checkUses(t, selector, usesOf(t, r.Results[0], want.name), want.uses...)
		checkUses(t, "other", r.Results[0].OtherUses)
	}
}

// TestSubstitute gives each type form that can contain a type parameter.
func TestSubstitute(t *testing.T) {
	dir := implementationFixture(t, map[string]string{
		"m.go": `package m
type Box[A any] struct{}
type BoxAlias[A any] = Box[A]
type Pair[A comparable] struct {
	A *A; B []A; C [2]A; D map[A]A2[A]; E <-chan A; F func(A, ...A) A
	G struct { X A "tag" }; H interface { M(A) A }; I interface { Marker[A] }; J Box[A]; K BoxAlias[A]; L int
}
type A2[A any] []A
type Marker[A any] interface { N(A) }
type Want = Pair[int]
`,
	})
	scope := loadCallRoots(t, dir)[0].Types.Scope()
	pair, isNamed := scope.Lookup("Pair").Type().(*types.Named)
	generic, isStruct := scope.Lookup("Pair").Type().Underlying().(*types.Struct)
	want, isInstance := scope.Lookup("Want").Type().Underlying().(*types.Struct)
	if !isNamed || !isStruct || !isInstance {
		t.Fatal("the fixture types have an incorrect form")
	}
	for i := range want.NumFields() {
		source := generic.Field(i).Type()
		got := substitute(source, pair.TypeParams(), []types.Type{types.Typ[types.Int]})
		if !types.Identical(got, want.Field(i).Type()) {
			t.Errorf("%s: got %s, want %s", want.Field(i).Name(), got, want.Field(i).Type())
		}
	}
}

// TestImplementationOpenSites adds a gap when a type argument decides if a site
// needs the selected instance.
func TestImplementationOpenSites(t *testing.T) {
	bodies := map[string]struct {
		source string
		gap    bool
	}{
		"assignment":        {"func Open[A any]() { var _ Marker[A] = T{} }", true},
		"call":              {"func Open[A any](i Marker[A]) { i.M() }", true},
		"value":             {"func Open[A any](i Wide[A]) { _ = i.M }", true},
		"definition":        {"func Open[A any]() { var _ Def[A] = T{} }", true},
		"impossible":        {"func Open[A any]() { var _ Def[[]A] = T{} }", false},
		"local definition":  {"func Open[A any]() { type L Marker[A]; var _ L = T{} }", true},
		"constraint":        {"func Open[A any]() { Load[A](T{}) }", true},
		"constrained call":  {"func Open[A any, S Marker[A]](s S) { s.M() }", true},
		"embedded field":    {"func Open[A any](s struct{ Marker[A] }) { s.M() }", true},
		"different":         {"func Closed(i Marker[string]) { i.M(); i = T{} }", false},
		"different in open": {"func Open[A any](i Marker[string]) { i.M(); i = T{} }", false},
		"other interface":   {"func Open[A any](i Other[A]) { i.M(); i = T{} }", false},
		"no concrete type":  {"func Open[A any](i, j Marker[A]) { i = j }", false},
	}
	files := map[string]string{}
	for name, body := range bodies {
		directory := strings.ReplaceAll(name, " ", "")
		files[directory+"/m.go"] = "package m\ntype Marker[A any] interface { M() }\ntype IntMarker = Marker[int]\n" +
			"type Wide[A any] interface { Marker[A] }\ntype Def[A any] Marker[A]\ntype Other[A any] interface { M() }\n" +
			"func Load[E any, S Marker[E]](S) {}\ntype T struct{}\nfunc (T) M() {}\n" + body.source + "\n"
	}
	dir := implementationFixture(t, files)
	loader := graphLoader(loadCallRoots(t, dir))
	for name, body := range bodies {
		selector := selected(t, "example.com/m/"+strings.ReplaceAll(name, " ", "")+".IntMarker", false)
		r, err := inspectImplementationsWithLoader(t.Context(), dir, false, selector, loader)
		if err != nil {
			t.Fatal(err)
		}
		uses := len(r.Results[0].OtherUses) + len(r.Results[0].Unresolved)
		for _, item := range r.Results[0].Types {
			uses += len(item.Uses)
		}
		if slices.Contains(r.Gaps, "instances") != body.gap || uses != 0 {
			t.Errorf("%s: gaps=%v uses=%d", name, r.Gaps, uses)
		}
	}
}

// TestImplementationMatrix combines each form of a generic interface with each
// kind of site, for the selected instance, a different instance and an open instance.
func TestImplementationMatrix(t *testing.T) {
	forms := map[string]string{
		"direct": "Marker[X]", "alias": "Alias[X]", "definition": "Def[X]", "chain": "Chain[X]", "embedded": "Wide[X]",
		"definedembedded": "DefWide[X]", "swapped": "Swap[string, X]", "literal": "interface{ Marker[X] }", "nested": "Nested[X]",
	}
	sites := map[string]string{
		"assignment":  "func F[P]() { var v D; v = T{}; _ = v }",
		"variable":    "func F[P]() { var _ D = T{} }",
		"argument":    "func F[P]() { func(D) {}(T{}) }",
		"return":      "func F[P]() { _ = func() D { return T{} } }",
		"conversion":  "func F[P]() { _ = (D)(T{}) }",
		"element":     "func F[P]() { _ = []D{T{}} }",
		"send":        "func F[P]() { make(chan D, 1) <- T{} }",
		"range":       "func F[P]() { var v D; for _, v = range []T{{}} { _ = v } }",
		"function":    "func F[P]() { Need[X](T{}) }",
		"method":      "func F[P]() { Set[X]{}.Put(T{}) }",
		"type":        "func F[P]() { var _ Con[X, T] }",
		"call":        "func F[P](v D) { v.M() }",
		"value":       "func F[P](v D) { _ = v.M }",
		"constrained": "func F[P, S D](v S) { v.M() }",
		"field":       "func F[P](v struct{ Box[D] }) { v.V.M() }",
	}
	files := map[string]string{}
	want := map[string]string{}
	for form, destination := range forms {
		for site, body := range sites {
			if form+site == "literalfield" {
				continue // The boxes of two identical interface literals are one type.
			}
			closed, open := matrixSources(destination, body)
			files[form+site+"/m.go"], want[form+site] = closed, "Same gap=false"
			files[form+site+"open/m.go"], want[form+site+"open"] = open, " gap=true"
		}
	}
	dir := implementationFixture(t, files)
	roots := map[string]*packages.Package{}
	for _, p := range loadCallRoots(t, dir) {
		roots[strings.TrimPrefix(p.PkgPath, "example.com/m/")] = p
	}
	for name, expected := range want {
		loader := graphLoader([]*packages.Package{roots[name]})
		r, err := inspectImplementationsWithLoader(t.Context(), dir, false, selected(t, "example.com/m/"+name+".IntMarker", false), loader)
		if err != nil {
			t.Fatal(err)
		}
		if got := matrixEvidence(r); got != expected {
			t.Errorf("%s: got %q, want %q", name, got, expected)
		}
	}
}

// matrixSources gives a package with two closed instances and a package with an open one.
func matrixSources(destination, body string) (closed, open string) {
	const declarations = `
type Marker[A any] interface { M() }
type IntMarker = Marker[int]
type Alias[A any] = Marker[A]
type Def[A any] Marker[A]
type Chain[A any] Def[A]
type Wide[A any] interface { Marker[A] }
type DefWide[A any] Wide[A]
type Swap[B, A any] Marker[A]
type Nested[A any] interface { interface { Swap[bool, A] } }
type Box[E any] struct { V E }
type T struct{}
func (T) M() {}
`
	generic := strings.ReplaceAll("func Need[E any, S "+destination+"](S) {}\ntype Con[E any, S "+destination+"] struct{}\n"+
		"type Set[E any] struct{}\nfunc (Set[E]) Put[S "+destination+"](S) {}\n", "X", "E")
	function := func(name, parameter, argument string) string {
		text := strings.NewReplacer("F[P", name+"["+parameter+" any", "D", destination).Replace(body)
		return strings.ReplaceAll(text, "X", argument) + "\n"
	}
	common := "package m" + declarations + generic
	return common + function("Same", "Z", "int") + function("Different", "Z", "string"), common + function("Open", "A", "A")
}

// matrixEvidence gives the function of each record and the gap.
func matrixEvidence(r ImplementationsInspection) string {
	var from []string
	for _, item := range r.Results[0].Types {
		for _, use := range item.Uses {
			from = append(from, *use.From.Name)
		}
	}
	for _, call := range r.Results[0].Unresolved {
		from = append(from, *call.From.Name)
	}
	return fmt.Sprintf("%s gap=%t", strings.Join(from, " "), slices.Contains(r.Gaps, "instances"))
}

// TestImplementationLiteralSelector selects an instance that is an interface
// literal, with calls through closed and open interfaces.
func TestImplementationLiteralSelector(t *testing.T) {
	const declarations = `package m
type Putter[A any] = interface { Put(A) }
type IntPutter = Putter[int]
type Named[A any] interface { Put(A) }
type Def[A any] Putter[A]
type Wide[A any] interface { Putter[A]; Other() }
type Pair[A, B any] interface { Put(A, ...B) }
type IntText = Pair[int, string]
type List[A any] interface { Put([]A) }
type LiteralPair[A, B any] = interface { Put(A, ...B) }
type IntTextLiteral = LiteralPair[int, string]
`
	for i, test := range []struct {
		selector, source string
		calls            int
		gap              bool
	}{
		{"IntPutter", "func F(p IntPutter) { p.Put(1) }", 1, false},
		{"IntPutter", "func F(p Putter[string]) { p.Put(``) }", 0, false},
		{"IntPutter", "func F[A any](p Putter[A], a A) { p.Put(a) }", 0, true},
		{"IntPutter", "func F[A any](p interface { Put(A) }, a A) { p.Put(a) }", 0, true},
		{"IntPutter", "func F[A any](p Def[A], a A) { p.Put(a) }", 0, true},
		{"IntPutter", "func F[A any](p Wide[A], a A) { p.Put(a) }", 0, true},
		{"IntPutter", "func F[A any, S Putter[A]](p S, a A) { p.Put(a) }", 0, true},
		{"IntPutter", "func F[A any](p Named[A], a A) { p.Put(a) }", 0, false},
		{"IntPutter", "func F[A any](p Putter[[]A]) { p.Put(nil) }", 0, false},
		{"IntPutter", "func F[A any](p Putter[string], a A) { p.Put(``) }", 0, false},
		{"IntPutter", "func F[A any](p LiteralPair[A, A], a A) { p.Put(a) }", 0, false},
		{"IntText", "func F[A any](p Pair[A, string], a A) { p.Put(a) }", 0, true},
		{"IntText", "func F[A, B any](p Pair[A, B], a A) { p.Put(a) }", 0, true},
		{"IntText", "func F[A any](p Pair[A, bool], a A) { p.Put(a) }", 0, false},
		{"IntText", "func F[A any](p Pair[A, A], a A) { p.Put(a) }", 0, false},
		{"IntText", "func F[A any](p List[A]) { p.Put(nil) }", 0, false},
		{"IntTextLiteral", "func F[A, B any](p LiteralPair[A, B], a A) { p.Put(a) }", 0, true},
		{"IntTextLiteral", "func F[A any](p LiteralPair[A, A], a A) { p.Put(a) }", 0, false},
	} {
		dir := implementationFixture(t, map[string]string{"m.go": declarations + test.source + "\n"})
		r := inspectImplementations(t, dir, false, "example.com/m."+test.selector)
		if gap := slices.Contains(r.Gaps, "instances"); len(r.Results[0].Unresolved) != test.calls || gap != test.gap {
			t.Errorf("%d %s %s: calls=%v gap=%t", i, test.selector, test.source, callTexts(r.Results[0].Unresolved), gap)
		}
	}
}
