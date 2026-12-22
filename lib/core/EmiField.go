package core

import "strings"

type EmiField struct {

	// Name of the field in camel case. Will be upper case automatically when necessary
	// Use names a field template (Emi.Templates.Fields) this field is built from. Every
	// property the template sets becomes this field's own, except the ones this field sets
	// itself, which win. Resolved during preprocessing and cleared afterwards.
	Use string `yaml:"use,omitempty" json:"use,omitempty" jsonschema:"description=Name of a field template (templates.fields) to build this field from. Properties set on this field override the template's."`

	Name string `yaml:"name,omitempty" json:"name,omitempty" jsonschema:"description=Name of the field in camel case. Will be upper case automatically when necessary"`

	// The field name apperance on the cli tools, such as --field-name. If empty, computed automatically
	CliName string `yaml:"cli,omitempty" json:"cli,omitempty" jsonschema:"description=The field name apperance on the cli tools, such as --field-name. If empty, computed automatically"`

	// Recommended field will be asked upon an interactive cli operation.
	Recommended bool `yaml:"recommended,omitempty" json:"recommended,omitempty" jsonschema:"description=Recommended field will be asked upon an interactive cli operation."`

	// Label is the short, human-facing name of the field (form labels, JSON schema titles).
	// Left empty, generators derive one from Name (firstName -> First Name). Like
	// Description it can be a plain string or a locale -> text map; Label carries the single
	// string generators use (the map's en entry, else its first locale alphabetically).
	Label string `yaml:"-" json:"label,omitempty" jsonschema:"oneof_type=string;object,description=Short human-facing name of the field. Either a plain string or a map of locale to text (en: ... pl: ...). Left empty the label is derived from the field name."`

	// Labels holds the locale -> text map when `label:` was written as a map (nil for a
	// plain string). See Label.
	Labels map[string]string `yaml:"-" json:"-"`

	// Description about the field for developers and generated documents.
	Description string `yaml:"-" json:"description,omitempty" jsonschema:"oneof_type=string;object,description=Description about the field for developers and generated documents. Either a plain string or a map of locale to text (en: ... pl: ...). Code generators use the en entry or else the first locale alphabetically."`

	// Descriptions holds the locale -> text map when `description:` was written as a map
	// (nil for a plain string). Description always carries the single string generators
	// use: the map's "en" entry, else its first locale alphabetically.
	Descriptions map[string]string `yaml:"-" json:"-"`

	// Type of the field based on Emi types.
	Type FieldType `yaml:"type,omitempty" json:"type,omitempty" jsonschema:"enum=array,enum=_list,enum=map?,enum=map,enum=slice,enum=one,enum=class,enum=collection,enum=object,enum=enum,enum=string,enum=bool,enum=int,enum=int32,enum=int64,enum=float32,enum=float64,enum=array?,enum=_list?,enum=slice?,enum=one?,enum=class?,enum=collection?,enum=object?,enum=enum?,enum=string?,enum=bool?,enum=int?,enum=int32?,enum=int64?,enum=float32?,enum=float64?,enum=any,enum=complex,enum=complex?,description=Type of the field based on Emi types."`

	// In case of type map this is the map key type, can be a primitive.
	MapKeyOf string `yaml:"mapKeyOf,omitempty" json:"mapKeyOf,omitempty" jsonschema:"enum=string,enum=int,enum=any,description=In case of type map this is the map key type, can be a primitive."`

	// In case of type map this is the map pair type, can be a primitive.
	MapPairOf string `yaml:"mapPairOf,omitempty" json:"mapPairOf,omitempty" jsonschema:"enum=string,enum=int,enum=any,enum=object,enum=slice,description=In case of type map this is the map key type, can be a primitive."`

	// Primitive type in golang when type: slice is set
	Primitive string `yaml:"primitive,omitempty" json:"primitive,omitempty" jsonschema:"enum=string,enum=bool,enum=int,enum=int32,enum=int64,enum=float32,enum=float64,enum=bytes,description=The primitve that is allowed for the slice is limited to following values"`

	// The entity in golang which will be operated on in case of type: one or type: collection
	Target string `yaml:"target,omitempty" json:"target,omitempty" jsonschema:"description=The entity in golang which will be operated on in case of type: one or type: collection"`

	// Default value of the field which will be added to the meta tags
	Default interface{} `yaml:"default,omitempty" json:"default,omitempty" jsonschema:"description=Default value of the field which will be added to the meta tags"`

	// When using one or collection types you need to set the module name here to import that in generated go file.
	Module string `yaml:"module,omitempty" json:"module,omitempty" jsonschema:"description=When using one or collection types you need to set the module name here to import tha"`

	// The go project module of the important target for one or collection fields if its from external library
	Provider string `yaml:"provider,omitempty" json:"provider,omitempty" jsonschema:"description=The go project module of the important target for one or collection fields if its from exte"`

	// You can set an alias for the provider so the import will be done using that name instead of auto detection. Useful ingolang implementation.
	ProviderAlias string `yaml:"providerAlias,omitempty" json:"providerAlias,omitempty" jsonschema:"description=You can set an alias for the provider so the import will be done using that name instead of auto detection. Useful ingolang implementation."`

	// JsProvider is Provider's JS/TS counterpart, for one/one?/collection/
	// collection? fields whose target lives in another module's own js
	// output directory. Go has real cross-package imports (Provider is a Go
	// import path), but the js/ts compiler has no equivalent notion of
	// "another module's output location" to resolve target/module against -
	// left unset, it assumes the target is a sibling file in the current
	// dto's own output directory ("./<Target>"), which is only ever true for
	// a same-module reference. Set this to the full import path *including
	// the target's own class name* (e.g.
	// "@/modules/musicalwork/musicalWork/sdk/MusicalWorkDto" - the same
	// path/alias convention this project's own hand-written TS already
	// imports it by) for a genuinely cross-module target, and the generated
	// class imports it from there instead of assuming a local copy exists.
	JsProvider string `yaml:"jsProvider,omitempty" json:"jsProvider,omitempty" jsonschema:"description=Full JS/TS import path (including the target's own class name) for a one/one?/collection/collection? field whose target lives in another module's js output directory - see Provider's own doc comment for the Go equivalent this fills the gap for."`

	// List of enum values in case of enum type for the field. Check EmiEnumInline for more details how to define them.
	OfType []*EmiEnumInline `yaml:"of,omitempty" json:"of,omitempty" jsonschema:"description=List of enum values in case of enum type for the field. Check EmiEnumInline for more d"`

	// In case of complex data type, it would be using this as class or struct name
	Complex string `yaml:"complex,omitempty" json:"complex,omitempty" jsonschema:"description=In case of complex data type, it would be using this as class or struct name"`

	// On the json type this field will generate necessary code to cast it into different dtos
	Matches []*EmiFieldMatch `yaml:"matches,omitempty" json:"matches,omitempty" jsonschema:"description=On the json type this field will generate necessary code to cast it into different dtos"`

	// For types such as array or object children fields can be defined and will separate struct with name prefixed to parent
	Fields []*EmiField `yaml:"fields,omitempty" json:"fields,omitempty" jsonschema:"description=For types such as array or object children fields can be defined and will separate struct with name prefixed to parent"`

	// Tags are key/pair values which might be useful in some languages - such as golang. There you can specifiy extra tags for language.
	Tags map[string]string `yaml:"tags,omitempty" json:"tags,omitempty" jsonschema:"description=Tags are key/pair values which might be useful in some languages - such as golang. There you can specifiy extra tags for language."`

	// Features say what the value is (see RegisterFieldFeature); each compiler decides what to generate for them.
	Features []EmiFieldFeature `yaml:"features,omitempty" json:"features,omitempty" jsonschema:"description=What is special about the value. A name or one name with its parameters. Which names exist depends on the compiler."`
}

