package js

import (
	"bytes"
	"text/template"

	"github.com/torabian/emi/lib/core"
)

type RecognizedComplex struct {
	Symbol string

	ImportLocation string
}

type JsCommonObjectContext struct {

	// The class name which will be used to generate nested classes,
	// in case of array or object
	RootClassName string

	// List of allowed complexes type to be used on fields
	RecognizedComplexes []RecognizedComplex

	// Optional description carried onto the root of the generated `static
	// JsonSchema = {...}` (see --tags json-schema, JsCommonObjectClassGenerator)
	// - typically an EmiDto.Description or EmiAction.Description. Purely
	// cosmetic; leaving it empty just omits JSON Schema's "description" key.
	Description string

	// Interfaces the dto implements (TypeScript only): its class declares `implements`
	// for each and imports them - see js-interfaces.go.
	Implements []JsInterfaceRef

	// Binary gives the classes made of numbers, booleans, strings and objects the emi binary encoding (js-binary.go),
	// unless --tags no-binary: dtos and action bodies, not events or permissions.
	Binary bool
}

// This function can be used in different locations of the code generation,
// creates dtos, entities for actions or other specs.
func JsCommonObjectGenerator(fields []*core.EmiField, ctx core.MicroGenContext, jsctx JsCommonObjectContext) (*core.CodeChunkCompiled, error) {
	isTypeScript := ctx.HasTag(Typescript)
	res := &core.CodeChunkCompiled{}

	var tsTypes *core.CodeChunkCompiled
	var jsdocTypes *core.CodeChunkCompiled

	if isTypeScript {
		chunk, tsTypeError := TsCommonObjectGenerator(fields, ctx, TsCommonObjectContext{
			RootTypeName: jsctx.RootClassName,
		})

		if tsTypeError != nil {
			return nil, tsTypeError
		}

		res.Tokens = append(res.Tokens, chunk.Tokens...)
		res.CodeChunkDependensies = append(res.CodeChunkDependensies, chunk.CodeChunkDependensies...)
		tsTypes = chunk
	} else if !ctx.HasTag(NoJsDoc) {
		// Plain JS gets no static typing at all otherwise - see the doc comment
		// on js-common-object-jsdoc.go for why this only runs outside TypeScript
		// mode.
		chunk, jsdocError := JsDocCommonObjectGenerator(fields, JsDocCommonObjectContext{
			RootTypeName: jsctx.RootClassName,
		})

		if jsdocError != nil {
			return nil, jsdocError
		}

		res.Tokens = append(res.Tokens, chunk.Tokens...)
		jsdocTypes = chunk
	}

	tsClass, tsClassError := JsCommonObjectClassGenerator(
		fields,
		ctx,
		jsctx,
	)

	if tsClassError != nil {
		return nil, tsClassError
	}

	if core.ContainsAnyOfTypes(fields, []core.FieldType{
		core.FieldTypeCollection,
		core.FieldTypeCollectionNullable,
	}) {
		res.CodeChunkDependensies = append(res.CodeChunkDependensies, core.CodeChunkDependency{
			Objects: []string{
				"MCollection",
			},
			Location: getSdkAwareLocation(ctx, INTERNAL_SDK_JS_LOCATION, "operators"),
		})
	}

	if core.ContainsAnyOfTypes(fields, []core.FieldType{
		core.FieldTypeArray,
		core.FieldTypeArrayNullable,
	}) {
		res.CodeChunkDependensies = append(res.CodeChunkDependensies, core.CodeChunkDependency{
			Objects: []string{
				"MArray",
			},
			Location: getSdkAwareLocation(ctx, INTERNAL_SDK_JS_LOCATION, "operators"),
		})
	}

	if core.ContainsAnyOfTypes(fields, []core.FieldType{
		core.FieldTypeOne,
		core.FieldTypeOneNullable,
	}) {
		res.CodeChunkDependensies = append(res.CodeChunkDependensies, core.CodeChunkDependency{
			Objects: []string{
				"MOne",
			},
			Location: getSdkAwareLocation(ctx, INTERNAL_SDK_JS_LOCATION, "operators"),
		})
	}

	res.Tokens = append(res.Tokens, tsClass.Tokens...)
	res.CodeChunkDependensies = append(res.CodeChunkDependensies, tsClass.CodeChunkDependensies...)

	if isTypeScript {
		res.CodeChunkDependensies = append(res.CodeChunkDependensies, core.CodeChunkDependency{
			Objects:  []string{"type PartialDeep"},
			Location: getSdkAwareLocation(ctx, INTERNAL_SDK_JS_LOCATION, "fetchx"),
		})
	}

	const tmpl = `
{{ if .jsdocTypes }}
	{{ b2s .jsdocTypes.ActualScript }}
{{ end }}

{{ if .tsClass }}
	{{ b2s .tsClass.ActualScript }}
{{ end }}

{{ if .tsInterface }}
	{{ b2s .tsInterface.ActualScript }}
{{ end }}
`

	t := template.Must(template.New("action").Funcs(core.CommonMap).Parse(tmpl))

	// --tags no-class: the class body (private fields, getters/setters, toJSON,
	// clone/copyWith/from/with, ...) is real, useful runtime code most of the
	// time, but it's also the majority of the bytes in every generated dto file -
	// for a size-constrained target, the type declaration above (the `export
	// type`/`@typedef` this function already generates, TS or JS alike) is often
	// all a caller actually needs. tsClass is still computed in full above (so
	// every token/dependency it contributes - TOKEN_ROOT_CLASS, TOKEN_OBJ_CLASS,
	// complex/target imports, ... - stays exactly as it always has, and every
	// other consumer of this chunk keeps working unmodified) - only its
	// ActualScript is dropped from the final assembled file here.
	tsClassForOutput := tsClass
	if ctx.HasTag(NoClass) {
		tsClassForOutput = nil
	}

	var buf bytes.Buffer
	if err := t.Execute(&buf, core.H{
		"shouldExport": true,
		"tsInterface":  tsTypes,
		"jsdocTypes":   jsdocTypes,
		"tsClass":      tsClassForOutput,
		"fields":       fields,
	}); err != nil {
		return nil, err
	}

	res.ActualScript = buf.Bytes()
	res.SuggestedFileName = jsctx.RootClassName
	res.SuggestedExtension = ".js"

	if isTypeScript {
		res.SuggestedExtension = ".ts"
	}

	return res, nil
}
