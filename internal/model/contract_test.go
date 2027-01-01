package model

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const contractFixture = `openapi: 3.0.3
info: {title: Stock, version: "1"}
paths:
  /items:
    get:
      operationId: listItems
      responses:
        "200": {$ref: "#/components/responses/Items"}
  /items/{id}:
    parameters:
      - {name: id, in: path, required: true, schema: {type: string}}
    get:
      operationId: getItem
      responses:
        "200": {description: One item}
    delete:
      responses:
        "204": {description: No operationId}
components:
  responses:
    Items: {description: All items}
`

const contractJSON = `{"openapi":"3.1.1","info":{"title":"Stock","version":"1"},"paths":{"/items":{"get":{"operationId":"listItems","responses":{"200":{"description":"All items"}}}}},"webhooks":{"changed":{"post":{"operationId":"itemChanged","responses":{"200":{"description":"Received"}}}}}}`

func TestParseContract(t *testing.T) {
	c, err := ParseContract(t.Context(), []byte(contractFixture))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Operations) != 2 || !c.Operations["listItems"] || !c.Operations["getItem"] {
		t.Fatalf("operations: %v", c.Operations)
	}
	// The digest is the SHA-256 of the exact bytes, as sha256sum prints it.
	changed, err := ParseContract(t.Context(), []byte(contractFixture+"\n"))
	if err != nil || !strings.HasPrefix(c.Revision, "sha256:") || len(c.Revision) != len("sha256:")+64 || changed.Revision == c.Revision {
		t.Fatalf("revisions: %q %+v %v", c.Revision, changed, err)
	}
	c, err = ParseContract(t.Context(), []byte(contractJSON))
	if err != nil || len(c.Operations) != 1 || !c.Operations["listItems"] {
		t.Fatalf("webhooks are not provider operations: %+v, %v", c, err)
	}
}

func TestParseContractAccepts(t *testing.T) {
	for name, data := range map[string]string{
		"recursive schema":    contractFixture + "  schemas:\n    Node: {type: object, properties: {next: {$ref: '#/components/schemas/Node'}}}\n",
		"unsupported pattern": contractFixture + "  schemas:\n    Name: {type: string, pattern: '^(?!x)'}\n",
		"wrong default":       contractFixture + "  schemas:\n    Name: {type: string, default: 1, example: 2}\n",
		"no operations":       "openapi: 3.1.0\ninfo: {title: t, version: '1'}\npaths: {}\n",
		"no paths":            "openapi: 3.1.0\ninfo: {title: t, version: '1'}\nwebhooks: {}\n",
	} {
		if _, err := ParseContract(t.Context(), []byte(data)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseContractRejects(t *testing.T) {
	replace := func(old, replacement string) string {
		if !strings.Contains(contractFixture, old) {
			t.Fatalf("fixture has no %q", old)
		}
		return strings.Replace(contractFixture, old, replacement, 1)
	}
	var bomb strings.Builder
	bomb.WriteString("openapi: 3.0.3\nx-0: &a0 [0, 1, 2, 3, 4, 5, 6, 7, 8, 9]\n")
	for i := range 9 {
		fmt.Fprintf(&bomb, "x-%d: &a%d [%s]\n", i+1, i+1, strings.TrimSuffix(strings.Repeat(fmt.Sprintf("*a%d, ", i), 10), ", "))
	}
	for _, tc := range []struct{ name, data, rule string }{
		{"empty", "", RuleInvalidContract},
		{"syntax", "openapi: [", RuleInvalidContract},
		{"list", "[1, 2]\n", RuleInvalidContract},
		{"missing info", "openapi: 3.0.3\npaths: {}\n", RuleInvalidContract},
		{"missing local reference", replace("responses/Items", "responses/Absent"), RuleInvalidContract},
		{"second document", contractFixture + "---\n" + contractFixture, RuleInvalidContract},
		{"duplicate YAML key", contractFixture + "openapi: 3.1.0\n", RuleInvalidContract},
		{"duplicate nested key", replace("operationId: getItem", "operationId: getItem\n      operationId: other"), RuleInvalidContract},
		{"duplicate JSON key", strings.Replace(contractJSON, `"operationId":"listItems"`, `"operationId":"a","operationId":"b"`, 1), RuleInvalidContract},
		{"UTF-16", "\xff\xfeo\x00", RuleInvalidContract},
		{"control U+0085", replace("Stock", "St\u0085ck"), RuleInvalidContract},
		{"alias bomb", bomb.String(), RuleInvalidContract},
		{"path items", strings.Replace(contractFixture, "3.0.3", "3.1.0", 1) + "  pathItems: {A: {}}\n", RuleInvalidContract},
		{"duplicate operation", replace("operationId: getItem", "operationId: listItems"), RuleAmbiguousOperation},
		{"conflicting paths", replace("components:", "  /items/{key}:\n    parameters:\n      - {name: key, in: path, required: true, schema: {type: string}}\n    get:\n      operationId: other\n      responses: {\"200\": {description: Same path}}\ncomponents:"), RuleAmbiguousOperation},
		{"no version", replace("openapi: 3.0.3\n", ""), RuleUnsupportedVersion},
		{"version 2", replace("openapi: 3.0.3", `swagger: "2.0"`), RuleUnsupportedVersion},
		{"version 3.0.9", replace("3.0.3", "3.0.9"), RuleUnsupportedVersion},
		{"version 3.2", replace("3.0.3", "3.2.0"), RuleUnsupportedVersion},
		{"version 4", replace("3.0.3", "4.0.0"), RuleUnsupportedVersion},
		{"version suffix", replace("3.0.3", "3.1.0-rc1"), RuleUnsupportedVersion},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := ParseContract(t.Context(), []byte(tc.data))
			if c != nil || err == nil || err.Error() != tc.rule {
				t.Fatalf("ParseContract() = %+v, %v, want %s", c, err, tc.rule)
			}
		})
	}
}

func TestParseContractRefusesExternalReferences(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte("description: Remote\n"))
	}))
	defer server.Close()
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("other.yaml", []byte("description: Local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{server.URL + "/items.yaml", "other.yaml", "./other.yaml#/a", "file://" + filepath.ToSlash(dir) + "/other.yaml", "/etc/passwd"} {
		for name, data := range map[string]string{
			"response":  strings.Replace(contractFixture, "#/components/responses/Items", ref, 1),
			"path item": strings.Replace(contractFixture, "components:", "  /other: {$ref: '"+ref+"'}\ncomponents:", 1),
			"unused":    contractFixture + "  schemas:\n    Unused: {$ref: '" + ref + "'}\n",
		} {
			c, err := ParseContract(t.Context(), []byte(data))
			if c != nil || err == nil || err.Error() != RuleExternalReference {
				t.Errorf("%s %s: %+v, %v", name, ref, c, err)
			}
		}
	}
	if n := requests.Load(); n != 0 {
		t.Fatalf("the reader made %d requests", n)
	}
}

