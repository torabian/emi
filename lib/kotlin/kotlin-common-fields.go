package kotlin

import (
	"fmt"
	"strings"

	"github.com/torabian/emi/lib/core"
)

const kotlinAbsentValue = "MaybeField(Maybe.Absent)"

// An absent MaybeField must never reach its serializer: kotlinx has written `"key":` by then, and the
// serializer writes nothing, which leaves invalid json. Callers with `encodeDefaults = true` would
// otherwise encode the default, so such a property opts out of it.
const kotlinNeverEncodeDefault = " @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER) "

type renderedField struct {
	Name         string
	Type         string
	Children     []renderedField
	PrivateField string
}

type fieldVariable struct {
	Name             string
	Type             string
	ConstructorClass string
	ComplexClass     string
	DefaultValue     string
	ComputedType     string
	IsNullable       bool
	IsNumeric        bool
	GoDoc            string
	Modifier         string
	// Override marks the field as implementing an interface property; Mutable makes
	// it a `var` (the interface declares a setter).
	Override bool
	Mutable  bool
}

func (x fieldVariable) Upper() string {
	return core.ToUpper(x.Name)
}

// The code which generates a statement inside a class, such as Name int `...`
func (x fieldVariable) Compile() string {
	sequence := []string{}

	if x.GoDoc != "" {
		sequence = append(sequence, x.GoDoc)
	}

	otherFlags := ""
	if x.ComputedType == "Any" {
		// AnySerializer (kotlin-include/anyserializer.kt) instead of a bare
		// @Contextual: @Contextual alone would require every caller to register a
		// SerializersModule for Any before they can even decode/encode this dto at
		// all, for which there's no one meaningful serializer to register - see
		// AnySerializer's own doc comment.
		otherFlags += " @Serializable(with = emikot.AnySerializer::class) "
	}

	if x.DefaultValue == kotlinAbsentValue {
		otherFlags += kotlinNeverEncodeDefault
	}

	defaultStatement := ""
	if x.DefaultValue != "" {
		defaultStatement = " = " + x.DefaultValue
	}

	keyword := "val"
	if x.Mutable {
		keyword = "var"
	}
	if x.Override {
		keyword = "override " + keyword
	}

	sequence = append(sequence, fmt.Sprintf(
		`@SerialName("%v") %v %v %v: %v %v`,
		core.ToLower(x.Name),
		otherFlags,
		keyword,
		core.ToLower(x.Name),
		x.ComputedType,
		defaultStatement,
	))

	return strings.Join(sequence, " ")
}

func renderField(
	field *core.EmiField,
	parentChain string,
	fieldDepth string,
	ctx core.MicroGenContext,
	rootClassName string,
	overrides map[string]bool,
) renderedField {
	computedType := goFieldTypeOnNestedClasses(field, parentChain, rootClassName)
	isFieldNullable := core.IsNullable(string(field.Type))

	GoDoc := NewGoDoc("  ")
	GoDoc.Add(field.Description)

	privateFieldToken := fieldVariable{
		Name:         field.PublicName(),
		GoDoc:        GoDoc.String(),
		IsNullable:   isFieldNullable,
		Type:         string(field.Type),
		ComputedType: computedType,
		IsNumeric:    core.IsNumericDataType(string(field.Type)),
		DefaultValue: KotlinSafeDefaultValue(field),
	}
	if mutable, ok := overrides[field.Name]; ok {
		privateFieldToken.Override = true
		privateFieldToken.Mutable = mutable
	}

	if field.Complex != "" {
		privateFieldToken.Type = "complex"

		// This means type is complex, can be instantiated.
		if strings.Contains(field.Complex, "+") {
			privateFieldToken.ComplexClass = strings.ReplaceAll(field.Complex, "+", "")
		}
	}

	// + needs to be cleaned.
	privateFieldToken.ComputedType = strings.ReplaceAll(privateFieldToken.ComputedType, "+", "")
	privateField := privateFieldToken.Compile()

	return renderedField{
		Name:         field.Name,
		Type:         string(field.Type),
		PrivateField: privateField,
	}
}

func renderFieldsShallow(
	fields []*core.EmiField,
	parentChain string,
	fieldDepth string,
	ctx core.MicroGenContext,
	goctx commonClassContext,
	overrides map[string]bool,
) []renderedField {
	out := make([]renderedField, 0, len(fields))
	for _, f := range fields {
		if f != nil {
			out = append(out, renderField(f, parentChain, fieldDepth, ctx, goctx.RootClassName, overrides))
		}
	}
	return out
}

func castDtoNameToCodeChunk(dtoName string) *core.CodeChunkCompiled {
	names := strings.Split(dtoName, "|")

	chunk := &core.CodeChunkCompiled{
		ActualScript:          []byte(""),
		Tokens:                []core.GeneratedScriptToken{},
		CodeChunkDependensies: []core.CodeChunkDependency{},
	}

	chunk.Tokens = append(chunk.Tokens,
		core.GeneratedScriptToken{Name: TOKEN_OBJ_CLASS, Value: dtoName},
		core.GeneratedScriptToken{Name: TOKEN_ROOT_CLASS, Value: dtoName},
	)

	for _, name := range names {
		directory, className := core.ParseDtoPath(strings.TrimSpace(name))

		chunk.CodeChunkDependensies = append(chunk.CodeChunkDependensies,
			core.CodeChunkDependency{
				Objects:  []string{className},
				Location: directory,
			},
		)
	}

	return chunk
}

var TOKEN_ROOT_CLASS = "root.class"
var TOKEN_OBJ_CLASS = "root.request.class"
