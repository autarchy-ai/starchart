package model

import (
	"reflect"
	"slices"
	"strconv"
	"testing"
)

// TestSameStructureFields changes each field of each item in a full model, so
// a new field without a comparison or an entry in textFields fails the test.
func TestSameStructureFields(t *testing.T) {
	// textFields are the fields that a change can edit without a design record.
	textFields := []string{
		"Element.Name", "Element.Description",
		"Relationship.Description", "Relationship.Technology",
		"Container.Name", "Container.Technology", "Container.Description",
		"Layer.Description", "External.Reason", "Component.Description",
		"Rule.Description", "Rule.Fix",
	}
	base, head := fullModel(), fullModel()
	visit(reflect.ValueOf(head).Elem(), "Model", func(name string, field reflect.Value) {
		if field.Kind() == reflect.Slice {
			return
		}
		old := reflect.ValueOf(field.Interface())
		field.Set(changed(t, field))
		want := slices.Contains(textFields, name)
		if got := base.SameStructure(head); got != want {
			t.Errorf("SameStructure() after a change of %s = %t, want %t", name, got, want)
		}
		field.Set(old)
	})
	if !base.SameStructure(head) {
		t.Error("SameStructure() of two equal models = false, want true")
	}
}

// TestSameStructureLists checks the order and the membership of each list.
func TestSameStructureLists(t *testing.T) {
	base, head := fullModel(), fullModel()
	visit(reflect.ValueOf(head).Elem(), "Model", func(name string, list reflect.Value) {
		if list.Kind() != reflect.Slice {
			return
		}
		full := list.Slice(0, list.Len())
		swap := reflect.Swapper(list.Interface())
		swap(0, 1)
		if !base.SameStructure(head) {
			t.Errorf("SameStructure() after a reorder of %s = false, want true", name)
		}
		swap(0, 1)
		for what, changed := range map[string]reflect.Value{
			"a removal from": full.Slice(0, 1),
			"a repeat in":    reflect.Append(full.Slice3(0, 2, 2), full.Index(1)),
		} {
			list.Set(changed)
			if base.SameStructure(head) || head.SameStructure(base) {
				t.Errorf("SameStructure() after %s %s = true, want false", what, name)
			}
		}
		list.Set(full)
	})
}

func TestSameStructureEmptyLists(t *testing.T) {
	omitted := &Model{Layers: []Layer{{}}, Components: []Component{{}}, Rules: []Rule{{}}, APIConfigurations: []APIConfiguration{{}}}
	empty := &Model{Layers: []Layer{{}}, Components: []Component{{}}, Rules: []Rule{{}}, APIConfigurations: []APIConfiguration{{}}}
	visit(reflect.ValueOf(empty).Elem(), "Model", func(_ string, list reflect.Value) {
		if list.Kind() == reflect.Slice && list.IsNil() {
			list.Set(reflect.MakeSlice(list.Type(), 0, 0))
		}
	})
	if !omitted.SameStructure(empty) || !empty.SameStructure(omitted) {
		t.Error("SameStructure() of omitted and empty lists = false, want true")
	}
}

// fullModel returns a model with two different items in each list.
func fullModel() *Model {
	var m Model
	count := 0
	visit(reflect.ValueOf(&m).Elem(), "Model", func(_ string, v reflect.Value) {
		switch {
		case v.Kind() == reflect.Slice:
			v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		case v.Kind() == reflect.String:
			count++
			v.SetString("value" + strconv.Itoa(count))
		}
	})
	return &m
}

// visit calls f for each list and each scalar in v. The name of a field has
// the form "Type.Field".
func visit(v reflect.Value, name string, f func(name string, v reflect.Value)) {
	if v.Kind() == reflect.Struct {
		for i := range v.NumField() {
			visit(v.Field(i), v.Type().Name()+"."+v.Type().Field(i).Name, f)
		}
		return
	}
	f(name, v)
	if v.Kind() == reflect.Slice {
		for i := range v.Len() {
			visit(v.Index(i), name, f)
		}
	}
}

// changed returns a different value for a scalar field of the model.
func changed(t *testing.T, field reflect.Value) reflect.Value {
	t.Helper()
	switch value := field.Interface().(type) {
	case string:
		return reflect.ValueOf(value + "-changed")
	case int:
		return reflect.ValueOf(value + 1)
	case bool:
		return reflect.ValueOf(!value)
	default:
		t.Fatalf("no changed value for the type %T", value)
		return reflect.Value{}
	}
}
