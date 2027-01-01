package main

import (
	"encoding/json/v2"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/autarchy-ai/starchart/internal/code"
	"github.com/autarchy-ai/starchart/internal/model"
)

const (
	stockReference = "contracts/stock/v1"
	stockOpenAPI   = `openapi: 3.0.3
info: {title: Stock, version: "1"}
paths:
  /items/{id}:
    parameters:
      - {name: id, in: path, required: true, schema: {type: string}}
    get:
      operationId: getItem
      responses: {"200": {description: One item}}
`
)

// contractDir changes the system fixture to version 2 with one required operation.
func contractDir(t *testing.T) string {
	t.Helper()
	dir := systemDir(t)
	data, err := os.ReadFile(dir + "/system.yaml") // #nosec G304 -- dir is supplied by t.TempDir.
	if err != nil {
		t.Fatal(err)
	}
	policy, err := model.ParseSystem(data)
	if err != nil {
		t.Fatal(err)
	}
	policy.Version = "2"
	policy.Interfaces[1].Operations = []string{"getItem"}
	policy.Services[0].Operations = []string{"getItem"}
	policy.Permissions = append(policy.Permissions, policy.Services[0].Grant)
	data, err = json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir+"/system.yaml", string(data))
	writeFile(t, dir+"/openapi.yaml", stockOpenAPI)
	return dir
}

func invokeContract(t *testing.T, dir string, contracts ...string) (int, code.SystemResult, string) {
	t.Helper()
	args := append(systemArgs(), "-format", "json")
	for _, contract := range contracts {
		args = append(args, "-contract", contract)
	}
	status, out, stderr := invokeSystem(t, args, dir)
	var result code.SystemResult
	if err := json.Unmarshal([]byte(out), &result); err != nil || stderr != "" {
		t.Fatalf("result: %v %s %s", err, out, stderr)
	}
	return status, result, out
}

// contractInputDir adds unsafe and invalid files to the version 2 fixture.
func contractInputDir(t *testing.T) string {
	t.Helper()
	dir := contractDir(t)
	if err := os.Symlink("openapi.yaml", dir+"/link.yaml"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir+"/folder", 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir+"/second.yaml", stockOpenAPI)
	writeFile(t, dir+"/old.yaml", strings.Replace(stockOpenAPI, "openapi: 3.0.3", `swagger: "2.0"`, 1))
	writeFile(t, dir+"/large.yaml", strings.Repeat("\n", model.ContractLimit+1))
	return dir
}

func TestSystemContractInputs(t *testing.T) {
	const valid = stockReference + "=openapi.yaml"
	dir := contractInputDir(t)
	status, result, _ := invokeContract(t, dir, valid)
	if status != 0 || len(result.Requirements) != 1 || result.Requirements[0].Decision != "allow" {
		t.Fatalf("valid contract: %d %+v", status, result)
	}
	for _, tc := range []struct {
		name, rule, contract string
		args                 []string
	}{
		{"missing input", "missing-contract", stockReference, nil},
		{"no separator", "input-error", "", []string{valid, "SECRET"}},
		{"unknown reference", "unknown-contract", "", []string{valid, "SECRET=second.yaml"}},
		{"control codes", "unknown-contract", "", []string{valid, "\x1b[31mSECRET=second.yaml"}},
		{"repeated reference", "duplicate-input", stockReference, []string{valid, stockReference + "=second.yaml"}},
		{"file of a report", "duplicate-input", stockReference, []string{stockReference + "=consumer.json"}},
		{"file of the model", "duplicate-input", stockReference, []string{stockReference + "=system.yaml"}},
		{"symbolic link", "input-error", stockReference, []string{stockReference + "=link.yaml"}},
		{"parent path", "input-error", stockReference, []string{stockReference + "=../SECRET"}},
		{"absolute path", "input-error", stockReference, []string{stockReference + "=/etc/SECRET"}},
		{"directory", "input-error", stockReference, []string{stockReference + "=folder"}},
		{"missing file", "input-error", stockReference, []string{stockReference + "=SECRET.yaml"}},
		{"version", "unsupported-version", stockReference, []string{stockReference + "=old.yaml"}},
		{"size", "resource-limit", stockReference, []string{stockReference + "=large.yaml"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, result, out := invokeContract(t, dir, tc.args...)
			if status != 1 || len(result.Gaps) != 1 || result.Gaps[0].Rule != tc.rule || result.Gaps[0].Contract != tc.contract || result.Gaps[0].Fix == "" {
				t.Fatalf("gaps: %d %s", status, out)
			}
			if len(result.Imports) != 1 || strings.Contains(out, "SECRET") {
				t.Fatalf("import decision lost or raw input shown: %s", out)
			}
			if tc.contract != "" && len(result.Requirements) != 0 {
				t.Fatalf("decision without a valid contract: %s", out)
			}
		})
	}
}

func TestSystemContractWithVersion1(t *testing.T) {
	dir := systemDir(t)
	writeFile(t, dir+"/openapi.yaml", stockOpenAPI)
	status, result, out := invokeContract(t, dir, stockReference+"=openapi.yaml")
	if status != 1 || result.Version != "1" || len(result.Gaps) != 1 || result.Gaps[0].Rule != "unknown-contract" || strings.Contains(out, `"contract"`) {
		t.Fatalf("version 1: %d %s", status, out)
	}
}

func TestSystemContractOutputIsSafe(t *testing.T) {
	dir := contractDir(t)
	hostile := strings.Replace(stockOpenAPI, "title: Stock", `title: "\e[31mSECRET"`, 1) + "    delete:\n      operationId: \"\\e]0;SECRET\"\n      responses: {\"204\": {description: SECRET}}\n"
	writeFile(t, dir+"/openapi.yaml", hostile)
	for _, format := range []string{"text", "json"} {
		status, out, stderr := invokeSystem(t, append(systemArgs(), "-format", format, "-contract", stockReference+"=openapi.yaml"), dir)
		if status != 0 || stderr != "" || strings.Contains(out, "SECRET") || strings.Contains(out, "\x1b") {
			t.Fatalf("%s: %d %q %q", format, status, out, stderr)
		}
	}
}

// All contracts share one time limit, so an expired limit rejects each of them.
func TestSystemContractTime(t *testing.T) {
	dir := contractDir(t)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	policy := &model.System{Interfaces: []model.Interface{{Owner: "stock", ID: "http", Service: stockReference, Operations: []string{"getItem"}}}}
	for limit, rule := range map[time.Duration]string{contractTime: "", time.Nanosecond: model.RuleResourceLimit} {
		result := code.NewSystemResult()
		contracts := systemContracts(t.Context(), limit, []string{stockReference + "=openapi.yaml"}, policy, &systemReader{root: root}, map[string]bool{}, &result)
		if rule == "" && (contracts[stockReference] == nil || !result.OK()) || rule != "" && (contracts[stockReference] != nil || len(result.Gaps) != 1 || result.Gaps[0].Rule != rule) {
			t.Fatalf("limit %v: %+v %+v", limit, contracts, result.Gaps)
		}
	}
}
