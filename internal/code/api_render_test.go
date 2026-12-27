package code

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// apiPackages gives checked packages to an import declaration.
type apiPackages map[string]*types.Package

func (p apiPackages) Import(path string) (*types.Package, error) { return p[path], nil }

// checkedAPI renders the package example.com/m/p, which can import the
// package example.com/m/dep.
func checkedAPI(t *testing.T, source string) string {
	t.Helper()
	const dependency = `package dep
type Base struct{ Shared int; hidden int }
func (*Base) Reset() {}
type private = int
var Private private
type List[T any] struct{ Items []T }
type Alias[T any] = map[string]T
`
	packages := apiPackages{}
	for _, p := range [][2]string{{"example.com/m/dep", dependency}, {"example.com/m/p", "package p\n" + source}} {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "p.go", p[1], parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		config := types.Config{Importer: packages}
		if packages[p[0]], err = config.Check(p[0], fset, []*ast.File{file}, nil); err != nil {
			t.Fatal(err)
		}
	}
	return strings.Join(renderAPI(packages["example.com/m/p"]), "\n")
}

func TestRenderAPI(t *testing.T) {
	for name, tc := range map[string]struct {
		source string
		want   []string
	}{
		"empty":                {"", nil},
		"private declarations": {`type t struct{ X int }; func (t) M() {}; func f() t { return t{} }; const c = 1; var v t; type a = int`, nil},
		"constants": {`type Kind uint8
const ( One Kind = iota + 1; Two; Text = "a\"b"; Ratio = 1.0 / 3; Big = 1 << 70; Yes = true; Letter = 'a' )`,
			[]string{`const Big untyped int = 1180591620717411303424`, `const Letter untyped rune = 97`, `const One Kind = 1`, `const Ratio untyped float = 1/3`,
				`const Text untyped string = "a\"b"`, `const Two Kind = 2`, `const Yes untyped bool = true`, `type Kind uint8`}},
		"variables and functions": {`import "example.com/m/dep"
var V, W = 1, map[string]*dep.Base{}
func F(a, b int, rest ...string) (n int, err error) { return }
func G(chan<- int, <-chan int, chan (<-chan int), [2]any, func(int) bool) {}`,
			[]string{`func F(a int, b int, rest ...string) (n int, err error)`, `func G(chan<- int, <-chan int, chan (<-chan int), [2]any, func(int) bool)`,
				`var V int`, `var W map[string]*example.com/m/dep.Base`}},
		"structs": {`type Options struct { Name string "json:\"name\""; a, b int; Next *Options }
type Plain struct { X, Y int }
type Funcs struct { f func() }
type Seen struct { F func(); x int }`,
			[]string{`type Funcs struct{}`, `type Options struct{Name string "json:\"name\""; Next *Options}`,
				`type Plain struct{X int; Y int}`, `type Seen struct{F func()}`}},
		"nested private fields": {`func F() []struct{ Pub string; priv int } { return nil }
var M map[struct{ k int }]chan *struct{ f func() }
type T struct { In struct { x int }; Do func(struct{ y int }) interface{ Pub(); priv() } }`,
			[]string{`func F() []struct{Pub string}`, `type T struct{In struct{}; Do func(struct{}) interface{Pub(); _()}}`,
				`var M map[struct{}]chan *struct{}`}},
		"embedded types": {`import "example.com/m/dep"
type inner struct { Deep, Same int; low int; *leaf }
func (inner) Value() {}
func (*inner) Pointer() {}
type leaf struct { Leaf string; *inner }
type other struct { Same int }
type Outer struct { inner; other; dep.Base }
type Loop struct { *Loop; X int }
var Bare struct { leaf }`,
			[]string{`field Outer.Deep int`, `field Outer.Leaf string`, `field Outer.Shared int`,
				`field leaf.Deep int`, `field leaf.Same int`,
				`method (*Outer) Pointer()`, `method (*Outer) Reset()`, `method (Outer) Value()`,
				`method (leaf) Pointer()`, `method (leaf) Value()`,
				`type Loop struct{*Loop; X int}`, `type Outer struct{example.com/m/dep.Base}`, `type leaf struct{Leaf string}`,
				`var Bare struct{leaf}`}},
		"embedded aliases of unnamed structs": {`type a = struct{ X int }
type b = struct{ Y int }
type T struct { a; b }`,
			[]string{`field T.X int`, `field T.Y int`, `type T struct{}`}},
		"embedded field tags": {`type leaf struct { Deep int "json:\"deep\"" }
type inner struct { Skip bool; *leaf; Plain int }
type T struct { inner }
type G[V any] struct { box[V] }
type box[V any] struct { Value V "json:\"value\"" }`,
			[]string{`field G[V].Value V "json:\"value\""`, `field T.Deep int "json:\"deep\""`, `field T.Plain int`, `field T.Skip bool`, `type G[V any] struct{}`, `type T struct{}`}},
		"embedded generic loop": {`type node[V any] struct { *node[V]; Value V }
type T struct { node[int] }`,
			[]string{`field T.Value int`, `type T struct{}`}},
		"embedded interface": {`type closer interface{ Close() }
type T struct { closer }`,
			[]string{`method (T) Close()`, `type T struct{}`}},
		"methods": {`type T int
func (T) Get() int { return 0 }
func (t *T) Set(value int) {}
func (T) private() {}
type P *T`,
			[]string{`method (*T) Set(value int)`, `method (T) Get() int`, `type P *T`, `type T int`}},
		"interfaces": {`type base interface { Close() error; hidden() }
type Reader interface { base; Read(p []byte) (int, error) }
type Empty interface{}
type Number interface { ~int | ~float64; String() string }
type Key interface { comparable; ID() }
type small interface { ~int8 | int16 }
type Small interface { small }`,
			[]string{`type Empty interface{}`, `type Key interface{ID(); comparable}`, `type Number interface{String() string; ~int | ~float64}`,
				`type Reader interface{Close() error; Read(p []byte) (int, error); _()}`, `type Small interface{~int8 | int16}`}},
		"generics": {`import "example.com/m/dep"
type Pair[K comparable, V any] struct { Key K; val V }
func (p Pair[A, B]) Swap(v B) *Pair[A, B] { return nil }
func Map[S ~[]E, E interface{ ~int | string }](s S, f func(E) dep.List[E]) Pair[string, []E] { return Pair[string, []E]{} }
type Self[T interface { Less(T) bool }] struct{}
type Node[N Node[N]] interface { Next() N }
type Table[V any] = dep.Alias[struct{ v V }]`,
			[]string{`func Map[S ~[]E, E interface{~int | string}](s S, f func(E) example.com/m/dep.List[E]) Pair[string, []E]`,
				`method (Pair[K, V]) Swap(v V) *Pair[K, V]`,
				`type Node[N Node[N]] interface{Next() N}`, `type Pair[K comparable, V any] struct{Key K}`,
				`type Self[T interface{Less(T) bool}] struct{}`, `type Table[V any] = example.com/m/dep.Alias[struct{}]`}},
		"aliases": {`import "example.com/m/dep"
type number = int
type pairs[T any] = map[string]T
type Public = number
type Named = impl
type impl struct{ X int }
var A number; var B pairs[number]; var C Public; var D = dep.Private; var E dep.Alias[number]`,
			[]string{`type Named = impl`, `type Public = int`, `type impl struct{X int}`, `var A int`, `var B map[string]int`, `var C Public`, `var D int`,
				`var E example.com/m/dep.Alias[int]`}},
		"private types in use": {`type handle struct { next *link; Data box[secret] }
func (*handle) Close() *link { return nil }
type link struct { ID int }
type box[T any] struct { V T }
type secret int
type limit interface { ~int }
type unused struct{}
func Open() *handle { return nil }
func Max[T limit](T) {}`,
			[]string{`func Max[T limit](T)`, `func Open() *handle`, `method (*handle) Close() *link`, `type box[T any] struct{V T}`,
				`type handle struct{Data box[secret]}`, `type limit interface{~int}`, `type link struct{ID int}`, `type secret int`}},
	} {
		t.Run(name, func(t *testing.T) {
			want := strings.Join(append([]string{"name p"}, tc.want...), "\n")
			if diff := cmp.Diff(want, checkedAPI(t, tc.source)); diff != "" {
				t.Errorf("renderAPI() (-want +got):\n%s", diff)
			}
		})
	}
}

