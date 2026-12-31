package model

import (
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const shop = "example.com/shop"

// selectorModel has the layers root, core and storage. The component split
// has packages in two subtrees of its layer, and kit
// is test support.
func selectorModel(version int, r Rule) *Model {
	r.ID = "boundary"
	return &Model{
		Version: version,
		Module:  shop,
		Layers: []Layer{
			{ID: "root", Directory: "."},
			{ID: "core", Directory: "core"},
			{ID: "storage", Directory: "storage"},
		},
		Components: []Component{
			{ID: "main", Packages: []string{shop}},
			{ID: "orders", Packages: []string{shop + "/core/orders/..."}},
			{ID: "split", Packages: []string{shop + "/core/a", shop + "/core/b/..."}},
			{ID: "disk", Packages: []string{shop + "/storage/disk"}},
			{ID: "kit", Packages: []string{shop + "/core/kit/..."}},
		},
		TestSupport: []string{shop + "/core/kit/..."},
		Rules:       []Rule{r},
	}
}

// requireMessages compares the messages of the findings for one rule.
func requireMessages(t *testing.T, version int, r Rule, want ...string) {
	t.Helper()
	m := selectorModel(version, r)
	var got []string
	for _, f := range Validate(m, "model.yaml") {
		got = append(got, f.Message)
	}
	slices.Sort(want)
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Validate() messages (-want +got):\n%s", diff)
	}
}

// excluded gives the message for a scope entry that the rule never checks.
func excluded(entry string) string {
	return `rule "boundary" never applies to scope entry "` + entry + `", because its exceptions or its test_files value exclude each package`
}

