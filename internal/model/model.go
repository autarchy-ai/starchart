// Package model reads and validates module models, system policies and import reports.
// System policies keep cross-unit permissions separate from local module checks.
//
// A model describes one Go module: its C4 context and containers, the layers
// that own its directories, the components that own its packages, and the
// rules that forbid imports, symbols, import paths, call paths and methods in
// parts of the code. It can also declare the builds with declared Go interfaces.
// The format has versions 1, 2 and 3, which docs/model.md describes.
package model

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/schema"
)

// Model is the architecture model of a Go module.
type Model struct {
	// Version is the format version of the model.
	Version int `yaml:"version"`
	// Module is the path of the Go module that the model describes.
	Module string `yaml:"module"`
	// System is the software system.
	System Element `yaml:"system"`
	// People are the people who use the system.
	People []Element `yaml:"people"`
	// ExternalSystems are the systems outside the system.
	ExternalSystems []Element `yaml:"external_systems"`
	// Relationships connect the system, people, external systems and containers.
	Relationships []Relationship `yaml:"relationships"`
	// Containers are the deployable and runtime units of the system.
	Containers []Container `yaml:"containers"`
	// Layers own the directories of the module.
	Layers []Layer `yaml:"layers"`
	// Components own the packages of the module.
	Components []Component `yaml:"components"`
	// TestModules are the external modules that any test file can import.
	TestModules []string `yaml:"test_modules"`
	// TestSupport are the packages that only test files and other test
	// support packages can import.
	TestSupport []string `yaml:"test_support"`
	// Rules forbid imports, symbols, import paths, call paths and methods in parts of the code.
	Rules []Rule `yaml:"rules"`
	// APIConfigurations are the builds whose exported APIs have declared
	// interfaces. Versions 2 and 3 have them.
	APIConfigurations []APIConfiguration `yaml:"api_configurations"`
}

