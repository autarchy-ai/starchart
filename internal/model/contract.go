package model

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"unicode/utf8"

	"github.com/getkin/kin-openapi/openapi3"
	"go.yaml.in/yaml/v3"
)

// Contract holds the only facts of an OpenAPI document that the comparison uses.
type Contract struct {
	// Revision is sha256: and the hexadecimal digest of the document bytes.
	Revision string
	// Operations has each operationId below the paths of the document.
	Operations map[string]bool
}

// ParseContract reads one self-contained OpenAPI 3.0 or 3.1 document. It opens
// no file and makes no request.
//
// The YAML and OpenAPI libraries cannot stop, and a small document can take an
// exponential time. Thus all parsing runs in a goroutine that can continue
// after ctx ends, until the document is complete or the process exits.
func ParseContract(ctx context.Context, data []byte) (*Contract, error) {
	if len(data) > ContractLimit {
		return nil, invalid(RuleResourceLimit)
	}
	type result struct {
		operations map[string]bool
		err        error
	}
	done := make(chan result, 1)
	go func() {
		operations, err := contractOperations(ctx, data)
		done <- result{operations, err}
	}()
	select {
	case <-ctx.Done():
		return nil, invalid(RuleResourceLimit)
	case r := <-done:
		if r.err != nil {
			return nil, invalid(contractRule(r.err))
		}
		digest := sha256.Sum256(data)
		return &Contract{Revision: "sha256:" + hex.EncodeToString(digest[:]), Operations: r.operations}, nil
	}
}

// checkContractVersion rejects what the library accepts without an error:
// other versions and a second document. The library reads a document with the
// control character U+0085 differently, so that character is not valid.
func checkContractVersion(data []byte) error {
	if !utf8.Valid(data) || bytes.ContainsRune(data, '\u0085') {
		return invalid(RuleInvalidContract)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var header struct {
		OpenAPI string `yaml:"openapi"`
	}
	if err := dec.Decode(&header); err != nil {
		return invalid(RuleInvalidContract)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return invalid(RuleInvalidContract)
	}
	switch (&openapi3.T{OpenAPI: header.OpenAPI}).OpenAPIMajorMinor() {
	case "3.0", "3.1":
		return nil
	default:
		return invalid(RuleUnsupportedVersion)
	}
}

// contractOperations returns the operationId values below the paths. It uses
// the default loader, which refuses external references.
// The omitted checks do not affect operations.
func contractOperations(ctx context.Context, data []byte) (map[string]bool, error) {
	if err := checkContractVersion(data); err != nil {
		return nil, err
	}
	doc, err := openapi3.NewLoader().LoadFromData(data)
	if err != nil {
		return nil, err
	}
	if err := doc.Validate(ctx, openapi3.DisableExamplesValidation(), openapi3.DisableSchemaDefaultsValidation(), openapi3.DisableSchemaPatternValidation()); err != nil {
		return nil, err
	}
	operations := map[string]bool{}
	for _, item := range doc.Paths.Map() {
		for _, operation := range item.Operations() {
			if operation.OperationID != "" {
				operations[operation.OperationID] = true
			}
		}
	}
	return operations, nil
}

// contractRule keeps the text of the library, which contains contract values,
// out of the result.
func contractRule(err error) string {
	if input, ok := errors.AsType[*InputError](err); ok {
		return input.Rule
	}
	if _, ok := errors.AsType[*openapi3.DisallowedExternalRefError](err); ok {
		return RuleExternalReference
	}
	if _, ok := errors.AsType[*openapi3.DuplicateOperationIDError](err); ok {
		return RuleAmbiguousOperation
	}
	if _, ok := errors.AsType[*openapi3.ConflictingPathsError](err); ok {
		return RuleAmbiguousOperation
	}
	return RuleInvalidContract
}
