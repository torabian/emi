package golang

import (
	"strings"
	"testing"

	"github.com/torabian/emi/lib/core"
)

// The mechanism, with a feature of the test's own: emi declares none.
func TestRegisteredFeatureAppendsCode(t *testing.T) {
	saved := goDtoFeatures
	defer func() { goDtoFeatures = saved }()

	runs := 0
	RegisterFieldFeatures(func(in GoDtoFeatureInput) (GoDtoFeatureOutput, error) {
		runs++
		return GoDtoFeatureOutput{Code: "// marked " + in.ClassName, Imports: []string{"example.com/mark"}}, nil
	}, core.FieldFeatureDef{Name: "testMark"}, core.FieldFeatureDef{Name: "testOther"})

	generate := func(features ...string) (*StructGenerationParticles, error) {
		field := &core.EmiField{Name: "a", Type: core.FieldTypeString}
		for _, name := range features {
			field.Features = append(field.Features, core.EmiFieldFeature{Name: name})
		}
		return GoCommonStructGenerator([]*core.EmiField{field}, core.MicroGenContext{}, GoCommonStructContext{RootClassName: "X"})
	}

	out, err := generate("testMark", "testOther")
	if err != nil {
		t.Fatal(err)
	}
	if runs != 1 || !strings.Contains(string(out.MainClass.ActualScript), "// marked X") || !depHasLocation(out.MainClass.CodeChunkDependensies, "example.com/mark") {
		t.Errorf("runs=%d\n%s", runs, out.MainClass.ActualScript)
	}
	if out, err = generate(); err != nil || runs != 1 || strings.Contains(string(out.MainClass.ActualScript), "marked") {
		t.Error("a struct without the feature got its code")
	}
	if _, err = generate("nope"); err == nil {
		t.Error("a feature without an implementation must fail the generation")
	}
}

// Two features which hook into parsing share one UnmarshalJSON.
func TestAfterParseIsJoined(t *testing.T) {
	saved := goDtoFeatures
	defer func() { goDtoFeatures = saved }()

	for _, name := range []string{"testFirst", "testSecond"} {
		RegisterFieldFeatures(func(in GoDtoFeatureInput) (GoDtoFeatureOutput, error) {
			return GoDtoFeatureOutput{AfterParse: []GoStructCode{{Struct: in.ClassName, Code: "// " + name + "\n"}}}, nil
		}, core.FieldFeatureDef{Name: name})
	}
	out, err := GoCommonStructGenerator([]*core.EmiField{{Name: "a", Type: core.FieldTypeString, Features: []core.EmiFieldFeature{{Name: "testFirst"}, {Name: "testSecond"}}}},
		core.MicroGenContext{}, GoCommonStructContext{RootClassName: "X"})
	if err != nil {
		t.Fatal(err)
	}
	script := string(out.MainClass.ActualScript)
	if strings.Count(script, "func (x *X) UnmarshalJSON") != 1 || strings.Count(script, "func (x *X) UnmarshalYAML") != 1 {
		t.Fatalf("want one parse method each:\n%s", script)
	}
	for _, want := range []string{"// testFirst", "// testSecond"} {
		if strings.Count(script, want) != 2 {
			t.Errorf("%s is not in both:\n%s", want, script)
		}
	}
}