// An Element is the system, a person or an external system.
type Element struct {
	ID          string `yaml:"id"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// A Relationship connects two elements or containers.
type Relationship struct {
	From        string `yaml:"from"`
	To          string `yaml:"to"`
	Description string `yaml:"description"`
	Technology  string `yaml:"technology"`
}

// A Container is a deployable or runtime unit of the system.
type Container struct {
	ID          string `yaml:"id"`
	Name        string `yaml:"name"`
	Technology  string `yaml:"technology"`
	Description string `yaml:"description"`
}

// A Layer owns one directory of the module and every package below it, except
// the directory ".", which owns only the package at the module root.
type Layer struct {
	ID          string `yaml:"id"`
	Directory   string `yaml:"directory"`
	Description string `yaml:"description"`
	// Uses are the other layers that the packages of the layer can import.
	Uses []string `yaml:"uses"`
	// External are the packages outside the module and the standard library
	// that the packages of the layer can import.
	External []External `yaml:"external"`
	// Isolated forbids dependencies between the components of the layer.
	Isolated bool `yaml:"isolated"`
}

// An External allows the packages of a layer to import one package, or the
// packages below a path in the same module when the path ends in "/...".
type External struct {
	Path   string `yaml:"path"`
	Reason string `yaml:"reason"`
}

// A Component owns packages of the module.
type Component struct {
	ID string `yaml:"id"`
	// Containers are the containers that run the component.
	Containers  []string `yaml:"containers"`
	Description string   `yaml:"description"`
	// Packages are import paths, and a path that ends in "/..." also owns the
	// packages below it.
	Packages []string `yaml:"packages"`
	// DependsOn are the components that the component can import.
	DependsOn []string `yaml:"depends_on"`
	// Modules are the external modules that the component can import.
	Modules []string `yaml:"modules"`
}

// A Rule forbids imports, symbols, import paths, call paths and methods in a
// scope of the code. Version 1 has only the import and symbol prohibitions,
// the layers of the scope and the excepted components. Version 3 adds
// ForbidCallPaths.
type Rule struct {
	ID          string `yaml:"id"`
	Description string `yaml:"description"`
	Scope       Scope  `yaml:"scope"`
	// ForbidImports are import paths, and a path that ends in "/..." also
	// matches the paths below it.
	ForbidImports []string `yaml:"forbid_imports"`
	// ForbidSymbols are "importpath.Name" symbols or builtin function names.
	ForbidSymbols []string `yaml:"forbid_symbols"`
	// ForbidReachable are package patterns in the module that no package in
	// scope can reach through imports of the active build.
	ForbidReachable []string `yaml:"forbid_reachable"`
	// ForbidCallPaths are package patterns in the module that no package in
	// scope can reach through direct calls of the active build.
	ForbidCallPaths []string `yaml:"forbid_call_paths"`
	// ForbidMethods are the methods that no file in scope can use in the
	// active build.
	ForbidMethods []Method `yaml:"forbid_methods"`
	// PermitPackages are the import patterns that ForbidImports,
	// ForbidReachable and ForbidCallPaths of this rule do not include. A
	// forbidden path cannot go through them.
	PermitPackages []string `yaml:"permit_packages"`
	// Fix states how to correct a finding of the rule.
	Fix string `yaml:"fix"`
	// ExceptComponents are the components that the rule does not apply to.
	ExceptComponents []string `yaml:"except_components"`
	// ExceptPackages are the package patterns that the rule does not apply to.
	ExceptPackages []string `yaml:"except_packages"`
	// ExceptTestComponents are the components whose test files and test
	// support packages the rule does not apply to.
	ExceptTestComponents []string `yaml:"except_test_components"`
}

// A Method identifies one exported method by the named type that declares it.
type Method struct {
	// Package is the exact import path of the package that declares the type.
	Package string `yaml:"package"`
	// Receiver is the name of the type, without a pointer or type arguments.
	Receiver string `yaml:"receiver"`
	// Name is the name of the method.
	Name string `yaml:"method"`
}

// String returns the method as "importpath.Receiver.Name".
func (m Method) String() string { return m.Package + "." + m.Receiver + "." + m.Name }

// A Scope selects the code that a rule applies to. A package must match one
// entry of each list that is not empty.
type Scope struct {
	// Layers are the layers whose packages the rule applies to.
	Layers []string `yaml:"layers"`
	// Components are the components whose packages the rule applies to.
	Components []string `yaml:"components"`
	// Packages are the package patterns that the rule applies to.
	Packages []string `yaml:"packages"`
	// TestFiles makes the rule apply to test files and test support packages.
	TestFiles bool `yaml:"test_files"`
}

// An APIConfiguration is one Go build. A file declares the interface of each
// package in that build.
type APIConfiguration struct {
	// ID is also the name of the interface file, without its extension.
	ID     string `yaml:"id"`
	GOOS   string `yaml:"goos"`
	GOARCH string `yaml:"goarch"`
	// Tags are the build tags.
	Tags []string `yaml:"tags"`
}

// Parse decodes a model and validates it against the JSON schema of the
// model format. It returns a finding for each value that breaks the schema,
// with location as the path of the model file. It returns an error when the
// data is not one YAML document.
func Parse(data []byte, location string) (*Model, []finding.Finding, error) {
	return parseDocument[Model](data, location, "model", modelFix, schema.Validate)
}

// parseDocument decodes one YAML document into a T after the schema check of
// validate. The name of the format and the fix are for its diagnostics.
func parseDocument[T any](data []byte, location, format, fix string, validate func(any) ([]schema.Violation, error)) (*T, []finding.Finding, error) {
	var document any
	if err := DecodeYAML(data, &document); err != nil {
		return nil, nil, fmt.Errorf("decode the %s: %w", format, err)
	}
	violations, err := validate(document)
	if err != nil {
		return nil, nil, fmt.Errorf("validate the %s: %w", format, err)
	}
	if len(violations) > 0 {
		findings := make([]finding.Finding, len(violations))
		for i, v := range violations {
			findings[i] = finding.Finding{
				Location: location,
				Rule:     finding.Model,
				Message:  fmt.Sprintf("the value at %q breaks the schema: %s", v.Location, v.Message),
				Fix:      fix,
			}
		}
		return nil, findings, nil
	}
	var parsed T
	if err := DecodeYAML(data, &parsed); err != nil {
		return nil, nil, fmt.Errorf("decode the %s: %w", format, err)
	}
	return &parsed, nil, nil
}

// DecodeYAML decodes one YAML document into v. Fields that a struct in v
// does not declare fail, and a second document fails.
func DecodeYAML(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("decode the YAML document: %w", err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("decode the YAML document: more than one document")
	}
	return nil
}
