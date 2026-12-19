package golang

import (
	"fmt"
	"slices"
	"strings"

	"github.com/torabian/emi/lib/core"
)

type RecognizedComplex struct {
	Symbol string

	ImportLocation string

	// Useful on languages such as golang or java
	Namespace string
}

type goRenderedStruct struct {
	// AliasOf, when set, renders `type <FullClassName> = <AliasOf>` instead of a struct.
	AliasOf string

	ClassName       string
	Fields          []goRenderedField
	LateInitFields  []goRenderedField
	Signature       string
	GoDoc           string
	SubClasses      []goRenderedStruct
	ClassTypePath   string
	FullClassName   string
	ClassNamePath   string
	CliCastFunction string

	// BinaryCodec: the emi binary methods of the struct (go-binary.go), "" when its fields can not be encoded so
	// or binary is off. BinaryUsesMath / BinaryUsesEncoding: they need the math / encoding/binary package.
	BinaryCodec        string
	BinaryUsesMath     bool
	BinaryUsesEncoding bool
}

// Is is a bit weird function I am adding to capture type.
// basically, Name.Object.Item will become NameType.ObjectType.ItemType
func treeAsType(treeLocation string) string {
	parts := strings.Split(treeLocation, ".")
	for i, p := range parts {
		parts[i] = p + "Type"
	}
	return strings.Join(parts, ".")
}

type GoCommonStructContext struct {

	// The class name which will be used to generate nested classes,
	// in case of array or object
	RootClassName string

	// List of allowed complexes type to be used on fields
	RecognizedComplexes []RecognizedComplex

	// the package location of the emi runtime.
	// If the project wants to copy that and override we use this
	EmiLocation string

	// Aliases makes a nested class render as a type alias instead of a struct: the key
	// is the class's own generated name (e.g. ClothDtoContent), the value the type it
	// aliases (e.g. TitlableContent). Used for the nested types of a field that comes from
	// an interface - the interface declares the struct once, and every implementer's
	// nested type is an alias of it, so the accessor of the interface returns one type.
	Aliases map[string]string

	// Binary gives the structs made of numbers, booleans, strings and objects the emi binary encoding (go-binary.go), unless the
	// no-binary tag is set. Set for dtos and action bodies.
	Binary bool
}

func goRenderStructs(fields []*core.EmiField, className, treeLocation string, fieldDepth string, prefixName string, ctx core.MicroGenContext, goctx GoCommonStructContext) []goRenderedStruct {
	GoDoc := NewGoDoc("  ").Add(fmt.Sprintf("The base class definition for %v", core.ToLower(className)))
	signature := fmt.Sprintf("type %v struct", prefixName)

	fieldsRendered := goRenderFieldsShallow(fields, treeLocation, goctx)

	currentClass := goRenderedStruct{
		ClassName:       core.ToUpper(className),
		Fields:          fieldsRendered,
		ClassNamePath:   treeLocation,
		CliCastFunction: fmt.Sprintf("func Cast%vFromCli(c emigo.CliCastable) %v", prefixName, prefixName),
		ClassTypePath:   treeAsType(treeLocation),
		GoDoc:           GoDoc.String(),
		FullClassName:   prefixName,
		Signature:       signature,
	}

	if target, ok := goctx.Aliases[prefixName]; ok {
		currentClass.AliasOf = target
	}

	if goctx.Binary && !ctx.HasTag(NoBinary) && currentClass.AliasOf == "" {
		currentClass.BinaryCodec, currentClass.BinaryUsesMath, currentClass.BinaryUsesEncoding = renderGoBinary(prefixName, fields, goctx.Aliases)
	}

	for _, f := range fields {
		// some fields, will need to generate inner structs
		hasInnerStruct := f.Type == core.FieldTypeObject || f.Type == core.FieldTypeObjectNullable || f.Type == core.FieldTypeArray || f.Type == core.FieldTypeArrayNullable

		// also, map, can have a struct, if the fields are available, and valueOf is not defined.
		if (f.Type == core.FieldTypeMap || f.Type == core.FieldTypeMapNullable) && (f.MapPairOf == "" || f.MapPairOf == "slice" || f.MapPairOf == "object") && len(f.Fields) > 0 {
			hasInnerStruct = true
		}

		// _list/_list? are target-driven, not name-guessed (see
		// goFieldTypeOnNestedClasses) - they only get an inner struct generated for
		// them when fields are actually supplied alongside a target (the entity
		// generator's own array-to-list conversion does exactly this, see
		// ApplyEntityGormTags in go-entity-gorm.go); plain _list/_list? usage with no
		// fields (the normal case - just reference an existing target type) generates
		// nothing extra.
		if (f.Type == core.FieldTypeList || f.Type == core.FieldTypeListNullable) && len(f.Fields) > 0 {
			hasInnerStruct = true
		}

		if f != nil && (hasInnerStruct) {
			childName := core.ToUpper(f.Name)
			newDepth := fieldDepth + f.Name
			if fieldDepth == "" {
				newDepth = f.Name
			}
			currentClass.SubClasses = append(currentClass.SubClasses, goRenderStructs(f.Fields, childName, treeLocation+childName, newDepth, prefixName+childName, ctx, goctx)...)
		}
	}

	return []goRenderedStruct{currentClass}
}