func TestValidateRuleSelectors(t *testing.T) {
	apart := func(entry string) string {
		return `scope entry "` + entry + `" of rule "boundary" has no package in common with the other selectors`
	}
	for name, tc := range map[string]struct {
		rule Rule
		want []string
	}{
		"component":               {Rule{Scope: Scope{Components: []string{"orders"}}}, nil},
		"package":                 {Rule{Scope: Scope{Packages: []string{shop + "/core/orders/x"}}}, nil},
		"all lists":               {Rule{Scope: Scope{Layers: []string{"core"}, Components: []string{"split"}, Packages: []string{shop + "/core/b/deep"}}}, nil},
		"wide package":            {Rule{Scope: Scope{Layers: []string{"core", "storage"}, Packages: []string{shop + "/..."}}}, nil},
		"root layer":              {Rule{Scope: Scope{Layers: []string{"root"}, Components: []string{"main"}}}, nil},
		"unknown component":       {Rule{Scope: Scope{Components: []string{"ghost"}}}, []string{`rule "boundary" names unknown component "ghost"`}},
		"unknown exception":       {Rule{Scope: Scope{Layers: []string{"core"}, TestFiles: true}, ExceptTestComponents: []string{"ghost"}}, []string{`rule "boundary" names unknown component "ghost"`}},
		"unknown and apart":       {Rule{Scope: Scope{Layers: []string{"storage"}, Components: []string{"orders", "ghost"}}}, []string{`rule "boundary" names unknown component "ghost"`}},
		"component in no layer":   {Rule{Scope: Scope{Layers: []string{"core"}, Components: []string{"orders", "disk"}}}, []string{apart("disk")}},
		"layer without component": {Rule{Scope: Scope{Layers: []string{"core", "storage"}, Components: []string{"orders"}}}, []string{apart("storage")}},
		"package outside layer":   {Rule{Scope: Scope{Layers: []string{"core"}, Packages: []string{shop + "/core/a", shop + "/corex"}}}, []string{apart(shop + "/corex")}},
		"root is not the module":  {Rule{Scope: Scope{Layers: []string{"root", "core"}, Packages: []string{shop + "/core/..."}}}, []string{apart("root")}},
		"disjoint in pairs": {Rule{Scope: Scope{Layers: []string{"core"}, Components: []string{"split"}, Packages: []string{shop + "/core/orders"}}},
			[]string{apart("core"), apart("split"), apart(shop + "/core/orders")}},
		"component excluded":     {Rule{Scope: Scope{Components: []string{"orders"}}, ExceptComponents: []string{"orders"}}, []string{excluded("orders")}},
		"packages excluded":      {Rule{Scope: Scope{Components: []string{"split"}}, ExceptPackages: []string{shop + "/core/a", shop + "/core/b/..."}}, []string{excluded("split")}},
		"one part excluded":      {Rule{Scope: Scope{Components: []string{"split"}}, ExceptPackages: []string{shop + "/core/a", shop + "/core/b"}}, nil},
		"both kinds excluded":    {Rule{Scope: Scope{Components: []string{"orders", "split"}}, ExceptComponents: []string{"split"}, ExceptPackages: []string{shop + "/core/..."}}, []string{excluded("orders"), excluded("split")}},
		"layer partly excluded":  {Rule{Scope: Scope{Layers: []string{"core"}}, ExceptComponents: []string{"orders", "split"}}, nil},
		"exception out of scope": {Rule{Scope: Scope{Layers: []string{"core"}}, ExceptComponents: []string{"disk"}, ExceptPackages: []string{shop + "/storage/..."}}, nil},
		"test exception":         {Rule{Scope: Scope{Components: []string{"orders"}, TestFiles: true}, ExceptTestComponents: []string{"orders"}}, nil},
		"one component excluded": {Rule{Scope: Scope{Components: []string{"orders", "split"}}, ExceptComponents: []string{"orders"}}, []string{excluded("orders")}},
		"one package excluded":   {Rule{Scope: Scope{Packages: []string{shop + "/core/a", shop + "/core/b"}}, ExceptPackages: []string{shop + "/core/a"}}, []string{excluded(shop + "/core/a")}},
		"one layer excluded":     {Rule{Scope: Scope{Layers: []string{"core", "storage"}}, ExceptPackages: []string{shop + "/core/..."}}, []string{excluded("core")}},
		"excluded in each list": {Rule{Scope: Scope{Layers: []string{"core", "storage"}, Components: []string{"orders", "disk"}}, ExceptComponents: []string{"disk"}},
			[]string{excluded("storage"), excluded("disk")}},
		"support without tests":     {Rule{Scope: Scope{Components: []string{"kit"}}}, []string{excluded("kit")}},
		"support package, no tests": {Rule{Scope: Scope{Packages: []string{shop + "/core/kit/fakes"}}}, []string{excluded(shop + "/core/kit/fakes")}},
		"support with tests":        {Rule{Scope: Scope{Components: []string{"kit"}, TestFiles: true}}, nil},
		"excepted support":          {Rule{Scope: Scope{Components: []string{"kit"}, TestFiles: true}, ExceptTestComponents: []string{"kit"}}, []string{excluded("kit")}},
		"excepted part of support":  {Rule{Scope: Scope{Packages: []string{shop + "/core/kit/..."}, TestFiles: true}, ExceptTestComponents: []string{"orders"}}, nil},
		"component beside support":  {Rule{Scope: Scope{Layers: []string{"core"}}}, nil},
		"test exception without tests": {Rule{Scope: Scope{Layers: []string{"core"}}, ExceptTestComponents: []string{"orders"}},
			[]string{`rule "boundary" has except_test_components, but its test_files value is false`}},
	} {
		t.Run(name, func(t *testing.T) { requireMessages(t, 2, tc.rule, tc.want...) })
	}
}

func TestValidateSelectorPatterns(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		valid   bool
	}{
		{shop + "/core/a", true}, {shop + "/core/a/...", true},
		{"", false}, {"...", false}, {"../a", false}, {"-tags=x", false}, {"example.com/other", false},
		{shop + "/.../a", false}, {shop + "/st...ore", false}, {shop + "/st...ore/...", false},
	} {
		var scope, except []string
		if !tc.valid {
			scope = []string{`scope.packages pattern "` + tc.pattern + `" of rule "boundary" is not an import path in module "` + shop + `"`}
			except = []string{`except_packages pattern "` + tc.pattern + `" of rule "boundary" is not an import path in module "` + shop + `"`}
		}
		requireMessages(t, 2, Rule{Scope: Scope{Packages: []string{tc.pattern}}}, scope...)
		requireMessages(t, 2, Rule{Scope: Scope{Layers: []string{"core"}}, ExceptPackages: []string{tc.pattern}}, except...)
	}
}

