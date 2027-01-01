package code

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/autarchy-ai/starchart/internal/model"
)

const stockContract = "contracts/stock/v1"

// operationInputs adds one required operation to the inputs of the import checks.
func operationInputs() (*model.System, []model.ImportReport, map[string]string, []model.Binding, map[string]*model.Contract) {
	s, r, e, b := systemInputs()
	s.Version = "2"
	s.Interfaces[1].Operations = []string{"getItem", "listItems"}
	s.Services[0].Operations = []string{"getItem"}
	s.Permissions = append(s.Permissions, model.Grant{Consumer: "shop", Provider: "stock", Interface: "http"})
	contract := &model.Contract{Revision: "sha256:" + strings.Repeat("d", 64), Operations: map[string]bool{"getItem": true, "listItems": true, "purge": true}}
	return s, r, e, b, map[string]*model.Contract{stockContract: contract}
}

func TestCheckSystemOperations(t *testing.T) {
	const reviewed = " after the architecture review."
	for _, tc := range []struct {
		name, operation, rule, fix string
		change                     func(*model.System, map[string]*model.Contract)
	}{
		{"allowed", "getItem", "", "", func(*model.System, map[string]*model.Contract) {}},
		{"removed", "getItem", "missing-operation", "Require an operation of contracts/stock/v1, or restore getItem in stock.", func(_ *model.System, c map[string]*model.Contract) {
			delete(c[stockContract].Operations, "getItem")
		}},
		{"private", "purge", "private-operation", "Require a public operation of stock/http, or expose purge" + reviewed, func(s *model.System, _ map[string]*model.Contract) {
			s.Services[0].Operations = []string{"purge"}
		}},
		{"no permission", "getItem", "missing-permission", "Add permission for shop to use stock/http" + reviewed, func(s *model.System, _ map[string]*model.Contract) {
			s.Permissions = s.Permissions[:1]
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r, e, b, contracts := operationInputs()
			tc.change(s, contracts)
			got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
			want := Requirement{Consumer: "shop", Provider: "stock", ConsumerRevision: e["shop"], ProviderRevision: e["stock"], Interface: "http", Contract: stockContract, ContractRevision: contracts[stockContract].Revision, Operation: tc.operation, Decision: "allow"}
			if tc.rule != "" {
				want.Decision = "deny"
			}
			if diff := cmp.Diff([]Requirement{want}, got.Requirements); diff != "" || got.Version != "2" || len(got.Gaps) != 0 {
				t.Fatalf("result: %+v\n%s", got, diff)
			}
			// The requirement is not an observation, and the import decision does not change.
			if len(got.Imports) != 1 || got.Imports[0].Decision != "allow" || len(got.Services) != 1 {
				t.Fatalf("evidence is mixed: %+v", got)
			}
			assertOperationDenial(t, got, want, tc.rule, tc.fix)
		})
	}
}

func assertOperationDenial(t *testing.T, got SystemResult, want Requirement, rule, fix string) {
	t.Helper()
	if rule == "" {
		if !got.OK() {
			t.Fatalf("denied: %+v", got.Findings)
		}
		return
	}
	if len(got.Findings) != 1 {
		t.Fatalf("denials: %+v", got.Findings)
	}
	f := got.Findings[0]
	if f.Rule != rule || f.Fix != fix || f.Message == "" || f.Requirement == nil || *f.Requirement != want {
		t.Fatalf("denial: %+v", f)
	}
	data, err := json.Marshal(f)
	if err != nil || strings.Contains(string(data), "observation") {
		t.Fatalf("a requirement has no observation: %s %v", data, err)
	}
}

func TestContractGapKeepsImportDecisions(t *testing.T) {
	for name, rule := range map[string]string{"missing": "missing-contract", "invalid": model.RuleInvalidContract} {
		t.Run(name, func(t *testing.T) {
			s, r, e, b, contracts := operationInputs()
			input := NewSystemResult()
			delete(contracts, stockContract)
			if name == "invalid" {
				contracts[stockContract] = nil
				input.AddContractGap(rule, "stock", stockContract)
			}
			got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts, input.Gaps...)
			if got.OK() || len(got.Gaps) != 1 || got.Gaps[0].Rule != rule || got.Gaps[0].Provider != "stock" || got.Gaps[0].Contract != stockContract || got.Gaps[0].Unit != "" {
				t.Fatalf("gaps: %+v", got.Gaps)
			}
			if len(got.Requirements) != 0 || len(got.Imports) != 1 || got.Imports[0].Decision != "allow" {
				t.Fatalf("decisions: %+v", got)
			}
		})
	}
}