func CollectComplexClasses(fields []*core.EmiField) []string {
	var result []string

	var walk func(f []*core.EmiField)
	walk = func(f []*core.EmiField) {
		for _, field := range f {
			if field == nil {
				continue
			}

			if field.Complex != "" && core.IsComplexFieldType(field.Type) {
				result = append(result, strings.ReplaceAll(field.Complex, "+", ""))
			}
			if len(field.Fields) > 0 {
				walk(field.Fields)
			}
		}
	}

	walk(fields)
	return result
}

// Detects if inside fields, complex type has been used.
func DetectIfComplexIsUsed(fields []*core.EmiField) bool {
	var result bool

	var walk func(f []*core.EmiField)
	walk = func(f []*core.EmiField) {
		for _, field := range f {
			if field == nil {
				continue
			}

			if field.Complex != "" && core.IsComplexFieldType(field.Type) {
				result = true
			}

			if !result {
				if len(field.Fields) > 0 {
					walk(field.Fields)
				}
			}
		}
	}

	walk(fields)
	return result
}

func DetectIfEmiGoIsUsed(fields []*core.EmiField) bool {

	// As of recent changes, since we are having cli tools,
	// always emigo is included, it seems.

	/// As a recent change, always emi go is used, because even empty dto has import.
	return true
	// if len(fields) > 0 {
	// 	return true
	// }

	var result bool = false

	var walk func(f []*core.EmiField)
	walk = func(f []*core.EmiField) {
		for _, field := range f {
			if field == nil {
				continue
			}

			// At least in this case, a nullable value has been used.
			if strings.Contains(string(field.Type), "?") {
				result = true
				break
			}
			if len(field.Fields) > 0 {
				walk(field.Fields)
			}
		}
	}

	walk(fields)
	return result
}
func DetectIfEmiGoIsUsed2(fields []*core.EmiField) bool {

	var result bool = false

	var walk func(f []*core.EmiField)
	walk = func(f []*core.EmiField) {
		for _, field := range f {
			if field == nil {
				continue
			}

			// At least in this case, a nullable value has been used.
			if slices.Contains(
				[]core.FieldType{
					core.FieldTypeOne,
					core.FieldTypeArray,
					core.FieldTypeCollection,
				},
				field.Type,
			) || strings.Contains(string(field.Type), "?") {
				result = true
				break
			}
			if len(field.Fields) > 0 {
				walk(field.Fields)
			}
		}
	}

	walk(fields)
	return result
}

func findComplexGlobalDefinition(complexName string, goctx GoCommonStructContext) *RecognizedComplex {

	for _, item := range goctx.RecognizedComplexes {
		if item.Symbol == complexName {
			return &item
		}
	}

	return nil
}

func findComplexLocation(complexName string, goctx GoCommonStructContext) string {

	for _, item := range goctx.RecognizedComplexes {
		if item.Symbol == complexName {
			return item.ImportLocation
		}
	}

	// If no location, then basically skip it.
	return ""
}

