// Package schema holds the JSON schemas of the architecture model, versions 1,
// 2 and 3, and validates a decoded model against them. Each schema states the structure
// of the model, and the checker adds the semantic rules that the schema
// cannot express.
package schema

import (
	"bytes"
	// The go:embed directive below needs the embed package.
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// modelSchema is the JSON schema of the version 1 model. Editors can use the same file
// through its identifier.
//
//go:embed model.schema.json
var modelSchema []byte

// modelV2Schema is the JSON schema of the version 2 model.
//
//go:embed model-v2.schema.json
var modelV2Schema []byte

// modelV3Schema is the JSON schema of the version 3 model.
//
//go:embed model-v3.schema.json
var modelV3Schema []byte

//go:embed decisions.schema.json
var decisionsSchema []byte

//go:embed system.schema.json
var systemSchema []byte

//go:embed system-v2.schema.json
var systemV2Schema []byte

//go:embed import-report.schema.json
var importReportSchema []byte

//go:embed import-report-v2.schema.json
var importReportV2Schema []byte

// Cached schemas are immutable after compilation and safe for concurrent validation.
//
//nolint:gochecknoglobals // Compile each embedded schema once for the process.
var moduleCompiled = sync.OnceValues(func() (*jsonschema.Schema, error) { return compile(modelSchema) })

//nolint:gochecknoglobals // Compile each embedded schema once for the process.
var moduleV2Compiled = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return compileAt(modelV2Schema, modelV2ID)
})

//nolint:gochecknoglobals // Compile each embedded schema once for the process.
var moduleV3Compiled = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return compileAt(modelV3Schema, modelV3ID)
})

//nolint:gochecknoglobals // Compile each embedded schema once for the process.
var decisionsCompiled = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return compileAt(decisionsSchema, "https://github.com/autarchy-ai/starchart/schema/decisions.schema.json")
})

//nolint:gochecknoglobals // Compile each embedded schema once for the process.
var systemCompiled = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return compileAt(systemSchema, systemID)
})

//nolint:gochecknoglobals // Compile each embedded schema once for the process.
var systemV2Compiled = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return compileAt(systemV2Schema, "https://github.com/autarchy-ai/starchart/schema/system-v2.schema.json")
})

//nolint:gochecknoglobals // Compile each embedded schema once for the process.
var reportCompiled = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return compileAt(importReportSchema, importReportID)
})

//nolint:gochecknoglobals // Compile each embedded schema once for the process.
var reportV2Compiled = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return compileAt(importReportV2Schema, "https://github.com/autarchy-ai/starchart/schema/import-report-v2.schema.json")
})

// ValidateDecisions validates the decisions that add entries to a model.
func ValidateDecisions(document any) ([]Violation, error) {
	return validateCached(document, decisionsCompiled)
}

// ValidateSystem validates the separate system document against the schema of
// its version. The schema of version 1 applies when the version is not "2".
func ValidateSystem(document any) ([]Violation, error) {
	if fields, ok := document.(map[string]any); ok && fields["version"] == "2" {
		return validateCached(document, systemV2Compiled)
	}
	return validateCached(document, systemCompiled)
}

// ValidateImportReport validates an import report against the schema of its
// version. The schema of version 1 applies when the version is not "2".
func ValidateImportReport(document any) ([]Violation, error) {
	if fields, ok := document.(map[string]any); ok && fields["version"] == "2" {
		return validateCached(document, reportV2Compiled)
	}
	return validateCached(document, reportCompiled)
}

// ValidateResolution reuses the report selection contract for CI bindings.
func ValidateResolution(document any) ([]Violation, error) {
	return validatePart(document, reportCompiled, func(report *jsonschema.Schema) *jsonschema.Schema {
		return report.Properties["imports"].Items2020.Properties["resolution"]
	})
}

// ValidateScope reuses the report scope contract for the scopes that CI expects.
func ValidateScope(document any) ([]Violation, error) {
	return validatePart(document, reportCompiled, func(report *jsonschema.Schema) *jsonschema.Schema {
		return report.Properties["scope"]
	})
}

// ValidateLayerDirectory applies the constraint of layers[].directory
// in the schema of the model version to one value.
func ValidateLayerDirectory(version int, directory string) ([]Violation, error) {
	return validatePart(directory, partCompiledFor(version), func(model *jsonschema.Schema) *jsonschema.Schema {
		return model.Properties["layers"].Items2020.Properties["directory"]
	})
}

// ValidateComponentPackage applies the constraint of components[].packages[]
// in the schema of the model version to one value.
func ValidateComponentPackage(version int, pattern string) ([]Violation, error) {
	return validatePart(pattern, partCompiledFor(version), func(model *jsonschema.Schema) *jsonschema.Schema {
		return model.Properties["components"].Items2020.Properties["packages"].Items2020
	})
}

// partCompiledFor returns the schema whose direct property definitions apply
// to layer directories and component packages for version. Version 3 shares
// those definitions with version 2.
func partCompiledFor(version int) func() (*jsonschema.Schema, error) {
	if version >= 2 {
		return moduleV2Compiled
	}
	return moduleCompiled
}

