package core

import (
	"reflect"
	"strings"
	"testing"
)

// emi declares no feature, the tests register one and take it out again, so the committed
// schema is compared without it.
func withTestFeature(t *testing.T) {
	saved := fieldFeatureDefs
	t.Cleanup(func() { fieldFeatureDefs = saved })
	RegisterFieldFeature(FieldFeatureDef{Name: "mark", Params: []FieldFeatureParam{
		{Name: "size", Type: "integer", Min: 1, Max: 9},
		{Name: "tone", Type: "string"},
	}})
}

func TestUnknownFieldFeatureIsRefused(t *testing.T) {
	withTestFeature(t)
	m, err := StringToEmi(`
name: m
dtos:
  - name: a
    fields:
      - name: nested
        type: object
        fields:
          - name: password
            type: string
            features: [mrak]
`)
	if err == nil {
		err = m.Preprocess()
	}
	if err == nil || !strings.Contains(err.Error(), `field "password": unknown feature "mrak"`) {
		t.Fatalf("got %v", err)
	}
}

func TestFieldFeaturesAddUp(t *testing.T) {
	withTestFeature(t)
	m, err := StringToEmi(`
name: m
templates:
  fields:
    - name: secret
      type: string
      features: [mark]
interfaces:
  - name: keyed
    fields:
      - name: key
        type: string
        features: [mark]
dtos:
  - name: a
    implements: [keyed]
    fields:
      - name: password
        use: secret
      - name: key
        type: string
`)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Preprocess(); err != nil {
		t.Fatal(err)
	}
	for _, f := range m.Dto[0].Fields {
		if !f.HasFeature("mark") {
			t.Errorf("field %q lost the feature", f.Name)
		}
	}
}

func TestFieldFeatureParams(t *testing.T) {
	withTestFeature(t)
	for features, want := range map[string]string{
		`[{mark: {size: 4}}]`:    "",
		`[{mark: {sise: 4}}]`:    `no parameter "sise"`,
		`[{mark: {size: four}}]`: "must be of type integer",
		`[{mark: {size: 0}}]`:    "from 1 to 9",
		`[{mark: 4}]`:            "one name with a map",
		`[{nope: {}}]`:           `unknown feature "nope"`,
	} {
		m, err := StringToEmi("name: m\ndtos:\n  - name: a\n    fields:\n      - name: card\n        type: string\n        features: " + features)
		if err == nil {
			err = m.Preprocess()
		}
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", features, err)
				continue
			}
			// survives being written and read again, as templates and interfaces do
			f, err := copyField(m.Dto[0].Fields[0])
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := f.Feature("mark"); got.Int("size") != 4 {
				t.Errorf("round trip lost the parameter: %+v", got)
			}
		} else if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", features, err, want)
		}
	}
}

func TestNestedFeatureMustBeOnTheInterface(t *testing.T) {
	withTestFeature(t)
	m, err := StringToEmi(`
name: m
interfaces:
  - name: carded
    fields:
      - name: card
        type: object
        fields:
          - name: cvv
            type: string
dtos:
  - name: a
    implements: [carded]
    fields:
      - name: card
        type: object
        fields:
          - name: cvv
            type: string
            features: [mark]
`)
	if err == nil {
		err = m.Preprocess()
	}
	if err == nil || !strings.Contains(err.Error(), "card.cvv") {
		t.Fatalf("got %v", err)
	}
}

// A feature can change fields before generation, also ones which got it from a template,
// without the change leaking into the template.
func TestFeaturePreprocess(t *testing.T) {
	saved := fieldFeatureDefs
	defer func() { fieldFeatureDefs = saved }()
	RegisterFieldFeature(FieldFeatureDef{Name: "tagged", Preprocess: func(f *EmiField, _ EmiFieldFeature) error {
		f.Tags = map[string]string{"validate": "x"}
		return nil
	}})

	m, err := StringToEmi("name: m\ntemplates:\n  fields:\n    - name: base\n      type: string\n      features: [tagged]\ndtos:\n  - name: a\n    fields:\n      - name: inherited\n        use: base\n      - name: nested\n        type: object\n        fields:\n          - name: inner\n            type: string\n            features: [tagged]\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Preprocess(); err != nil {
		t.Fatal(err)
	}
	fields := m.Dto[0].Fields
	for _, f := range []*EmiField{fields[0], fields[1].Fields[0]} {
		if f.Tags["validate"] != "x" {
			t.Errorf("%s was not changed: %v", f.Name, f.Tags)
		}
	}
}

// Inherited features come first; one the field lists stays where the field has it.
func TestFieldFeatureOrder(t *testing.T) {
	f := func(names ...string) (out []EmiFieldFeature) {
		for _, n := range names {
			out = append(out, EmiFieldFeature{Name: n})
		}
		return out
	}
	for _, c := range []struct{ own, inherited, want []EmiFieldFeature }{
		{f("c"), f("a", "b"), f("a", "b", "c")},
		{f("c", "a"), f("a"), f("c", "a")},
		{nil, f("a", "b"), f("a", "b")},
		{f("a"), nil, f("a")},
	} {
		field := &EmiField{Features: c.own}
		field.addFeatures(c.inherited)
		if !reflect.DeepEqual(field.Features, c.want) {
			t.Errorf("got %v, want %v", field.Features, c.want)
		}
	}
}
