package core

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/invopop/jsonschema"
	"gopkg.in/yaml.v2"
)

// FieldFeatureDef declares a feature. The yaml autocomplete (the json schema) and the
// validation both come from it; what a compiler generates for it lives in the compiler.
type FieldFeatureDef struct {
	Name        string
	Description string
	Params      []FieldFeatureParam
	// Check refuses a use on a field it makes no sense on, optional.
	Check func(field *EmiField, feature EmiFieldFeature) error
	// Preprocess, when set, may change a field using the feature before anything is
	// generated, to add a tag for example. It sees the features templates and interfaces
	// gave the field, affects every target language, and has to be safe to run twice. A
	// map or slice of the field may be shared with other fields: replace it, never write
	// into it.
	Preprocess func(field *EmiField, feature EmiFieldFeature) error
}

type FieldFeatureParam struct {
	Name string
	// Type is "integer", "string" or "boolean".
	Type        string
	Description string
	Required    bool
	// Min and Max bound an integer, 0 means unbounded.
	Min, Max int
}

// fieldFeatureDefs are the features a field may list under `features:`. Emi declares none:
// an application registers its own before it compiles or writes the schema.
var fieldFeatureDefs []FieldFeatureDef

// RegisterFieldFeature makes a feature known to validation and to the editor schema. It
// panics on a name which is empty or taken, both are programming mistakes.
func RegisterFieldFeature(def FieldFeatureDef) {
	if def.Name == "" || findFieldFeatureDef(def.Name) != nil {
		panic(fmt.Sprintf("emi: field feature %q is empty or registered twice", def.Name))
	}
	fieldFeatureDefs = append(fieldFeatureDefs, def)
}

// FieldFeatureDefs returns the registered features.
func FieldFeatureDefs() []FieldFeatureDef {
	return slices.Clone(fieldFeatureDefs)
}

func findFieldFeatureDef(name string) *FieldFeatureDef {
	for i := range fieldFeatureDefs {
		if fieldFeatureDefs[i].Name == name {
			return &fieldFeatureDefs[i]
		}
	}
	return nil
}

// EmiFieldFeature is one entry of `features:`, written as the name alone, or with its
// parameters as a one key map:
//
//	features: [name]
//	features:
//	  - name: { parameter: 4 }
type EmiFieldFeature struct {
	Name   string
	Params map[string]any
}

// Int returns an integer parameter, 0 when it is not there.
func (f EmiFieldFeature) Int(name string) int {
	v, _ := f.Params[name].(int)
	return v
}

func (f EmiFieldFeature) form() any {
	if len(f.Params) == 0 {
		return f.Name
	}
	return map[string]any{f.Name: f.Params}
}

func (f EmiFieldFeature) MarshalYAML() (interface{}, error) { return f.form(), nil }

func (f EmiFieldFeature) MarshalJSON() ([]byte, error) { return json.Marshal(f.form()) }

func (f *EmiFieldFeature) UnmarshalYAML(unmarshal func(interface{}) error) error {
	var name string
	if err := unmarshal(&name); err == nil {
		*f = EmiFieldFeature{Name: name}
		return nil
	}
	var entry map[string]map[string]any
	if err := unmarshal(&entry); err != nil || len(entry) != 1 {
		return fmt.Errorf("a feature is a name, or one name with a map of its parameters")
	}
	for name, params := range entry {
		*f = EmiFieldFeature{Name: name, Params: params}
	}
	return nil
}

// UnmarshalJSON reads the same two forms, json being yaml.
func (f *EmiFieldFeature) UnmarshalJSON(data []byte) error {
	return yaml.Unmarshal(data, f)
}

// JSONSchema offers each feature by name, and each one's parameters, to the editor.
func (EmiFieldFeature) JSONSchema() *jsonschema.Schema {
	out := &jsonschema.Schema{}
	if len(fieldFeatureDefs) == 0 {
		return &jsonschema.Schema{Type: "string", Description: "No field features are registered in this compiler."}
	}
	for _, def := range fieldFeatureDefs {
		params := jsonschema.NewProperties()
		var required []string
		for _, p := range def.Params {
			schema := &jsonschema.Schema{Type: p.Type, Description: p.Description}
			if p.Min != 0 {
				schema.Minimum = json.Number(strconv.Itoa(p.Min))
			}
			if p.Max != 0 {
				schema.Maximum = json.Number(strconv.Itoa(p.Max))
			}
			params.Set(p.Name, schema)
			if p.Required {
				required = append(required, p.Name)
			}
		}
		// the name alone, unless a parameter has to be given
		if len(required) == 0 {
			out.AnyOf = append(out.AnyOf, &jsonschema.Schema{Type: "string", Enum: []any{def.Name}, Description: def.Description,
				Extras: map[string]any{"enumDescriptions": []string{def.Description}}})
		}
		if len(def.Params) > 0 {
			entry := jsonschema.NewProperties()
			entry.Set(def.Name, &jsonschema.Schema{Type: "object", Properties: params, Required: required, AdditionalProperties: jsonschema.FalseSchema, Description: def.Description})
			out.AnyOf = append(out.AnyOf, &jsonschema.Schema{Type: "object", Properties: entry, Required: []string{def.Name}, AdditionalProperties: jsonschema.FalseSchema})
		}
	}
	return out
}

