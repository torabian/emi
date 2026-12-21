package golang

import (
	"fmt"
	"slices"
	"strings"

	"github.com/torabian/emi/lib/core"
)

// GoDtoFeatureInput is the struct (with its nested ones) a feature may append code for.
type GoDtoFeatureInput struct {
	// ClassName of the root struct. A nested struct is named ClassName + the field's name.
	ClassName string
	Fields    []*core.EmiField
	Context   GoCommonStructContext
	// Emigo is the import path of the runtime, for code which calls it.
	Emigo string
}

// GoDtoFeatureOutput is written right after the generated structs.
type GoDtoFeatureOutput struct {
	Code    string
	Imports []string
}

// GoDtoFeature decides what a field feature appends to the structs using it.
type GoDtoFeature func(input GoDtoFeatureInput) (GoDtoFeatureOutput, error)

type goDtoFeatureGenerator struct {
	Features []string
	Generate GoDtoFeature
}

var goDtoFeatures []goDtoFeatureGenerator

// RegisterFieldFeatures registers features and what the Go compiler appends to structs using
// them. The features share the generator, which runs once however many of them a struct uses.
func RegisterFieldFeatures(generate GoDtoFeature, defs ...core.FieldFeatureDef) {
	names := make([]string, len(defs))
	for i, def := range defs {
		core.RegisterFieldFeature(def)
		names[i] = def.Name
	}
	goDtoFeatures = append(goDtoFeatures, goDtoFeatureGenerator{Features: names, Generate: generate})
}

func goImplementsFeature(name string) bool {
	return slices.ContainsFunc(goDtoFeatures, func(g goDtoFeatureGenerator) bool { return slices.Contains(g.Features, name) })
}

// appendGoDtoFeatures runs every feature used by the fields and joins what they append.
func appendGoDtoFeatures(input GoDtoFeatureInput) (string, []core.CodeChunkDependency, error) {
	var code strings.Builder
	var deps []core.CodeChunkDependency

	used := core.CollectFieldFeatures(input.Fields)
	for _, name := range used {
		if !goImplementsFeature(name) {
			return "", nil, fmt.Errorf("%s: the go compiler does not implement the field feature %q", input.ClassName, name)
		}
	}

	for _, generator := range goDtoFeatures {
		if !slices.ContainsFunc(generator.Features, func(name string) bool { return slices.Contains(used, name) }) {
			continue
		}
		out, err := generator.Generate(input)
		if err != nil {
			return "", nil, fmt.Errorf("%s: features %v: %w", input.ClassName, generator.Features, err)
		}
		code.WriteString(out.Code)
		for _, location := range out.Imports {
			deps = append(deps, core.CodeChunkDependency{Location: location})
		}
	}
	return code.String(), deps, nil
}

// GoFieldType is the Go type the struct generator gives the field of the struct className.
func GoFieldType(field *core.EmiField, className string, goctx GoCommonStructContext) string {
	return strings.TrimSpace(strings.ReplaceAll(goFieldTypeOnNestedClasses(field, className, goctx), "+", ""))
}