func TestOperationsNeedUnitEvidence(t *testing.T) {
	for _, unit := range []string{"shop", "stock"} {
		s, r, e, b, contracts := operationInputs()
		delete(e, unit)
		if got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts); got.OK() || len(got.Requirements) != 0 || len(got.Findings) != 0 {
			t.Fatalf("decision without evidence of %s: %+v", unit, got)
		}
	}
}

func TestOpaqueLinkHasNoDecision(t *testing.T) {
	s, r, e, b, contracts := operationInputs()
	s.Services[0].Operations = nil
	s.Permissions = s.Permissions[:1]
	got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
	data, err := json.Marshal(got)
	if err != nil || !got.OK() || len(got.Services) != 1 || !strings.Contains(string(data), `"requirements":[]`) {
		t.Fatalf("opaque link: %s %v", data, err)
	}
}

func TestServicePermissionGivesNoImport(t *testing.T) {
	s, r, e, b, contracts := operationInputs()
	s.Permissions = s.Permissions[1:]
	got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
	if len(got.Findings) != 1 || got.Findings[0].Rule != "missing-permission" || got.Findings[0].Observation.Interface != "read" {
		t.Fatalf("findings: %+v", got.Findings)
	}
}

func TestSystemVersion1Unchanged(t *testing.T) {
	s, r, e, b := systemInputs()
	got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, nil)
	got.Normalize()
	data, err := json.Marshal(got)
	if err != nil || got.Version != "1" || strings.Contains(string(data), "requirement") || strings.Contains(string(data), "contract\"") {
		t.Fatalf("version 1 result: %s %v", data, err)
	}
}

func TestOperationLimits(t *testing.T) {
	for _, n := range []int{model.ResultLimit - 4, model.ResultLimit - 3, 5 * model.ResultLimit} {
		s, r, e, b, contracts := operationInputs()
		s.Services[0].Operations = nil
		for i := range n {
			id := fmt.Sprintf("op%05d", i)
			s.Services[0].Operations = append(s.Services[0].Operations, id)
			contracts[stockContract].Operations[id] = true
		}
		s.Interfaces[1].Operations = s.Services[0].Operations
		got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
		// The other four entries are two reports, one import and one service.
		if complete := n <= model.ResultLimit-4; got.OK() != complete || complete && len(got.Requirements) != n {
			t.Fatalf("%d operations: %d requirements, gaps %+v", n, len(got.Requirements), got.Gaps)
		}
		if total := len(got.Reports) + len(got.Imports) + len(got.Services) + len(got.Requirements) + len(got.Findings) + len(got.Gaps); total > model.ResultLimit {
			t.Fatalf("%d entries", total)
		}
	}
}

func observedInputs(ops ...model.OperationEvidence) (*model.System, []model.ImportReport, map[string]string, []model.Binding, map[string]*model.Contract) {
	s, r, e, b, contracts := operationInputs()
	r[0].Version = "2"
	r[0].Services = []string{stockContract}
	r[0].Operations = ops
	if r[0].Operations == nil {
		r[0].Operations = []model.OperationEvidence{}
	}
	return s, r, e, b, contracts
}

