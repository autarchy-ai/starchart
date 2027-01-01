package model

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const decisionsYAML = `version: 1
system: {id: shop, name: Shop, description: Sells items.}
people:
  - {id: buyer, name: Buyer, description: Buys items.}
external_systems:
  - {id: bank, name: Bank, description: Takes payments.}
relationships:
  - {from: buyer, to: shop, description: Orders items.}
  - {from: shop, to: bank, description: Sends payments., technology: HTTPS}
containers:
  - {id: program, name: Program, technology: Go, description: The shop program.}
layers:
  - {id: root, directory: ., description: The public package.}
  - {id: store, directory: internal/store, description: Keeps the items.}
components:
  - {id: library, containers: [program], description: The public package., candidate: .}
  - {id: items, containers: [program], description: Keeps the items., group: example.com/shop/internal/store}
permissions:
  - {field: layers.uses, id: root, value: store}
  - {field: layers.external, id: root, value: example.com/log, reason: Writes the log.}
  - {field: test_modules, value: example.com/assert}
`

// mustDecisions parses valid decisions and resolves their components as the caller does.
func mustDecisions(t *testing.T, data string) *Decisions {
	t.Helper()
	d, findings, err := ParseDecisions([]byte(data), "decisions.yaml")
	if err != nil || len(findings) != 0 {
		t.Fatalf("ParseDecisions() = %v, %v", findings, err)
	}
	return d
}

func shopDecisions(t *testing.T) *Decisions {
	t.Helper()
	d := mustDecisions(t, decisionsYAML)
	d.Components[0].Packages = []string{"example.com/shop"}
	d.Components[1].Packages = []string{"example.com/shop/internal/store"}
	return d
}