// TestRenderAPIPrivateChange changes only the private implementation.
func TestRenderAPIPrivateChange(t *testing.T) {
	const before = `type number = int
type T[K any] struct { Pub K; count number; embedded }
type embedded struct { Shown int }
type sealed interface { Do(); mark() }
type S interface { sealed }
func (r *T[A]) Run(n number) struct{ Out int; in string } { helper(); panic("") }
func helper() {}
type unused struct{ X int }`
	const after = `type T[K any] struct { Pub K; cache map[string]bool; total int; renamed }
type renamed struct { Shown int; more int }
type S interface { Do(); stamp(int) }
func (x *T[B]) Run(n int) struct{ Out int; other []int } { panic("changed") }
type different interface{ Y() }`
	got := checkedAPI(t, after)
	if !strings.Contains(got, "method (*T[K]) Run(n int) struct{Out int}") || !strings.Contains(got, "field T[K].Shown int") {
		t.Fatalf("renderAPI() = %s, want the exported members", got)
	}
	if diff := cmp.Diff(checkedAPI(t, before), got); diff != "" {
		t.Errorf("renderAPI() after a private change (-before +after):\n%s", diff)
	}
}

// TestRenderAPISeal checks that the first private method of an interface is a
// difference, because other packages can then not implement the interface.
func TestRenderAPISeal(t *testing.T) {
	open, sealed := checkedAPI(t, "type I interface{ Do() }"), checkedAPI(t, "type I interface{ Do(); mark() }")
	if open == sealed {
		t.Errorf("renderAPI() = %s for both interfaces, want a difference", open)
	}
}

func TestRenderAPIControlCharacters(t *testing.T) {
	got := checkedAPI(t, "const C = \"a\\nb\u202ec\x1b\"\ntype T struct { F int \"x\\ny\u2066\" }")
	want := "name p\n" + `const C untyped string = "a\nb\u202ec\x1b"` + "\n" + `type T struct{F int "x\ny\u2066"}`
	if got != want {
		t.Errorf("renderAPI() = %q, want %q", got, want)
	}
}