// In golang, only if the external package name is required we collect target.
// By default, the target is supposed to be inside the same package.
func CollectTargets(fields []*core.EmiField, currentName string) []string {
	var result []string

	var walk func(f []*core.EmiField)
	walk = func(f []*core.EmiField) {
		for _, field := range f {
			if field == nil {
				continue
			}

			if field.Provider != "" {
				if field.Provider != currentName {
					provider := field.Provider
					if field.Module != "" {
						provider = field.Module + " " + field.Provider
					}
					result = append(result, provider)
				}
			}

			if len(field.Fields) > 0 {
				walk(field.Fields)
			}
		}
	}

	walk(fields)
	return result
}

func goPrimitiveDetect(fieldType string) string {
	prefix := "emigo."
	switch fieldType {

	case "string", "text", "html", "enum":
		return "string"
	case "string?", "text?", "html?", "enum?":
		return prefix + "Nullable[string]"
	case "int64", "int32", "int", "float64", "float32", "bool", "uint", "uint32", "uint64", "uint8", "uint16":
		return string(fieldType)
	case "int64?", "int32?", "int?", "float64?", "float32?", "bool?", "uint?", "uint32?", "uint64?", "uint8?", "uint16?":
		return prefix + "Nullable[" + strings.ReplaceAll(core.ToLower(string(fieldType)), "?", "") + "]"
	}

	return ""
}

var SELF_FIELD = "self@"

func getSelfReferencingField(fieldTaret string, parentChain string) (bool, string) {
	if !strings.HasPrefix(fieldTaret, SELF_FIELD) {
		return false, ""
	}

	return true, strings.ReplaceAll(fieldTaret, SELF_FIELD, strings.Split(parentChain, ".")[0])
}

func goListAndObjectTypes(field fieldLike, parentChain string, prefix string) string {

	// prefix := "emigo."
	switch field.GetType() {

	case core.FieldTypeMap, core.FieldTypeMapNullable:

		keyType := "any"
		pairType := "any"

		if field.GetMapKeyType() != "" {
			keyType = field.GetMapKeyType()
		}

		// When a map has struct or array, this handles it.
		if (field.GetMapValueType() == "" || field.GetMapValueType() == "object" || field.GetMapValueType() == "slice") && field.HasChildren() {

			pairType = prefix

			if field.GetMapValueType() == "slice" {
				pairType = "[]" + pairType
			}

		} else {
			pairType = field.GetMapValueType()

		}

		return fmt.Sprintf("map[%v]%v", keyType, pairType)

	case core.FieldTypeOne, core.FieldTypeOneNullable:
		target := field.GetTarget()

		wrapper := "emigo.One"
		if field.GetType() == core.FieldTypeOneNullable {
			wrapper = "emigo.OneNullable"
		}

		isSelf, value := getSelfReferencingField(target, parentChain)
		if isSelf {
			target = value
		}

		if field.GetModule() != "" {
			return fmt.Sprintf("%v[%v]", wrapper, field.GetModule()+"."+target)

		}
		return fmt.Sprintf("%v[%v]", wrapper, target)

	case core.FieldTypeArray:
		return field.PublicName()
	case core.FieldTypeCollection, core.FieldTypeCollectionNullable:
		target := field.GetTarget()

		klass := "emigo.Collection"
		if field.GetType() == core.FieldTypeCollectionNullable {
			klass = "emigo.CollectionNullable"
		}

		isSelf, value := getSelfReferencingField(target, parentChain)
		if isSelf {
			target = value
		}

		finalValue := klass + "[" + target + "]"

		if field.GetModule() != "" {
			finalValue = klass + "[" + field.GetModule() + "." + target + "]"
		}

		return finalValue
	case core.FieldTypeSlice:
		return "[]" + DefaultIfEmpty(goPrimitiveDetect(field.GetPrimitive()), "interface{}")
	case core.FieldTypeSliceNullable:
		return "[]" + DefaultIfEmpty(goPrimitiveDetect(field.GetPrimitive()), "interface{}")
	case core.FieldTypeObject:
		return field.PublicName()
	default:
		return "interface{}"
	}
}

