package model

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/autarchy-ai/starchart/internal/finding"
	"github.com/autarchy-ai/starchart/schema"
)

// Decisions are the entries that a maintainer adds to a model.
type Decisions struct {
	Version int `yaml:"version"`
	// System is nil when the decisions extend an existing model.
	System          *Element            `yaml:"system"`
	People          []Element           `yaml:"people"`
	ExternalSystems []Element           `yaml:"external_systems"`
	Relationships   []Relationship      `yaml:"relationships"`
	Containers      []Container         `yaml:"containers"`
	Layers          []LayerDecision     `yaml:"layers"`
	Components      []ComponentDecision `yaml:"components"`
	Permissions     []Permission        `yaml:"permissions"`
}

// A LayerDecision is a new layer without permissions.
type LayerDecision struct {
	ID          string `yaml:"id"`
	Directory   string `yaml:"directory"`
	Description string `yaml:"description"`
}

// A ComponentDecision is a new component without permissions. It has a
// candidate directory or an import group.
type ComponentDecision struct {
	ID          string   `yaml:"id"`
	Containers  []string `yaml:"containers"`
	Description string   `yaml:"description"`
	Candidate   string   `yaml:"candidate"`
	Group       string   `yaml:"group"`
	// Packages are the packages of the selection, which the caller finds in the code.
	Packages []string `yaml:"-"`
}

// A Permission approves one value of a permission field.
type Permission struct {
	// Field is the path of the field in the model format.
	Field string `yaml:"field"`
	// ID is the layer or the component. It is empty for a field of the model.
	ID    string `yaml:"id"`
	Value string `yaml:"value"`
	// Reason is the reason of an external entry.
	Reason string `yaml:"reason"`
}

// Permission fields that decisions can approve.
const (
	FieldUses        = "layers.uses"
	FieldExternal    = "layers.external"
	FieldDependsOn   = "components.depends_on"
	FieldModules     = "components.modules"
	FieldTestModules = "test_modules"
)

// DecisionsFix is the fix of every defect of the decisions.
const DecisionsFix = "Correct the decisions, then run the command again."

// ErrAlias reports a model with a YAML alias. A change to a shared value
// would change each location that uses it.
var ErrAlias = errors.New("the model has a YAML alias: write its value in each location")

// ParseDecisions decodes decisions and validates them against their JSON
// schema. It returns the same results as Parse.
func ParseDecisions(data []byte, location string) (*Decisions, []finding.Finding, error) {
	return parseDocument[Decisions](data, location, "decisions", DecisionsFix, schema.ValidateDecisions)
}

// NewDocument returns a version 2 model document with a system and empty lists.
func NewDocument(module string, system Element) ([]byte, error) {
	root := mapping(field{"version", scalar("!!int", "2")}, field{"module", text(module)}, field{"system", element(system)})
	for _, key := range []string{"people", "external_systems", "relationships", "containers", "layers", "components", "test_modules", "rules"} {
		root.Content = append(root.Content, text(key), list(nil))
	}
	return encode(root)
}

// Extend adds the elements, layers and components of d to a model document.
// It keeps each existing value and comment.
func Extend(document []byte, d *Decisions) ([]byte, error) {
	return edit(document, func(root *yaml.Node) error {
		appendItems(root, "people", nodes(d.People, element))
		appendItems(root, "external_systems", nodes(d.ExternalSystems, element))
		appendItems(root, "relationships", nodes(d.Relationships, relationship))
		appendItems(root, "containers", nodes(d.Containers, func(c Container) *yaml.Node {
			return mapping(field{"id", text(c.ID)}, field{"name", text(c.Name)}, field{"technology", text(c.Technology)}, field{descriptionKey, text(c.Description)})
		}))
		appendItems(root, "layers", nodes(d.Layers, func(l LayerDecision) *yaml.Node {
			return mapping(field{"id", text(l.ID)}, field{"directory", text(l.Directory)}, field{descriptionKey, text(l.Description)}, field{"uses", list(nil)}, field{"external", list(nil)})
		}))
		appendItems(root, "components", nodes(d.Components, func(c ComponentDecision) *yaml.Node {
			return mapping(field{"id", text(c.ID)}, field{"containers", list(c.Containers)}, field{descriptionKey, text(c.Description)}, field{"packages", list(c.Packages)})
		}))
		return nil
	})
}

