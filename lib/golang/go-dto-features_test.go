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