func DefaultIfEmpty(value string, defaultV string) string {
	if value == "" {
		return defaultV
	}

	return value
}

// Computed nullable fields are in Golang those, which have their own special
// Nullable wrapper. Means, CollectionNullable, OneNullable, and so on.
// These do not need to be wrapped with Nullable Generric, because they have more logic
// and it's better off to use them directly.
func IsComputedNullable(fieldType core.FieldType) bool {

	if fieldType == core.FieldTypeCollectionNullable || fieldType == core.FieldTypeOneNullable || fieldType == core.FieldTypeArrayNullable {
		return true
	}

	return false
}

func goComputedField(field fieldLike, parentChain string, prefix string) string {

	if goprimitive := goPrimitiveDetect(string(field.GetType())); goprimitive != "" {
		return goprimitive
	}

	if computedType := goListAndObjectTypes(field, parentChain, prefix); computedType != "" {
		if core.IsNullable(string(field.GetType())) && !IsComputedNullable(field.GetType()) {
			return fmt.Sprintf("emigo.Nullable[%v]", computedType)
		} else {
			return computedType
		}
	}

	return "interface{}"
}

func goFieldTypeOnNestedClasses(
	field fieldLike,
	parentChain string,
	goctx GoCommonStructContext,
) string {
	if field == nil {
		return ""
	}
	prefix := core.ToUpper(parentChain) + core.ToUpper(field.GetName())
	switch field.GetType() {
	case core.FieldTypeComplex, core.FieldTypeComplexNullable:

		globalDef := findComplexGlobalDefinition(field.GetComplex(), goctx)
		if globalDef != nil && globalDef.Namespace != "" {
			return fmt.Sprintf("%v.%v", globalDef.Namespace, field.GetComplex())
		}

		return fmt.Sprintf(" %v", field.GetComplex())
	case core.FieldTypeObject:
		return fmt.Sprintf(" %v", prefix)
	case core.FieldTypeArray:
		return fmt.Sprintf("emigo.Array[%v]", prefix)
	case core.FieldTypeArrayNullable:
		return fmt.Sprintf("emigo.ArrayNullable[%v]", prefix)
	case core.FieldTypeList, core.FieldTypeListNullable:
		// Golang-only, deliberately not wrapped in emigo.Array/ArrayNullable: a plain
		// slice is exactly the shape gorm's own reflection-based schema builder
		// requires to recognize a has-many association directly - no gorm:"-", no
		// hidden shadow field needed.
		//
		// Unlike array/array?, _list/_list? use field.GetTarget() directly - the same
		// existing-type reference collection/one already use - rather than guessing a
		// name from the field/prefix chain: a plain slice has no Operation wrapper to
		// carry caller-supplied item data, so there's no reason for it to auto-generate
		// its own child struct the way array does. No target at all means there's
		// nothing to reference, so it falls back to interface{}.
		//
		// _list -> []*Target (a real has-many, matching every other relation's
		// pointer-slice Row-sibling convention elsewhere in this codebase); _list? ->
		// []Target (plain values, no pointer indirection) - the two exist as distinct
		// shapes for whichever a given association actually needs, not as a
		// required/optional pair the way every other "?" suffix in this schema is.
		if field.GetTarget() == "" {
			return "interface{}"
		}
		// Cross-module target (field.GetModule() set) needs the same
		// field.GetModule()+"."+target qualification the FieldTypeOne/OneNullable
		// case above already applies to its dto-side rendering - otherwise the
		// bare target name resolves (if at all) to a same-named type in the
		// current package rather than the intended one in another module, or
		// fails to compile outright when no such type exists locally.
		target := field.GetTarget()
		if field.GetModule() != "" {
			target = field.GetModule() + "." + target
		}
		if field.GetType() == core.FieldTypeListNullable {
			return fmt.Sprintf("[]%v", target)
		}
		return fmt.Sprintf("[]*%v", target)
	case core.FieldTypeClass, core.FieldTypeClassNullable:
		// Golang-only, deliberately not wrapped in emigo.One/OneNullable: a plain
		// struct/pointer is exactly the shape gorm's own reflection-based schema
		// builder requires to recognize a belongs-to association directly - no
		// gorm:"-", no hidden {field}Row shadow field (the {field}Id FK column
		// sibling still exists - see ApplyEntityGormTags - a belongs-to always needs
		// a real scalar FK column of its own, wrapper or not).
		//
		// Uses field.GetTarget() directly, same as one/one? already do - no target at
		// all means there's nothing to reference, so it falls back to interface{}.
		//
		// class -> *Target (a real belongs-to, matching every other relation's
		// pointer Row-sibling convention elsewhere in this codebase); class? ->
		// Target (a plain value, no pointer indirection) - the two exist as distinct
		// shapes for whichever a given association actually needs, not as a
		// required/optional pair the way every other "?" suffix in this schema is.
		if field.GetTarget() == "" {
			return "interface{}"
		}
		// Same cross-module qualification as the _list/_list? case above (and as
		// FieldTypeOne/OneNullable's own dto-side rendering already does) - a
		// class/class? field converted from one/one? by ApplyEntityGormTags must
		// still resolve to the other module's type, not a same-named local one.
		target := field.GetTarget()
		if field.GetModule() != "" {
			target = field.GetModule() + "." + target
		}
		if field.GetType() == core.FieldTypeClassNullable {
			return target
		}
		return fmt.Sprintf("*%v", target)
	case core.FieldTypeObjectNullable:
		return fmt.Sprintf("emigo.Nullable[%v]", prefix)
	default:
		return goComputedField(field, goctx.RootClassName, prefix)
	}
}

