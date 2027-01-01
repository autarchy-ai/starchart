package code

import (
	"context"

	"github.com/autarchy-ai/starchart/internal/model"
)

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

// Operation is the decision for one mapped client method use in consumer
// source. It is not evidence of runtime requests or traffic.
type Operation struct {
	Consumer         string     `json:"consumer"`
	Provider         string     `json:"provider"`
	ConsumerRevision string     `json:"consumerRevision"`
	ProviderRevision string     `json:"providerRevision"`
	Interface        string     `json:"interface"`
	Contract         string     `json:"contract"`
	ContractRevision string     `json:"contractRevision"`
	Operation        string     `json:"operation"`
	Site             model.Site `json:"site"`
	Decision         string     `json:"decision"`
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

// compareOperations makes one decision for each required operation and each
// observed operation in a version 2 report. A nil contract is an invalid input
// that already has a gap.
func (c *systemChecker) compareOperations(ctx context.Context, contracts map[string]*model.Contract) {
	interfaces := map[string]model.Interface{}
	byService := map[string]model.Interface{}
	for _, in := range c.policy.Interfaces {
		if len(in.Operations) == 0 {
			continue
		}
		interfaces[in.Owner+"/"+in.ID] = in
		byService[in.Service] = in
		if _, ok := contracts[in.Service]; !ok {
			addResult(c, "gap", &c.result.Gaps, contractGap("missing-contract", in.Owner, in.Service))
		}
	}
	declared := map[model.Grant]map[string]bool{}
	for _, link := range c.policy.Services {
		in := interfaces[link.Provider+"/"+link.Interface]
		if len(link.Operations) > 0 {
			declared[link.Grant] = operationSet(link.Operations)
		}
		contract := contracts[in.Service]
		if contract == nil || c.blocked[link.Consumer] || c.blocked[link.Provider] {
			continue
		}
		public := operationSet(in.Operations)
		for _, operation := range link.Operations {
			c.requireOperation(link.Grant, in, contract, operation, public[operation])
		}
	}
	c.compareObservedOperations(ctx, interfaces, byService, declared, contracts)
}

func operationSet(names []string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}

func (c *systemChecker) operationRule(g model.Grant, in model.Interface, contract *model.Contract, operation string, public bool) (rule, message, fix string) {
	name := g.Provider + "/" + g.Interface
	switch {
	case !contract.Operations[operation]:
		return "missing-operation", "The contract does not have this operation.", "Require an operation of " + in.Service + ", or restore " + operation + " in " + g.Provider + "."
	case !public:
		return "private-operation", "The provider does not expose this operation.", "Require a public operation of " + name + ", or expose " + operation + " after the architecture review."
	case !c.grants[g]:
		return ruleMissingPermission, "The consumer has no permission for this interface.", "Add permission for " + g.Consumer + " to use " + name + " after the architecture review."
	default:
		return "", "", ""
	}
}

func (c *systemChecker) requireOperation(g model.Grant, in model.Interface, contract *model.Contract, operation string, public bool) {
	requirement := Requirement{Consumer: g.Consumer, Provider: g.Provider, ConsumerRevision: c.reports[g.Consumer].Revision, ProviderRevision: c.reports[g.Provider].Revision, Interface: g.Interface, Contract: in.Service, ContractRevision: contract.Revision, Operation: operation, Decision: decisionAllow}
	rule, message, fix := c.operationRule(g, in, contract, operation, public)
	if rule != "" {
		requirement.Decision = decisionDeny
		addResult(c, "finding", &c.result.Findings, Denial{Requirement: &requirement, Rule: rule, Message: message, Fix: fix})
	}
	addResult(c, "requirement", &c.result.Requirements, requirement)
}

func (c *systemChecker) compareObservedOperations(ctx context.Context, interfaces, byService map[string]model.Interface, declared map[model.Grant]map[string]bool, contracts map[string]*model.Contract) {
	for _, u := range c.policy.Units {
		if c.blocked[u.ID] {
			continue
		}
		r := c.reports[u.ID]
		if r.Version != "2" {
			continue
		}
		c.checkObservedReport(ctx, r, interfaces, byService, declared, contracts)
		if c.result.entries() > model.ResultLimit {
			return
		}
	}
}

func (c *systemChecker) checkObservedReport(ctx context.Context, r model.ImportReport, interfaces, byService map[string]model.Interface, declared map[model.Grant]map[string]bool, contracts map[string]*model.Contract) {
	examined := map[string]bool{}
	for _, svc := range r.Services {
		examined[svc] = true
		if in, ok := byService[svc]; !ok || in.Owner == r.Unit {
			addResult(c, "gap", &c.result.Gaps, observedGap("unknown-service", r.Unit, "", "", nil))
		}
	}
	for _, link := range c.policy.Services {
		if link.Consumer != r.Unit || len(link.Operations) == 0 {
			continue
		}
		in := interfaces[link.Provider+"/"+link.Interface]
		if !examined[in.Service] {
			addResult(c, "gap", &c.result.Gaps, observedGap("unmapped-service", r.Unit, in.Owner, in.Service, nil))
		}
	}
	for _, op := range r.Operations {
		if ctx.Err() != nil {
			c.addGap("input-error", "")
			return
		}
		c.observeOperation(r, op, byService, declared, contracts)
		if c.result.entries() > model.ResultLimit {
			return
		}
	}
}

func (c *systemChecker) observeOperation(r model.ImportReport, op model.OperationEvidence, byService map[string]model.Interface, declared map[model.Grant]map[string]bool, contracts map[string]*model.Contract) {
	in, ok := byService[op.Service]
	if !ok || in.Owner == r.Unit {
		return
	}
	if op.Operation == "" {
		site := op.Site
		addResult(c, "gap", &c.result.Gaps, observedGap("unresolved-operation", r.Unit, in.Owner, in.Service, &site))
		return
	}
	contract := contracts[in.Service]
	if contract == nil || c.blocked[in.Owner] {
		return
	}
	g := model.Grant{Consumer: r.Unit, Provider: in.Owner, Interface: in.ID}
	public := operationSet(in.Operations)[op.Operation]
	rule, message, fix := c.operationRule(g, in, contract, op.Operation, public)
	if rule == "" && !declared[g][op.Operation] {
		rule = "undeclared-operation"
		message = "The consumer does not declare this operation."
		fix = "Remove the use, or add " + op.Operation + " to the service link after the architecture review."
	}
	observed := Operation{Consumer: g.Consumer, Provider: g.Provider, ConsumerRevision: r.Revision, ProviderRevision: c.reports[g.Provider].Revision, Interface: g.Interface, Contract: in.Service, ContractRevision: contract.Revision, Operation: op.Operation, Site: op.Site, Decision: decisionAllow}
	if rule != "" {
		observed.Decision = decisionDeny
		addResult(c, "finding", &c.result.Findings, Denial{Operation: &observed, Rule: rule, Message: message, Fix: fix})
	}
	addResult(c, "operation", &c.result.Operations, observed)
}

func observedGap(rule, unit, provider, contract string, site *model.Site) Gap {
	g := systemGap(rule, unit)
	g.Provider, g.Contract, g.Site = provider, contract, site
	switch rule {
	case "unresolved-operation":
		g.Fix = "Call a mapped method on a receiver with the client type."
	case "unmapped-service":
		g.Fix = "Add " + contract + " to the client map."
	case "unknown-service":
		g.Fix = "Correct the client map or the system model."
	}
	return g
}