func TestValidateCallPathPatterns(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		valid   bool
	}{
		{shop + "/storage", true}, {shop + "/storage/...", true},
		{"", false}, {"...", false}, {"../a", false}, {"-tags=x", false}, {"example.com/other", false},
		{shop + "/.../a", false}, {shop + "/st...ore", false}, {shop + "/st...ore/...", false},
	} {
		var want []string
		if !tc.valid {
			want = []string{`forbid_call_paths pattern "` + tc.pattern + `" of rule "boundary" is not an import path in module "` + shop + `"`}
		}
		requireMessages(t, 3, Rule{Scope: Scope{Layers: []string{"core"}}, ForbidCallPaths: []string{tc.pattern}}, want...)
	}
}

func TestValidatePermittedPackages(t *testing.T) {
	const storage = shop + "/storage"
	invalid := func(p string) string { return `rule "boundary" has invalid permit_packages pattern "` + p + `"` }
	full := func(p string) string { return `rule "boundary" permits all of its prohibited pattern "` + p + `"` }
	unused := func(p string) string { return `rule "boundary" permits "` + p + `", which it does not prohibit` }
	for name, tc := range map[string]struct {
		imports, reachable, callPaths, permit []string
		want                                  []string
	}{
		"public package":          {[]string{storage + "/..."}, []string{storage + "/..."}, nil, []string{storage + "/api"}, nil},
		"public subtree":          {[]string{storage + "/..."}, nil, nil, []string{storage + "/api/..."}, nil},
		"dependency":              {[]string{"example.com/sdk/..."}, nil, nil, []string{"example.com/sdk/api"}, nil},
		"facade on a path":        {nil, []string{storage + "/..."}, nil, []string{shop + "/core/facade"}, nil},
		"facade on a call path":   {nil, nil, []string{storage + "/..."}, []string{shop + "/core/facade"}, nil},
		"call path fully covered": {nil, nil, []string{storage + "/..."}, []string{storage + "/..."}, []string{full(storage + "/...")}},
		"call path foreign":       {nil, nil, []string{storage + "/..."}, []string{"example.com/sdk"}, []string{unused("example.com/sdk")}},
		"part of one prohibition": {[]string{storage + "/...", storage + "/disk"}, nil, nil, []string{storage + "/disk/..."}, []string{full(storage + "/disk")}},
		"same pattern":            {nil, []string{storage + "/..."}, nil, []string{storage + "/..."}, []string{full(storage + "/...")}},
		"wider pattern":           {[]string{storage}, nil, nil, []string{shop + "/..."}, []string{full(storage)}},
		"import not prohibited":   {[]string{storage + "/..."}, nil, nil, []string{shop + "/web"}, []string{unused(shop + "/web")}},
		"no pattern prohibited":   {nil, nil, nil, []string{storage + "/api"}, []string{unused(storage + "/api")}},
		"foreign path":            {nil, []string{storage + "/..."}, nil, []string{"example.com/sdk"}, []string{unused("example.com/sdk")}},
		"traversal":               {[]string{storage + "/..."}, nil, nil, []string{"../api"}, []string{invalid("../api")}},
		"flag":                    {[]string{storage + "/..."}, nil, nil, []string{"-x"}, []string{invalid("-x")}},
		"inner ellipsis":          {[]string{storage + "/..."}, nil, nil, []string{storage + "/a...i"}, []string{invalid(storage + "/a...i")}},
	} {
		t.Run(name, func(t *testing.T) {
			version := 2
			if len(tc.callPaths) > 0 {
				version = 3
			}
			requireMessages(t, version, Rule{
				Scope:           Scope{Layers: []string{"core"}},
				ForbidImports:   tc.imports,
				ForbidReachable: tc.reachable,
				ForbidCallPaths: tc.callPaths,
				PermitPackages:  tc.permit,
			}, tc.want...)
		})
	}
}

// TestValidateVersionOneExcludedScope checks that version 1 keeps a rule that
// version 2 rejects.
func TestValidateVersionOneExcludedScope(t *testing.T) {
	r := Rule{Scope: Scope{Layers: []string{"root"}}, ExceptComponents: []string{"main"}}
	requireMessages(t, 1, r)
	requireMessages(t, 2, r, excluded("root"))
}