// compiledFor returns the schema of a model version. The schema of version 1
// applies when the version is not 2 or 3.
func compiledFor(version any) func() (*jsonschema.Schema, error) {
	switch fmt.Sprint(version) {
	case "2":
		return moduleV2Compiled
	case "3":
		return moduleV3Compiled
	default:
		return moduleCompiled
	}
}

// id is the identifier of the schema, as its $id states.
const id = "https://github.com/autarchy-ai/starchart/schema/model.schema.json"

// modelV2ID is the identifier of the version 2 schema. The decisions and
// version 3 schemas refer to it.
const modelV2ID = "https://github.com/autarchy-ai/starchart/schema/model-v2.schema.json"

// modelV3ID is the identifier of the version 3 schema.
const modelV3ID = "https://github.com/autarchy-ai/starchart/schema/model-v3.schema.json"

// systemID is the identifier of the version 1 system schema. The version 2
// system schema refers to it.
const systemID = "https://github.com/autarchy-ai/starchart/schema/system.schema.json"

// importReportID is the identifier of the version 1 import report schema. The
// version 2 import report schema refers to it.
const importReportID = "https://github.com/autarchy-ai/starchart/schema/import-report.schema.json"

// A Violation is one value of a model that breaks the schema.
type Violation struct {
	// Location is the JSON pointer of the value in the model, such as
	// /layers/0/id. The root is the empty string.
	Location string
	// Message states the constraint that the value breaks.
	Message string
}

// versionLocation is the JSON pointer of the version of a model.
const versionLocation = "/version"

// Validate validates a model document against the schema of its version. The
// schema of version 1 applies when the version is not 2 or 3. The document is the
// result of decoding a YAML or JSON model into maps with string keys, slices
// and scalars. Validate returns the violations in JSON pointer order, or
// an error when the document has a value that JSON cannot hold.
func Validate(document any) ([]Violation, error) {
	fields, _ := document.(map[string]any)
	violations, err := validateCached(document, compiledFor(fields["version"]))
	for i := range violations {
		if violations[i].Location == versionLocation {
			// One schema names only its own version.
			violations[i].Message = "value must be the integer 1, 2 or 3"
		}
	}
	return violations, err
}

func validate(document any, sch *jsonschema.Schema) ([]Violation, error) {
	data, err := json.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("convert the model to JSON: %w", err)
	}
	instance, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("convert the model to JSON: %w", err)
	}
	err = sch.Validate(instance)
	var invalid *jsonschema.ValidationError
	if !errors.As(err, &invalid) {
		return nil, err
	}
	var violations []Violation
	collect(invalid, message.NewPrinter(language.English), &violations)
	slices.SortStableFunc(violations, func(a, b Violation) int { return strings.Compare(a.Location, b.Location) })
	return slices.Compact(violations), nil
}

// compile compiles the schema in data under the identifier of the model
// schema.
func compile(data []byte) (*jsonschema.Schema, error) {
	return compileAt(data, id)
}

func compileAt(data []byte, identifier string) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("read the model schema: %w", err)
	}
	c := jsonschema.NewCompiler()
	c.UseLoader(offlineLoader{})
	if err = c.AddResource(identifier, doc); err != nil {
		return nil, fmt.Errorf("add the model schema: %w", err)
	}
	sch, err := c.Compile(identifier)
	if err != nil {
		return nil, fmt.Errorf("compile the model schema: %w", err)
	}
	return sch, nil
}

// collect appends the leaf errors of e, which name the constraints that the
// values break, in the words of p.
func collect(e *jsonschema.ValidationError, p *message.Printer, violations *[]Violation) {
	if len(e.Causes) > 0 {
		for _, cause := range e.Causes {
			collect(cause, p, violations)
		}
		return
	}
	location := ""
	if len(e.InstanceLocation) > 0 {
		location = "/" + strings.Join(e.InstanceLocation, "/")
	}
	*violations = append(*violations, Violation{Location: location, Message: e.ErrorKind.LocalizedString(p)})
}

// offlineLoader forbids file and network resolution outside embedded resources.
type offlineLoader struct{}

func (offlineLoader) Load(url string) (any, error) {
	switch url {
	case modelV2ID:
		return jsonschema.UnmarshalJSON(bytes.NewReader(modelV2Schema))
	case systemID:
		return jsonschema.UnmarshalJSON(bytes.NewReader(systemSchema))
	case importReportID:
		return jsonschema.UnmarshalJSON(bytes.NewReader(importReportSchema))
	default:
		return nil, errors.New("external schema loading is disabled")
	}
}

func validateCached(document any, compiled func() (*jsonschema.Schema, error)) ([]Violation, error) {
	return validatePart(document, compiled, func(sch *jsonschema.Schema) *jsonschema.Schema { return sch })
}

// validatePart validates document against the part of a compiled schema that part selects.
func validatePart(document any, compiled func() (*jsonschema.Schema, error), part func(*jsonschema.Schema) *jsonschema.Schema) ([]Violation, error) {
	sch, err := compiled()
	if err != nil {
		return nil, err
	}
	return validate(document, part(sch))
}