// Permit adds permissions to the layers, the components and the test modules
// of a model document.
func Permit(document []byte, permissions []Permission) ([]byte, error) {
	return edit(document, func(root *yaml.Node) error {
		for _, p := range permissions {
			owner, key := root, p.Field
			if parent, name, nested := strings.Cut(p.Field, "."); nested {
				owner, key = itemByID(value(root, parent), p.ID), name
			}
			if owner == nil {
				return fmt.Errorf("the model has no entry %q for the field %q", p.ID, p.Field)
			}
			item := text(p.Value)
			if p.Field == FieldExternal {
				item = mapping(field{"path", item}, field{"reason", text(p.Reason)})
			}
			appendItems(owner, key, []*yaml.Node{item})
		}
		return nil
	})
}

// ReplacePackages replaces the packages list of each named component in a model
// document. Unchanged entries keep their comments.
func ReplacePackages(document []byte, components ...Component) ([]byte, error) {
	return edit(document, func(root *yaml.Node) error {
		listNode := value(root, "components")
		for _, c := range components {
			owner := itemByID(listNode, c.ID)
			if owner == nil {
				return fmt.Errorf("the model has no component %q", c.ID)
			}
			replaceStringList(owner, "packages", c.Packages)
		}
		return nil
	})
}

func replaceStringList(owner *yaml.Node, key string, values []string) {
	i := keyIndex(owner, key)
	existing := existingScalars(owner, i)
	items := make([]*yaml.Node, len(values))
	commented := false
	for j, v := range values {
		if prev, ok := existing[v]; ok {
			items[j] = prev
			commented = commented || hasComments(prev)
		} else {
			items[j] = text(v)
		}
	}
	if i < 0 {
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: items}
		if len(values) < 2 && !commented {
			seq.Style = yaml.FlowStyle
		}
		owner.Content = append(owner.Content, text(key), seq)
		return
	}
	name, seq := owner.Content[i], owner.Content[i+1]
	seq.Content = items
	if len(values) >= 2 || commented {
		if seq.Style&yaml.FlowStyle != 0 && seq.LineComment != "" {
			name.HeadComment = strings.Trim(name.HeadComment+"\n"+seq.LineComment, "\n")
			seq.LineComment = ""
		}
		seq.Style &^= yaml.FlowStyle
	}
}

func existingScalars(owner *yaml.Node, keyIdx int) map[string]*yaml.Node {
	existing := map[string]*yaml.Node{}
	if keyIdx < 0 {
		return existing
	}
	for _, item := range owner.Content[keyIdx+1].Content {
		if item.Kind == yaml.ScalarNode {
			existing[item.Value] = item
		}
	}
	return existing
}

func hasComments(n *yaml.Node) bool {
	return n.HeadComment != "" || n.LineComment != "" || n.FootComment != ""
}

// edit changes the root mapping of a document. A node tree keeps the comments
// and the order of the fields, which a decoded Model does not have.
func edit(document []byte, change func(root *yaml.Node) error) ([]byte, error) {
	var tree yaml.Node
	if err := DecodeYAML(document, &tree); err != nil {
		return nil, err
	}
	if len(tree.Content) != 1 || tree.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("the model is not a mapping")
	}
	if hasAlias(&tree) {
		return nil, ErrAlias
	}
	if err := change(tree.Content[0]); err != nil {
		return nil, err
	}
	return encode(&tree)
}