// Feature returns the field's feature of that name.
func (x *EmiField) Feature(name string) (EmiFieldFeature, bool) {
	if x != nil {
		for _, f := range x.Features {
			if f.Name == name {
				return f, true
			}
		}
	}
	return EmiFieldFeature{}, false
}

// HasFeature reports whether the field itself lists the feature.
func (x *EmiField) HasFeature(name string) bool {
	_, ok := x.Feature(name)
	return ok
}

// CollectFieldFeatures returns the name of every feature used by fields, at any depth,
// sorted and once each.
func CollectFieldFeatures(fields []*EmiField) []string {
	var out []string
	for _, f := range fields {
		if f != nil {
			for _, feature := range f.Features {
				out = append(out, feature.Name)
			}
			out = append(out, CollectFieldFeatures(f.Fields)...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// addFeatures puts the inherited features the field does not list itself before its own, so
// the order is the template's or interface's first and then what the field adds. A feature
// the field lists stays where the field has it, with the field's parameters. Features only
// ever add up, so overriding a template or an interface field can not silently lose one.
func (x *EmiField) addFeatures(inherited []EmiFieldFeature) {
	var missing []EmiFieldFeature
	for _, feature := range inherited {
		if !x.HasFeature(feature.Name) {
			missing = append(missing, feature)
		}
	}
	if len(missing) > 0 {
		// a new slice: x.Features may be shared with a shallow clone of the field
		x.Features = append(missing, x.Features...)
	}
}

// validateFieldFeatures refuses an unknown feature or parameter anywhere in the module: a
// typo must not leave a field looking protected when it is not.
func (m *Emi) validateFieldFeatures() error {
	return walkFieldFeatures(reflect.ValueOf(m), func(field *EmiField) error {
		for _, feature := range field.Features {
			if err := checkFieldFeature(field, feature); err != nil {
				return fmt.Errorf("field %q: %w", field.Name, err)
			}
		}
		return nil
	})
}

func checkFieldFeature(field *EmiField, feature EmiFieldFeature) error {
	def := findFieldFeatureDef(feature.Name)
	if def == nil {
		known := make([]string, len(fieldFeatureDefs))
		for i, d := range fieldFeatureDefs {
			known[i] = d.Name
		}
		if len(known) == 0 {
			return fmt.Errorf("unknown feature %q: this compiler has none registered, use the one of your application", feature.Name)
		}
		return fmt.Errorf("unknown feature %q (known: %s)", feature.Name, strings.Join(known, ", "))
	}
	for name, value := range feature.Params {
		i := slices.IndexFunc(def.Params, func(p FieldFeatureParam) bool { return p.Name == name })
		if i < 0 {
			return fmt.Errorf("feature %q has no parameter %q", feature.Name, name)
		}
		var ok bool
		switch def.Params[i].Type {
		case "integer":
			_, ok = value.(int)
		case "string":
			_, ok = value.(string)
		case "boolean":
			_, ok = value.(bool)
		}
		if !ok {
			return fmt.Errorf("feature %q: %s must be of type %s, got %v", feature.Name, name, def.Params[i].Type, value)
		}
	}
	for _, p := range def.Params {
		if v, ok := feature.Params[p.Name].(int); ok && ((p.Min != 0 && v < p.Min) || (p.Max != 0 && v > p.Max)) {
			if p.Max == 0 {
				return fmt.Errorf("feature %q: %s must be %d or more", feature.Name, p.Name, p.Min)
			}
			return fmt.Errorf("feature %q: %s must be from %d to %d", feature.Name, p.Name, p.Min, p.Max)
		}
		if _, ok := feature.Params[p.Name]; p.Required && !ok {
			return fmt.Errorf("feature %q needs the parameter %q", feature.Name, p.Name)
		}
	}
	if def.Check != nil {
		if err := def.Check(field, feature); err != nil {
			return fmt.Errorf("feature %q: %w", feature.Name, err)
		}
	}
	return nil
}

func walkFieldFeatures(v reflect.Value, visit func(*EmiField) error) error {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			return walkFieldFeatures(v.Elem(), visit)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if err := walkFieldFeatures(v.Index(i), visit); err != nil {
				return err
			}
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeOf(EmiField{}) && v.CanAddr() {
			if err := visit(v.Addr().Interface().(*EmiField)); err != nil {
				return err
			}
		}
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				if err := walkFieldFeatures(v.Field(i), visit); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// applyFieldFeatures lets the features change the fields which use them.
func (m *Emi) applyFieldFeatures() error {
	return walkFieldFeatures(reflect.ValueOf(m), func(field *EmiField) error {
		for _, feature := range field.Features {
			def := findFieldFeatureDef(feature.Name)
			if def == nil || def.Preprocess == nil {
				continue
			}
			if err := def.Preprocess(field, feature); err != nil {
				return fmt.Errorf("field %q: %w", field.Name, err)
			}
		}
		return nil
	})
}