func TestObservedOperations(t *testing.T) {
	const reviewed = " after the architecture review."
	site := model.Site{Path: "shop/app.py", Line: 14, Column: 12}
	for _, tc := range []struct {
		name, op, rule, fix string
		change              func(*model.System, map[string]*model.Contract)
	}{
		{"allowed", "getItem", "", "", func(*model.System, map[string]*model.Contract) {}},
		{"missing", "getItem", "missing-operation", "Require an operation of contracts/stock/v1, or restore getItem in stock.", func(_ *model.System, c map[string]*model.Contract) {
			delete(c[stockContract].Operations, "getItem")
		}},
		{"private", "purge", "private-operation", "Require a public operation of stock/http, or expose purge" + reviewed, func(*model.System, map[string]*model.Contract) {}},
		{"no permission", "getItem", "missing-permission", "Add permission for shop to use stock/http" + reviewed, func(s *model.System, _ map[string]*model.Contract) {
			s.Permissions = s.Permissions[:1]
		}},
		{"undeclared", "listItems", "undeclared-operation", "Remove the use, or add listItems to the service link" + reviewed, func(*model.System, map[string]*model.Contract) {}},
		{"opaque link", "getItem", "undeclared-operation", "Remove the use, or add getItem to the service link" + reviewed, func(s *model.System, _ map[string]*model.Contract) {
			s.Services[0].Operations = nil
		}},
		{"no service link", "getItem", "undeclared-operation", "Remove the use, or add getItem to the service link" + reviewed, func(s *model.System, _ map[string]*model.Contract) {
			s.Services = nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r, e, b, contracts := observedInputs(model.OperationEvidence{Service: stockContract, Operation: tc.op, Site: site})
			tc.change(s, contracts)
			got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
			want := Operation{Consumer: "shop", Provider: "stock", ConsumerRevision: e["shop"], ProviderRevision: e["stock"], Interface: "http", Contract: stockContract, ContractRevision: contracts[stockContract].Revision, Operation: tc.op, Site: site, Decision: "allow"}
			if tc.rule != "" {
				want.Decision = "deny"
			}
			if diff := cmp.Diff([]Operation{want}, got.Operations); diff != "" || len(got.Gaps) != 0 {
				t.Fatalf("result: %+v\n%s", got, diff)
			}
			assertObservedDenial(t, got, want, tc.rule, tc.fix)
		})
	}
}

func assertObservedDenial(t *testing.T, got SystemResult, want Operation, rule, fix string) {
	t.Helper()
	if rule == "" {
		if !got.OK() {
			t.Fatalf("unexpected findings: %+v", got.Findings)
		}
		return
	}
	var found *Denial
	for i := range got.Findings {
		if got.Findings[i].Operation != nil {
			found = &got.Findings[i]
		}
	}
	if found == nil || found.Rule != rule || found.Fix != fix || *found.Operation != want {
		t.Fatalf("denials: %+v", got.Findings)
	}
	data, err := json.Marshal(found)
	if err != nil || strings.Contains(string(data), "observation") || strings.Contains(string(data), "requirement") {
		t.Fatalf("operation denial leaked other fields: %s %v", data, err)
	}
}

func TestObservedOperationGaps(t *testing.T) {
	t.Run("unresolved even if provider blocked", testUnresolvedOperationGap)
	t.Run("unmapped service", testUnmappedServiceGap)
	t.Run("unknown service and same unit service", testUnknownServiceGap)
	t.Run("v2 report with v1 model", testV2ReportWithV1Model)
}

func testUnresolvedOperationGap(t *testing.T) {
	site := model.Site{Path: "shop/app.py", Line: 20, Column: 5}
	s, r, e, b, contracts := observedInputs(model.OperationEvidence{Service: stockContract, Site: site})
	delete(e, "stock")
	got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
	var found *Gap
	for i := range got.Gaps {
		if got.Gaps[i].Rule == "unresolved-operation" {
			found = &got.Gaps[i]
		}
	}
	if found == nil || found.Unit != "shop" || found.Provider != "stock" || found.Contract != stockContract || found.Site == nil || *found.Site != site || found.Fix == "" {
		t.Fatalf("gaps: %+v", got.Gaps)
	}
}

func testUnmappedServiceGap(t *testing.T) {
	s, r, e, b, contracts := observedInputs()
	r[0].Services = []string{}
	got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
	if got.OK() || len(got.Gaps) != 1 || got.Gaps[0].Rule != "unmapped-service" || got.Gaps[0].Unit != "shop" || got.Gaps[0].Provider != "stock" || got.Gaps[0].Contract != stockContract {
		t.Fatalf("gaps: %+v", got.Gaps)
	}
}