// encode writes a node tree and proves that the text has the same values.
func encode(tree *yaml.Node) ([]byte, error) {
	if tree.Kind != yaml.DocumentNode {
		tree = &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{tree}}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := errors.Join(enc.Encode(tree), enc.Close()); err != nil {
		return nil, fmt.Errorf("encode the model: %w", err)
	}
	var written yaml.Node
	if err := DecodeYAML(buf.Bytes(), &written); err != nil || !sameNode(tree, &written) {
		return nil, errors.New("encode the model: the YAML text has different values")
	}
	return buf.Bytes(), nil
}

func sameNode(a, b *yaml.Node) bool {
	return a.Kind == b.Kind && a.ShortTag() == b.ShortTag() && a.Value == b.Value && slices.EqualFunc(a.Content, b.Content, sameNode)
}

func hasAlias(n *yaml.Node) bool {
	return n.Kind == yaml.AliasNode || slices.ContainsFunc(n.Content, hasAlias)
}

// appendItems adds items to the list of key in owner, and adds a missing list.
func appendItems(owner *yaml.Node, key string, items []*yaml.Node) {
	if len(items) == 0 {
		return
	}
	i := keyIndex(owner, key)
	if i < 0 {
		i = len(owner.Content)
		owner.Content = append(owner.Content, text(key), list(nil))
	}
	name, values := owner.Content[i], owner.Content[i+1]
	if len(values.Content) == 0 && items[0].Kind == yaml.MappingNode {
		// A line comment after [] has no location in a block list.
		values.Style &^= yaml.FlowStyle
		name.HeadComment = strings.Trim(name.HeadComment+"\n"+values.LineComment, "\n")
		values.LineComment = ""
	}
	values.Content = append(values.Content, items...)
}

// keyIndex returns the index of a key in the content of a mapping, or -1.
func keyIndex(owner *yaml.Node, key string) int {
	for i := 0; i < len(owner.Content); i += 2 {
		if owner.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// value returns the value of a key, or an empty node.
func value(owner *yaml.Node, key string) *yaml.Node {
	if i := keyIndex(owner, key); i >= 0 {
		return owner.Content[i+1]
	}
	return &yaml.Node{}
}

// itemByID returns the mapping with an ID in a list, or nil.
func itemByID(values *yaml.Node, id string) *yaml.Node {
	for _, item := range values.Content {
		if value(item, "id").Value == id {
			return item
		}
	}
	return nil
}

func nodes[T any](items []T, node func(T) *yaml.Node) []*yaml.Node {
	result := make([]*yaml.Node, len(items))
	for i, item := range items {
		result[i] = node(item)
	}
	return result
}

func element(e Element) *yaml.Node {
	return mapping(field{"id", text(e.ID)}, field{"name", text(e.Name)}, field{descriptionKey, text(e.Description)})
}

func relationship(r Relationship) *yaml.Node {
	n := mapping(field{"from", text(r.From)}, field{"to", text(r.To)}, field{descriptionKey, text(r.Description)})
	if r.Technology != "" {
		n.Content = append(n.Content, text("technology"), text(r.Technology))
	}
	return n
}

const descriptionKey = "description"

// A field is one key of a mapping with its value.
type field struct {
	key   string
	value *yaml.Node
}

// mapping makes a block mapping with the fields in their order.
func mapping(fields ...field) *yaml.Node {
	n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for _, f := range fields {
		n.Content = append(n.Content, text(f.key), f.value)
	}
	return n
}

// list makes a list of strings. More than one string goes on separate lines.
func list(values []string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Content: nodes(values, text)}
	if len(values) < 2 {
		n.Style = yaml.FlowStyle
	}
	return n
}

// text makes a string value. The encoder can change the edge spaces and line
// breaks of a plain or literal style, but not of the double-quoted style.
func text(s string) *yaml.Node {
	n := scalar("!!str", s)
	if strings.TrimSpace(s) != s || strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) {
		n.Style = yaml.DoubleQuotedStyle
	}
	return n
}

func scalar(tag, value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value}
}
