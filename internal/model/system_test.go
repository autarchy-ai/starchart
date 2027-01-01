package model

import (
	"strings"
	"testing"
)

const systemFixture = `{"version":"1","units":[{"id":"shop","repo":"team/shop","language":"go","root":"example.org/shop"},{"id":"stock","repo":"team/stock","language":"go","root":"example.org/stock"}],"interfaces":[{"owner":"stock","id":"read","imports":["example.org/stock/api"]},{"owner":"stock","id":"http","service":"contracts/stock/v1"}],"permissions":[{"consumer":"shop","provider":"stock","interface":"read"}],"services":[{"consumer":"shop","provider":"stock","interface":"http"}]}`

func TestParseSystem(t *testing.T) {
	m, err := ParseSystem([]byte(systemFixture))
	if err != nil || m == nil {
		t.Fatalf("valid system: %v", err)
	}
	for name, data := range map[string]string{
		"version":              strings.Replace(systemFixture, `"version":"1"`, `"version":"3"`, 1),
		"unknown":              strings.Replace(systemFixture, `"version":"1"`, `"version":"1","hidden":1`, 1),
		"duplicate unit":       strings.Replace(systemFixture, `"id":"stock","repo"`, `"id":"shop","repo"`, 1),
		"duplicate root":       strings.Replace(systemFixture, `"root":"example.org/stock"`, `"root":"example.org/shop"`, 1),
		"wrong owner":          strings.Replace(systemFixture, `"owner":"stock"`, `"owner":"shop"`, 1),
		"internal":             strings.ReplaceAll(systemFixture, "/api", "/internal/api"),
		"wildcard":             strings.ReplaceAll(systemFixture, "stock/api", "stock/..."),
		"missing reference":    strings.ReplaceAll(systemFixture, `"consumer":"shop"`, `"consumer":"absent"`),
		"wrong interface kind": strings.Replace(systemFixture, `"interface":"read"`, `"interface":"http"`, 1),
		"duplicate public":     strings.Replace(systemFixture, `"example.org/stock/api"]`, `"example.org/stock/api","example.org/stock/api"]`, 1),
		"zero units":           `{"version":"1","units":[],"interfaces":[],"permissions":[],"services":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			if m, err := ParseSystem([]byte(data)); err == nil || m != nil {
				t.Fatalf("invalid model accepted: %v", m)
			}
		})
	}
}

func TestPythonOwnershipAndServiceDeclarations(t *testing.T) {
	data := `{"version":"1","units":[{"id":"shop","repo":"team/shop","language":"go","root":"example.org/shop"},{"id":"stock","repo":"team/stock","language":"python","root":"stock"}],"interfaces":[{"owner":"stock","id":"http","service":"contracts/stock/v1"}],"permissions":[],"services":[{"consumer":"shop","provider":"stock","interface":"http"}]}`
	if _, err := ParseSystem([]byte(data)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"stock", "stock.api", "_stock.api", "match.case"} {
		if !NativeName(Python, name) {
			t.Fatalf("valid Python name rejected: %s", name)
		}
	}
	for _, name := range []string{"stock..api", "stock.class", "stock.3api", "stóck.api"} {
		if NativeName(Python, name) {
			t.Fatalf("invalid Python name accepted: %s", name)
		}
	}
	for _, change := range []func(*System){
		func(s *System) { s.Units = append(s.Units, Unit{ID: "nested", Language: Python, Root: "stock.api"}) },
		func(s *System) { s.Interfaces = append(s.Interfaces, s.Interfaces[0]) },
		func(s *System) {
			s.Interfaces = append(s.Interfaces, Interface{Owner: "shop", ID: "duplicate", Service: "contracts/stock/v1"})
		},
		func(s *System) { s.Permissions = []Grant{s.Services[0].Grant}; s.Services = nil },
		func(s *System) { s.Services = append(s.Services, s.Services[0]) },
	} {
		s, err := ParseSystem([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		change(s)
		if err := s.Validate(); err == nil {
			t.Fatal("invalid ownership or service accepted")
		}
	}
}

func TestNestedGoModulePublicOwner(t *testing.T) {
	s, err := ParseSystem([]byte(systemFixture))
	if err != nil {
		t.Fatal(err)
	}
	s.Units = append(s.Units, Unit{ID: "nested", Repo: "team/stock", Language: "go", Root: "example.org/stock/nested"})
	s.Interfaces = append(s.Interfaces, Interface{Owner: "nested", ID: "read", Imports: []string{"example.org/stock/nested/api"}})
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	s.Interfaces[0].Imports = append(s.Interfaces[0].Imports, "example.org/stock/nested/private")
	if err := s.Validate(); err == nil {
		t.Fatal("parent published nested module import")
	}
}

const operationsFixture = `{"version":"2","units":[{"id":"shop","repo":"team/shop","language":"python","root":"shop"},{"id":"stock","repo":"team/stock","language":"go","root":"example.org/stock"}],"interfaces":[{"owner":"stock","id":"read","imports":["example.org/stock/api"]},{"owner":"stock","id":"http","service":"contracts/stock/v1","operations":["getItem","listItems"]},{"owner":"stock","id":"events","service":"contracts/events/v1"}],"permissions":[{"consumer":"shop","provider":"stock","interface":"http"}],"services":[{"consumer":"shop","provider":"stock","interface":"http","operations":["getItem"]}]}`

func TestParseSystemOperations(t *testing.T) {
	const link = `"interface":"http","operations":["getItem"]}]`
	for name, data := range map[string]string{
		"operations":            operationsFixture,
		"opaque link":           strings.Replace(operationsFixture, link, `"interface":"http"}]`, 1),
		"version 1 as 2":        strings.Replace(systemFixture, `"version":"1"`, `"version":"2"`, 1),
		"undeclared required":   strings.Replace(operationsFixture, link, `"interface":"http","operations":["removed"]}]`, 1),
		"punctuation in the ID": strings.ReplaceAll(operationsFixture, "getItem", "items/get.v1:one-a_b"),
	} {
		t.Run(name, func(t *testing.T) {
			s, err := ParseSystem([]byte(data))
			if err != nil {
				t.Fatal(err)
			}
			if name == "operations" && (len(s.Interfaces[1].Operations) != 2 || len(s.Services[0].Operations) != 1 || s.Services[0].Consumer != "shop") {
				t.Fatalf("operations lost: %+v", s)
			}
		})
	}
	for name, data := range map[string]string{
		"version 1":                strings.Replace(operationsFixture, `"version":"2"`, `"version":"1"`, 1),
		"operations on imports":    strings.Replace(operationsFixture, `"imports":["example.org/stock/api"]`, `"imports":["example.org/stock/api"],"operations":["getItem"]`, 1),
		"link to opaque interface": strings.Replace(operationsFixture, `"interface":"http","operations"`, `"interface":"events","operations"`, 1),
		"permission to opaque":     strings.Replace(operationsFixture, `"interface":"http"}],"services"`, `"interface":"events"}],"services"`, 1),
		"permission to imports":    strings.Replace(operationsFixture, `"interface":"http"}],"services"`, `"interface":"read"}],"services"`, 1),
		"permission operations":    strings.Replace(operationsFixture, `"interface":"http"}],"services"`, `"interface":"http","operations":["getItem"]}],"services"`, 1),
		"empty list":               strings.Replace(operationsFixture, link, `"interface":"http","operations":[]}]`, 1),
		"duplicate operation":      strings.Replace(operationsFixture, link, `"interface":"http","operations":["getItem","getItem"]}]`, 1),
		"duplicate link":           strings.Replace(operationsFixture, link, `"interface":"http","operations":["getItem"]},{"consumer":"shop","provider":"stock","interface":"http","operations":["listItems"]}]`, 1),
		"space in the ID":          strings.ReplaceAll(operationsFixture, "getItem", "get item"),
		"long ID":                  strings.ReplaceAll(operationsFixture, "getItem", strings.Repeat("a", 129)),
	} {
		t.Run(name, func(t *testing.T) {
			if s, err := ParseSystem([]byte(data)); err == nil || err.Error() != RuleInvalidModel || s != nil {
				t.Fatalf("invalid operations: %+v, %v", s, err)
			}
		})
	}
}

// CheckSystem calls only Validate, so Validate must hold without the schema.
func TestValidateOperationsWithoutSchema(t *testing.T) {
	for name, change := range map[string]func(*System){
		"version 1 interface":     func(s *System) { s.Version = "1"; s.Services = nil; s.Permissions = nil },
		"operations on an import": func(s *System) { s.Interfaces[0].Operations = []string{"getItem"} },
	} {
		s, err := ParseSystem([]byte(operationsFixture))
		if err != nil {
			t.Fatal(err)
		}
		change(s)
		if s.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