func shopDocument(t *testing.T, d *Decisions) []byte {
	t.Helper()
	data, err := NewDocument("example.com/shop", *d.System)
	if err != nil {
		t.Fatal(err)
	}
	if data, err = Extend(data, d); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseDecisions(t *testing.T) {
	d := mustDecisions(t, decisionsYAML)
	if d.System == nil || d.System.ID != "shop" || d.Components[0].Candidate != "." || d.Components[1].Group != "example.com/shop/internal/store" {
		t.Errorf("ParseDecisions() = %+v", d)
	}
	want := []Permission{
		{Field: "layers.uses", ID: "root", Value: "store"},
		{Field: "layers.external", ID: "root", Value: "example.com/log", Reason: "Writes the log."},
		{Field: "test_modules", Value: "example.com/assert"},
	}
	if diff := cmp.Diff(want, d.Permissions); diff != "" {
		t.Error(diff)
	}
	if d = mustDecisions(t, "version: 1\n"); d.System != nil {
		t.Errorf("system = %+v, want none", d.System)
	}
}

func TestParseDecisionsRejects(t *testing.T) {
	for name, tc := range map[string]struct{ data, location string }{
		"version":           {"version: 2\n", "/version"},
		"fraction":          {"version: 1.9\n", "/version"},
		"no version":        {"people: []\n", `""`},
		"unknown field":     {"version: 1\nmodule: example.com/m\n", `""`},
		"layer permission":  {"version: 1\nlayers: [{id: a, directory: a, description: A., uses: [b]}]\n", "/layers/0"},
		"null text":         {"version: 1\nsystem: {id: a, name: A, description: }\n", "/system/description"},
		"number text":       {"version: 1\nsystem: {id: a, name: 5, description: A.}\n", "/system/name"},
		"no selection":      {"version: 1\ncomponents: [{id: a, containers: [c], description: A.}]\n", "/components/0"},
		"two selections":    {"version: 1\ncomponents: [{id: a, containers: [c], description: A., candidate: a, group: b}]\n", "/components/0"},
		"permission field":  {"version: 1\npermissions: [{field: rules.except_packages, value: a}]\n", "/permissions/0/field"},
		"no permission":     {"version: 1\npermissions: [{field: layers.uses, id: a}]\n", "/permissions/0"},
		"incorrect element": {"version: 1\npeople: [{id: A B, name: A, description: A.}]\n", "/people/0/id"},
	} {
		t.Run(name, func(t *testing.T) {
			d, findings, err := ParseDecisions([]byte(tc.data), "d.yaml")
			if err != nil || d != nil || len(findings) == 0 || findings[0].Location != "d.yaml" || !strings.Contains(findings[0].Message, tc.location) {
				t.Errorf("ParseDecisions() = %+v, %v, %v, want a finding at %s", d, findings, err, tc.location)
			}
		})
	}
	for _, data := range []string{"", "version: 1\n---\nversion: 1\n", "version: [", "version: 1\nversion: 1\n", "version: .inf\n"} {
		if d, findings, err := ParseDecisions([]byte(data), "d.yaml"); err == nil || d != nil || findings != nil {
			t.Errorf("ParseDecisions(%q) = %+v, %v, %v, want an error", data, d, findings, err)
		}
	}
}

func TestExtendNewModel(t *testing.T) {
	data := shopDocument(t, shopDecisions(t))
	want := `version: 2
module: example.com/shop
system:
  id: shop
  name: Shop
  description: Sells items.
people:
  - id: buyer
    name: Buyer
    description: Buys items.
external_systems:
  - id: bank
    name: Bank
    description: Takes payments.
relationships:
  - from: buyer
    to: shop
    description: Orders items.
  - from: shop
    to: bank
    description: Sends payments.
    technology: HTTPS
containers:
  - id: program
    name: Program
    technology: Go
    description: The shop program.
layers:
  - id: root
    directory: .
    description: The public package.
    uses: []
    external: []
  - id: store
    directory: internal/store
    description: Keeps the items.
    uses: []
    external: []
components:
  - id: library
    containers: [program]
    description: The public package.
    packages: [example.com/shop]
  - id: items
    containers: [program]
    description: Keeps the items.
    packages: [example.com/shop/internal/store]
test_modules: []
rules: []
`
	if diff := cmp.Diff(want, string(data)); diff != "" {
		t.Fatal(diff)
	}
	if findings := Validate(mustParse(t, want), "m"); len(findings) != 0 {
		t.Errorf("Validate() = %v", findings)
	}
}

const partialYAML = `# The model of the shop.
version: 2
module: example.com/shop
system: {id: shop, name: Shop, description: "Sells: items."}
people: [] # Nobody yet.
external_systems: []
relationships: []
containers:
  - {id: program, name: Program, technology: Go, description: The shop program.}
layers:
  # The public package.
  - id: root
    directory: .
    description: >-
      The public
      package.
    uses: [store]
    external:
      - {path: example.com/log, reason: Writes the log.} # Approved.
  - id: store
    directory: internal/store
    description: Keeps the items.
    uses: []
    external: []
components: []
test_modules: []
rules:
  - id: no-env
    description: No environment.
    scope: {layers: [store], test_files: false}
    forbid_symbols: [os.Getenv]
    fix: Pass the value.
    except_packages: [example.com/shop/internal/store/config]
`

func TestExtendKeepsModel(t *testing.T) {
	d := mustDecisions(t, `version: 1
people:
  - {id: buyer, name: Buyer, description: Buys items.}
layers:
  - {id: api, directory: api, description: The API.}
`)
	data, err := Extend([]byte(partialYAML), d)
	if err != nil {
		t.Fatal(err)
	}
	want := mustParse(t, partialYAML)
	want.People = d.People
	want.Layers = append(want.Layers, Layer{ID: "api", Directory: "api", Description: "The API.", Uses: []string{}, External: []External{}})
	if diff := cmp.Diff(want, mustParse(t, string(data))); diff != "" {
		t.Error(diff)
	}
	for _, comment := range []string{"# The model of the shop.\nversion", "# Nobody yet.\npeople:\n", "# The public package.\n  - id: root", "reason: Writes the log.} # Approved."} {
		if !strings.Contains(string(data), comment) {
			t.Errorf("no %q in\n%s", comment, data)
		}
	}
	// The order of the entries stays the same.
	if again, err := Extend(data, &Decisions{}); err != nil || string(again) != string(data) {
		t.Errorf("a second encoding changes the document: %v\n%s", err, again)
	}
}

func TestExtendRejectsAlias(t *testing.T) {
	shared := strings.Replace(partialYAML, "uses: [store]", "uses: &none []", 1)
	shared = strings.Replace(shared, "    uses: []\n", "    uses: *none\n", 1)
	mustParse(t, shared)
	d := &Decisions{Layers: []LayerDecision{{ID: "api", Directory: "api", Description: "The API."}}}
	if data, err := Extend([]byte(shared), d); !errors.Is(err, ErrAlias) || data != nil {
		t.Errorf("Extend() = %s, %v, want ErrAlias", data, err)
	}
	p := []Permission{{Field: "layers.uses", ID: "root", Value: "store"}}
	if data, err := Permit([]byte(shared), p); !errors.Is(err, ErrAlias) || data != nil {
		t.Errorf("Permit() = %s, %v, want ErrAlias", data, err)
	}
	if _, err := Extend([]byte(strings.Replace(shared, "*none", "[]", 1)), d); err != nil {
		t.Errorf("Extend() without the alias: %v", err)
	}
}

func TestExtendHostileText(t *testing.T) {
	for _, text := range []string{
		"a: b", "a # b", "- a", "x\nrules: []", "\ta\nb", " a\nb", "\na", "a\n", "a\n\n", "true", "null", "~", "1.0", "2026-01-01",
		"*a", "&a b", "!!int 5", "{a: b}", "\"a'", "a\r\nb", "a\x1b[31m", "a\u2028b", "\u0085", "é ", "...", "---", "%YAML 1.2", "<<", "@a", "`a",
	} {
		d := &Decisions{People: []Element{{ID: "p", Name: text, Description: text}}}
		data, err := Extend([]byte(partialYAML), d)
		if err != nil {
			t.Errorf("Extend(%q): %v", text, err)
			continue
		}
		var got Model
		if err := DecodeYAML(data, &got); err != nil {
			t.Errorf("decode %q: %v", text, err)
		} else if diff := cmp.Diff(d.People, got.People); diff != "" || len(got.Rules) != 1 {
			t.Errorf("text %q changed: %s", text, diff)
		}
	}
	d := &Decisions{People: []Element{{ID: "p", Name: "a\xffb", Description: "x"}}}
	if data, err := Extend([]byte(partialYAML), d); err == nil {
		t.Errorf("Extend() with invalid UTF-8 = %s, want an error", data)
	}
}

func TestPermit(t *testing.T) {
	document := shopDocument(t, shopDecisions(t))
	want := mustParse(t, string(document))
	data, err := Permit(document, []Permission{
		{Field: "layers.uses", ID: "root", Value: "store"},
		{Field: "layers.external", ID: "root", Value: "example.com/log", Reason: "Writes: the log."},
		{Field: "components.depends_on", ID: "library", Value: "items"},
		{Field: "components.modules", ID: "library", Value: "example.com/log"},
		{Field: "components.modules", ID: "library", Value: "example.com/z"},
		{Field: "test_modules", Value: "example.com/assert"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want.Layers[0].Uses = []string{"store"}
	want.Layers[0].External = []External{{Path: "example.com/log", Reason: "Writes: the log."}}
	want.Components[0].DependsOn = []string{"items"}
	want.Components[0].Modules = []string{"example.com/log", "example.com/z"}
	want.TestModules = []string{"example.com/assert"}
	if diff := cmp.Diff(want, mustParse(t, string(data))); diff != "" {
		t.Error(diff)
	}
	if findings := Validate(mustParse(t, string(data)), "m"); len(findings) != 0 {
		t.Errorf("Validate() = %v", findings)
	}
	for _, p := range []Permission{{Field: "layers.uses", ID: "unknown", Value: "store"}, {Field: "unknown.uses", ID: "root", Value: "store"}} {
		if data, err := Permit(document, []Permission{p}); err == nil || data != nil {
			t.Errorf("Permit(%v) = %s, %v, want an error", p, data, err)
		}
	}
}

func TestExtendInvalidDocument(t *testing.T) {
	for _, data := range []string{"", "[", "[a]", "a: 1\n---\na: 1\n"} {
		if got, err := Extend([]byte(data), &Decisions{People: []Element{{ID: "p"}}}); err == nil || got != nil {
			t.Errorf("Extend(%q) = %s, %v, want an error", data, got, err)
		}
	}
}

func TestReplacePackages(t *testing.T) {
	doc := `# model comment
version: 2
module: example.com/shop
system:
  id: shop
  name: Shop
  description: Sells items.
people: []
external_systems: []
relationships: []
containers:
  - id: program
    name: Program
    technology: Go
    description: The shop program.
layers:
  - id: internal
    directory: internal
    description: Internal packages.
    uses: []
    external: []
components:
  - id: api
    containers: [program]
    description: API component.
    packages:
      - example.com/shop/internal/client # keep client comment
      - example.com/shop/internal/format # replaced comment
      - example.com/shop/internal/types
    depends_on: [store]
  - id: store
    containers: [program]
    description: Store component.
    packages:
      - example.com/shop/internal/store # keep store comment
test_modules: []
rules: []
`
	got, err := ReplacePackages([]byte(doc),
		Component{ID: "api", Packages: []string{"example.com/shop/internal/client"}},
		Component{ID: "store", Packages: []string{"example.com/shop/internal/format", "example.com/shop/internal/store", "example.com/shop/internal/types"}},
	)
	if err != nil {
		t.Fatalf("ReplacePackages() error = %v", err)
	}
	text := string(got)
	for _, want := range []string{"# model comment", "# keep client comment", "# keep store comment"} {
		if !strings.Contains(text, want) {
			t.Errorf("ReplacePackages() missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "# replaced comment") {
		t.Errorf("ReplacePackages() kept comment on moved entry:\n%s", text)
	}
	parsed := mustParse(t, text)
	if findings := Validate(parsed, "model.yaml"); len(findings) != 0 {
		t.Errorf("Validate() = %v", findings)
	}
	if diff := cmp.Diff([]string{"example.com/shop/internal/client"}, parsed.Components[0].Packages); diff != "" {
		t.Errorf("api packages diff:\n%s", diff)
	}
	if diff := cmp.Diff([]string{"example.com/shop/internal/format", "example.com/shop/internal/store", "example.com/shop/internal/types"}, parsed.Components[1].Packages); diff != "" {
		t.Errorf("store packages diff:\n%s", diff)
	}
	if data, err := ReplacePackages([]byte(doc), Component{ID: "missing", Packages: []string{"example.com/shop/internal/store"}}); err == nil || data != nil {
		t.Errorf("ReplacePackages(missing) = %s, %v, want error", data, err)
	}
}

func TestReplacePackagesAlias(t *testing.T) {
	shared := `version: 2
module: example.com/shop
system: {id: shop, name: Shop, description: Sells items.}
layers:
  - {id: root, directory: ., description: Root., uses: &none [], external: *none}
components:
  - {id: api, containers: [p], description: API., packages: [example.com/shop]}
`
	if data, err := ReplacePackages([]byte(shared), Component{ID: "api", Packages: []string{"example.com/shop/a"}}); !errors.Is(err, ErrAlias) || data != nil {
		t.Errorf("ReplacePackages() = %s, %v, want ErrAlias", data, err)
	}
}

func TestReplacePackagesFlowComments(t *testing.T) {
	doc := `version: 2
module: example.com/shop
system: {id: shop, name: Shop, description: Sells items.}
people: []
external_systems: []
relationships: []
containers:
  - {id: program, name: Program, technology: Go, description: The shop program.}
layers:
  - {id: internal, directory: internal, description: Internal., uses: [], external: []}
components:
  - id: api
    containers: [program]
    description: API.
    packages: [example.com/shop/internal/client, example.com/shop/internal/format, example.com/shop/internal/types] # api packages note
  - id: store
    containers: [program]
    description: Store.
    packages: [example.com/shop/internal/store] # store owns persistence
test_modules: []
rules: []
`
	got, err := ReplacePackages([]byte(doc),
		Component{ID: "api", Packages: []string{"example.com/shop/internal/client"}},
		Component{ID: "store", Packages: []string{"example.com/shop/internal/store", "example.com/shop/internal/format", "example.com/shop/internal/types"}},
	)
	if err != nil {
		t.Fatalf("ReplacePackages() error = %v", err)
	}
	text := string(got)
	for _, want := range []string{"# api packages note", "# store owns persistence"} {
		if !strings.Contains(text, want) {
			t.Errorf("ReplacePackages() dropped flow-list comment %q:\n%s", want, text)
		}
	}
	if findings := Validate(mustParse(t, text), "model.yaml"); len(findings) != 0 {
		t.Errorf("Validate() = %v", findings)
	}
}

func TestReplacePackagesKeyComment(t *testing.T) {
	doc := `version: 2
module: example.com/shop
system: {id: shop, name: Shop, description: Sells items.}
people: []
external_systems: []
relationships: []
containers:
  - {id: program, name: Program, technology: Go, description: The shop program.}
layers:
  - {id: internal, directory: internal, description: Internal., uses: [], external: []}
components:
  - id: api
    containers: [program]
    description: API.
    packages: # api note
      - example.com/shop/internal/client
      - example.com/shop/internal/format
      - example.com/shop/internal/types
  - id: store
    containers: [program]
    description: Store.
    packages:
      - example.com/shop/internal/store
test_modules: []
rules: []
`
	got, err := ReplacePackages([]byte(doc),
		Component{ID: "api", Packages: []string{"example.com/shop/internal/client"}},
		Component{ID: "store", Packages: []string{"example.com/shop/internal/store", "example.com/shop/internal/format", "example.com/shop/internal/types"}},
	)
	if err != nil {
		t.Fatalf("ReplacePackages() error = %v", err)
	}
	text := string(got)
	if !strings.Contains(text, "packages: # api note") {
		t.Errorf("ReplacePackages() moved or dropped key comment:\n%s", text)
	}
	if strings.Contains(text, "id: store # api note") {
		t.Errorf("ReplacePackages() attached api comment to store:\n%s", text)
	}
}