func testUnknownServiceGap(t *testing.T) {
	for _, svc := range []string{"contracts/other/v1", "contracts/shop/v1"} {
		s, r, e, b, contracts := observedInputs()
		if svc == "contracts/shop/v1" {
			s.Interfaces = append(s.Interfaces, model.Interface{Owner: "shop", ID: "self", Service: svc, Operations: []string{"ping"}})
			contracts[svc] = &model.Contract{Revision: "sha256:" + strings.Repeat("e", 64), Operations: map[string]bool{"ping": true}}
		}
		r[0].Services = append(r[0].Services, svc)
		got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
		if got.OK() || len(got.Gaps) != 1 || got.Gaps[0].Rule != "unknown-service" || got.Gaps[0].Unit != "shop" || got.Gaps[0].Contract != "" || got.Gaps[0].Provider != "" {
			t.Fatalf("%s gaps: %+v", svc, got.Gaps)
		}
	}
}

func testV2ReportWithV1Model(t *testing.T) {
	s, r, e, b := systemInputs()
	r[0].Version = "2"
	r[0].Services = []string{stockContract}
	r[0].Operations = []model.OperationEvidence{}
	got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, nil)
	if got.OK() || len(got.Gaps) != 1 || got.Gaps[0].Rule != "unknown-service" || got.Gaps[0].Unit != "shop" {
		t.Fatalf("gaps: %+v", got.Gaps)
	}
}

func TestUnusedServiceHasNoFinding(t *testing.T) {
	s, r, e, b, contracts := observedInputs()
	got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
	data, err := json.Marshal(got)
	if err != nil || !got.OK() || !strings.Contains(string(data), `"operations":[]`) {
		t.Fatalf("unused service: %s %v", data, err)
	}
}

func TestObservedOperationsNeedUnitEvidence(t *testing.T) {
	site := model.Site{Path: "shop/app.py", Line: 14, Column: 12}
	for _, unit := range []string{"shop", "stock"} {
		s, r, e, b, contracts := observedInputs(model.OperationEvidence{Service: stockContract, Operation: "getItem", Site: site})
		delete(e, unit)
		got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
		if got.OK() || len(got.Operations) != 0 || len(got.Findings) != 0 {
			t.Fatalf("decision without evidence of %s: %+v", unit, got)
		}
	}
	s, r, e, b, contracts := observedInputs(model.OperationEvidence{Service: stockContract, Operation: "getItem", Site: site})
	delete(contracts, stockContract)
	got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
	if got.OK() || len(got.Operations) != 0 || len(got.Findings) != 0 {
		t.Fatalf("decision without contract: %+v", got)
	}
}

func TestObservedOperationLimits(t *testing.T) {
	// Test ResultLimit: 2 reports + 1 import + 1 service + 1 requirement = 5 existing entries.
	for _, n := range []int{model.ResultLimit - 5, model.ResultLimit - 4} {
		var ops []model.OperationEvidence
		for i := range n {
			ops = append(ops, model.OperationEvidence{Service: stockContract, Operation: "getItem", Site: model.Site{Path: "shop/app.py", Line: i + 1, Column: 1}})
		}
		s, r, e, b, contracts := observedInputs(ops...)
		got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
		if complete := n <= model.ResultLimit-5; got.OK() != complete || complete && len(got.Operations) != n {
			t.Fatalf("%d observed operations: %d operations, gaps %+v", n, len(got.Operations), got.Gaps)
		}
		if got.entries() > model.ResultLimit {
			t.Fatalf("%d entries", got.entries())
		}
	}
	// Test ImportLimit (100000 combined imports + operations).
	s, r, e, b, contracts := observedInputs()
	r[0].Operations = make([]model.OperationEvidence, model.ImportLimit)
	got := CheckSystem(t.Context(), s, r, Expected{Revisions: e}, b, contracts)
	if got.OK() || len(got.Gaps) != 1 || got.Gaps[0].Rule != model.RuleResourceLimit {
		t.Fatalf("import limit: %+v", got.Gaps)
	}
}