func TestParseContractLimit(t *testing.T) {
	for _, extra := range []int{0, 1} {
		data := contractFixture + strings.Repeat("\n", ContractLimit-len(contractFixture)+extra)
		c, err := ParseContract(t.Context(), []byte(data))
		if extra == 0 && err != nil || extra == 1 && (c != nil || err == nil || err.Error() != RuleResourceLimit) {
			t.Fatalf("limit +%d: %+v, %v", extra, c, err)
		}
	}
}

// The version check compares each top-level key with all others, so the
// context must also stop the work before the library starts.
func TestParseContractStopsVersionCheck(t *testing.T) {
	var data strings.Builder
	data.WriteString(contractFixture)
	for i := range 40000 {
		fmt.Fprintf(&data, "x-k%d: 1\n", i)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	c, err := ParseContract(ctx, []byte(data.String()))
	if c != nil || err == nil || err.Error() != RuleResourceLimit {
		t.Fatalf("ParseContract() = %+v, %v, want %s", c, err, RuleResourceLimit)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("the reader stopped after %v", elapsed)
	}
}

// Each level doubles the work of the library, so only the context can stop it.
func TestParseContractStops(t *testing.T) {
	var data strings.Builder
	data.WriteString("openapi: 3.1.0\ninfo: {title: t, version: '1'}\npaths: {}\ncomponents: {schemas: {A: {$ref: '#/x-s/S0'}}}\nx-s:\n")
	const levels = 17
	for i := range levels {
		fmt.Fprintf(&data, "  S%d: {properties: {a: {$ref: '#/x-s/S%d'}, b: {$ref: '#/x-s/S%d'}}}\n", i, i+1, i+1)
	}
	fmt.Fprintf(&data, "  S%d: {type: string}\n", levels)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	c, err := ParseContract(ctx, []byte(data.String()))
	if c != nil || err == nil || err.Error() != RuleResourceLimit {
		t.Fatalf("ParseContract() = %+v, %v, want %s", c, err, RuleResourceLimit)
	}
}
