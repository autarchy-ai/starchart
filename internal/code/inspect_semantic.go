package code

import "errors"

// Semantic selection errors are safe public diagnostic categories.
var (
	ErrInspectionNoMatch   = errors.New("no matching declaration in the active build")
	ErrInspectionAmbiguous = errors.New("ambiguous declaration")
	ErrInspectionInterface = errors.New("interface selector names no interface")
	ErrInspectionFunction  = errors.New("a call query needs functions or methods, and an interface method cannot be the caller")
)

// InspectionIdentity distinguishes package variants in one build.
type InspectionIdentity struct {
	Path    string  `json:"path"`
	Variant string  `json:"variant"`
	ForTest *string `json:"forTest"`
}

// Selector converts the identity to a comparable map key.
func (id InspectionIdentity) Selector() InspectionSelector {
	return InspectionEndpoint{Path: id.Path, Variant: id.Variant, ForTest: id.ForTest}.Selector()
}

// InspectionSite is a physical identifier position in the selected module.
type InspectionSite struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

// InspectionDeclaration identifies a declaration without rendering its type or body.
type InspectionDeclaration struct {
	Package  InspectionIdentity `json:"package"`
	Kind     string             `json:"kind"`
	Receiver *string            `json:"receiver"`
	Name     string             `json:"name"`
	Site     *InspectionSite    `json:"site"`
}

// InspectionFrom is the enclosing declaration, or the package initializer context.
type InspectionFrom struct {
	Kind     string  `json:"kind"`
	Receiver *string `json:"receiver"`
	Name     *string `json:"name"`
	Line     *int    `json:"line"`
	Column   *int    `json:"column"`
}

// InspectionReference records a typed use, not a predicted runtime target.
type InspectionReference struct {
	Package InspectionIdentity `json:"package"`
	Site    InspectionSite     `json:"site"`
	Use     string             `json:"use"`
	From    InspectionFrom     `json:"from"`
}

// InspectionSymbolResult retains the object and references of one package variant.
type InspectionSymbolResult struct {
	Declaration InspectionDeclaration `json:"declaration"`
	References  []InspectionReference `json:"references"`
}

// SymbolInspection is the version 1 symbol query report.
type SymbolInspection struct {
	Version string                   `json:"version"`
	Query   string                   `json:"query"`
	Scope   InspectionScope          `json:"scope"`
	Gaps    []string                 `json:"gaps"`
	Results []InspectionSymbolResult `json:"results"`
}

// InspectionCall is a use of a function or method, or a call of a function value.
// Callee is nil when the source names no package declaration.
type InspectionCall struct {
	InspectionReference

	Callee *InspectionDeclaration `json:"callee"`
}

// InspectionCallResult has the direct calls of one selected declaration and the
// uses that can hide a call. To and Found are nil without a second selector.
type InspectionCallResult struct {
	Declaration InspectionDeclaration  `json:"declaration"`
	To          *InspectionDeclaration `json:"to"`
	Found       *bool                  `json:"found"`
	Calls       []InspectionCall       `json:"calls"`
	Unresolved  []InspectionCall       `json:"unresolved"`
}

// CallInspection is the version 1 call query report.
type CallInspection struct {
	Version string                 `json:"version"`
	Query   string                 `json:"query"`
	Scope   InspectionScope        `json:"scope"`
	Gaps    []string               `json:"gaps"`
	Results []InspectionCallResult `json:"results"`
}

// ImplementsInspection compares value and pointer satisfaction independently.
type ImplementsInspection struct {
	Version   string                `json:"version"`
	Query     string                `json:"query"`
	Scope     InspectionScope       `json:"scope"`
	Gaps      []string              `json:"gaps"`
	Type      InspectionDeclaration `json:"type"`
	Interface InspectionDeclaration `json:"interface"`
	Value     *bool                 `json:"value"`
	Pointer   *bool                 `json:"pointer"`
}

// InspectionMethod is the declaration that satisfies one interface method.
// Declaration is nil when no package declares its receiver.
type InspectionMethod struct {
	Name        string                 `json:"name"`
	Declaration *InspectionDeclaration `json:"declaration"`
}

// InspectionImplementation is a type that satisfies an interface. Uses are the
// sites that require it to do so, and can be empty.
type InspectionImplementation struct {
	Declaration   InspectionDeclaration `json:"declaration"`
	TypeArguments []string              `json:"typeArguments"`
	Value         bool                  `json:"value"`
	Pointer       bool                  `json:"pointer"`
	Methods       []InspectionMethod    `json:"methods"`
	Uses          []InspectionReference `json:"uses"`
}

// InspectionImplementationResult has the implementations of one interface
// variant. No record of Unresolved identifies the type that runs.
type InspectionImplementationResult struct {
	Interface  InspectionDeclaration      `json:"interface"`
	Types      []InspectionImplementation `json:"types"`
	OtherUses  []InspectionReference      `json:"otherUses"`
	Unresolved []InspectionCall           `json:"unresolved"`
}

// ImplementationsInspection is the version 1 implementation query report.
type ImplementationsInspection struct {
	Version string                           `json:"version"`
	Query   string                           `json:"query"`
	Scope   InspectionScope                  `json:"scope"`
	Gaps    []string                         `json:"gaps"`
	Results []InspectionImplementationResult `json:"results"`
}