type prepareStructInfo struct {
	EmiLocation     string
	Res             *core.CodeChunkCompiled
	RenderedClasses []goRenderedStruct
}

func PrepareStruct(fields []*core.EmiField, ctx core.MicroGenContext, goctx GoCommonStructContext) prepareStructInfo {

	res := &core.CodeChunkCompiled{
		CodeChunkDependensies: []core.CodeChunkDependency{
			{
				Location: "encoding/json",
			},
		},
	}

	// NOTE: the bare "encoding" package (for encoding.TextUnmarshaler) is *not*
	// added here. Its only real usage is CliCaptureStatement's complex-field
	// branch (go-common-fields.go), which lives exclusively in the CLI chunk
	// built by GoCommonStructGeneratorCli. Adding it unconditionally to every
	// PrepareStruct caller - including the main struct chunk, which never
	// references encoding.TextUnmarshaler itself - is what let split-cli
	// separate the import from its usage: the main file kept the (now unused)
	// import while the split-off *Cli.go file, which actually needs it, was
	// built from a discarded PrepareStruct() result and never got it. See
	// GoCommonStructGeneratorCli for where this dependency is now added.

	usedComplexes := CollectComplexClasses(fields)
	for _, item := range usedComplexes {

		location := findComplexLocation(item, goctx)
		if location == "" {
			continue
		}

		res.CodeChunkDependensies = append(res.CodeChunkDependensies, core.CodeChunkDependency{
			Objects:  []string{},
			Location: location,
		})
	}

	// For golang actually, the core collect target doesn't work
	collectTargets := CollectTargets(fields, goctx.RootClassName)

	for _, item := range collectTargets {
		m := castDtoNameToCodeChunk(item)
		res.CodeChunkDependensies = append(res.CodeChunkDependensies, m.CodeChunkDependensies...)
	}

	renderedClasses := goRenderStructs(fields, goctx.RootClassName, goctx.RootClassName, "", core.ToUpper(goctx.RootClassName), ctx, goctx)
	if len(renderedClasses) > 0 {
		res.Tokens = append(res.Tokens, core.GeneratedScriptToken{Name: TOKEN_ROOT_CLASS, Value: renderedClasses[0].ClassName})
		res.Tokens = append(res.Tokens, core.GeneratedScriptToken{Name: TOKEN_OBJ_CLASS, Value: renderedClasses[0].ClassName})
	}

	return prepareStructInfo{
		Res:             res,
		RenderedClasses: renderedClasses,
	}
}
