package code

import "github.com/autarchy-ai/starchart/internal/model"

// Requirement is the decision for one operation that a consumer declares. It
// is not evidence of source use or traffic.
type Requirement struct {
	Consumer         string `json:"consumer"`
	Provider         string `json:"provider"`
	ConsumerRevision string `json:"consumerRevision"`
	ProviderRevision string `json:"providerRevision"`
	Interface        string `json:"interface"`
	Contract         string `json:"contract"`
	ContractRevision string `json:"contractRevision"`
	Operation        string `json:"operation"`
	Decision         string `json:"decision"`
}

// AddContractGap adds a fixed diagnostic for a contract. It names no unit,
// because a gap with a unit blocks all decisions of that unit.
func (r *SystemResult) AddContractGap(rule, provider, contract string) {
	r.Gaps = append(r.Gaps, contractGap(rule, provider, contract))
}

func contractGap(rule, provider, contract string) Gap {
	g := systemGap(rule, "")
	g.Provider, g.Contract = provider, contract
	switch rule {
	case "missing-contract":
		g.Fix = "Supply -contract " + contract + "=FILE."
	case "unknown-contract":
		g.Fix = "Name the service reference of an interface with operations."
	case model.RuleUnsupportedVersion:
		g.Fix = "Supply an OpenAPI 3.0 or 3.1 document."
	case model.RuleExternalReference:
		g.Fix = "Bundle the contract into one file."
	case model.RuleAmbiguousOperation:
		g.Fix = "Give each operation a different operationId and each path a different template."
	case model.RuleInvalidContract:
		g.Fix = "Correct the OpenAPI document and its local references."
	}
	return g
}

// declareOperations selects the result version of the model. It returns the
// number of result entries that the service links can give.
func (c *systemChecker) declareOperations() int {
	declared := len(c.policy.Services)
	if c.policy.Version != "2" {
		return declared
	}
	c.result.Version = c.policy.Version
	c.result.Requirements = []Requirement{}
	for _, link := range c.policy.Services {
		declared += len(link.Operations)
	}
	return declared
}

// compareOperations makes one decision for each required operation. A nil
// contract is an invalid input that already has a gap.
func (c *systemChecker) compareOperations(contracts map[string]*model.Contract) {
	interfaces := map[string]model.Interface{}
	for _, in := range c.policy.Interfaces {
		if len(in.Operations) == 0 {
			continue
		}
		interfaces[in.Owner+"/"+in.ID] = in
		if _, ok := contracts[in.Service]; !ok {
			addResult(c, "gap", &c.result.Gaps, contractGap("missing-contract", in.Owner, in.Service))
		}
	}
	for _, link := range c.policy.Services {
		in := interfaces[link.Provider+"/"+link.Interface]
		contract := contracts[in.Service]
		if contract == nil || c.blocked[link.Consumer] || c.blocked[link.Provider] {
			continue
		}
		public := map[string]bool{}
		for _, operation := range in.Operations {
			public[operation] = true
		}
		for _, operation := range link.Operations {
			c.requireOperation(link.Grant, in, contract, operation, public[operation])
		}
	}
}

func (c *systemChecker) requireOperation(g model.Grant, in model.Interface, contract *model.Contract, operation string, public bool) {
	requirement := Requirement{Consumer: g.Consumer, Provider: g.Provider, ConsumerRevision: c.reports[g.Consumer].Revision, ProviderRevision: c.reports[g.Provider].Revision, Interface: g.Interface, Contract: in.Service, ContractRevision: contract.Revision, Operation: operation, Decision: "allow"}
	denial := Denial{}
	name := g.Provider + "/" + g.Interface
	switch {
	case !contract.Operations[operation]:
		denial = Denial{Rule: "missing-operation", Message: "The contract does not have this operation.", Fix: "Require an operation of " + in.Service + ", or restore " + operation + " in " + g.Provider + "."}
	case !public:
		denial = Denial{Rule: "private-operation", Message: "The provider does not expose this operation.", Fix: "Require a public operation of " + name + ", or expose " + operation + " after the architecture review."}
	case !c.grants[g]:
		denial = Denial{Rule: ruleMissingPermission, Message: "The consumer has no permission for this interface.", Fix: "Add permission for " + g.Consumer + " to use " + name + " after the architecture review."}
	}
	if denial.Rule != "" {
		requirement.Decision = "deny"
		denial.Requirement = &requirement
		addResult(c, "finding", &c.result.Findings, denial)
	}
	addResult(c, "requirement", &c.result.Requirements, requirement)
}