func (x *EmiField) PublicName() string {
	return ToUpper(x.Name)
}
func (x *EmiField) PrivateName() string {
	return x.Name
}

func (x *EmiField) GetType() FieldType {
	return x.Type
}

func (x *EmiField) GetModule() string {
	return x.Module
}

func (x *EmiField) GetTarget() string {
	return x.Target
}

func (x *EmiField) GetPrimitive() string {
	return x.Primitive
}

func (x *EmiField) GetName() string {
	return x.Name
}

func (x *EmiField) GetComplex() string {
	return x.Complex
}

func (x *EmiField) HasChildren() bool {
	return len(x.Fields) > 0
}

func (x *EmiField) GetFields() []*EmiField {
	return x.Fields
}

func (x *EmiField) GetCliShort() string {
	return ""
}

func (x *EmiField) GetCliName() string {
	if x.CliName != "" {
		return x.CliName
	}
	return strings.ReplaceAll(ToSnakeCase((x.Name)), "_", "-")
}

func (x *EmiField) GetDescription() string {
	return x.Description
}

func (x *EmiField) GetTags() map[string]string {
	return x.Tags
}

func (x *EmiField) GetMapKeyType() string {
	return x.MapKeyOf
}

func (x *EmiField) GetMapValueType() string {
	return x.MapPairOf
}
