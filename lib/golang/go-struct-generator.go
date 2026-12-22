package golang

import (
	"bytes"
	"text/template"

	"github.com/torabian/emi/lib/core"
)

type StructGenerationParticles struct {
	MainClass  *core.CodeChunkCompiled
	CliHelpers *core.CodeChunkCompiled
}

// Generates a class with getters and setters.
func GoCommonStructGenerator(fields []*core.EmiField, ctx core.MicroGenContext, goctx GoCommonStructContext) (*StructGenerationParticles, error) {

	v := PrepareStruct(fields, ctx, goctx)

	const tmpl = `

{{ define "printClass" }}

{{ $item := index . 0 }}

{{ if $item.AliasOf }}
{{ $item.GoDoc }}
type {{ $item.FullClassName }} = {{ $item.AliasOf }}
{{ else }}
{{ $item.GoDoc }}
{{ $item.Signature  }} {
	{{ range $item.Fields }}
		{{ .PrivateField }}
	{{ end }}
}
{{ $item.BinaryCodec }}
{{ end }}

{{ range $item.SubClasses }}
	{{ template "printClass" (arr . ) }}
{{ end }}


{{ end }}
{{ range .renderedClasses }}
	{{ template "printClass" (arr . ) }}
{{ end }}
func (x *{{ .rootClass }}) Json() string {
	if x != nil {
		str, _ := json.MarshalIndent(x, "", "  ")
		return string(str)
	}
	return ""
}

  
`

	t := template.Must(template.New("action").Funcs(core.CommonMap).Parse(tmpl))

	// By default cli and gin is enabled. But we can disable them
	EnabledCli := !ctx.HasTag(SkipCli)
	EnabledGin := !ctx.HasTag(SkipGin)

	var buf bytes.Buffer
	if err := t.Execute(&buf, core.H{
		"renderedClasses": v.RenderedClasses,
		"rootClass":       core.ToUpper(goctx.RootClassName),
		"EnabledCli":      EnabledCli,
		"EnabledGin":      EnabledGin,
	}); err != nil {
		return nil, err
	}

	featureCode, featureDeps, err := appendGoDtoFeatures(GoDtoFeatureInput{
		ClassName: core.ToUpper(goctx.RootClassName),
		Fields:    fields,
		Context:   goctx,
		Emigo:     GetCommonFlags(ctx).Emigo,
	})
	if err != nil {
		return nil, err
	}
	buf.WriteString(featureCode)
	v.Res.CodeChunkDependensies = append(v.Res.CodeChunkDependensies, featureDeps...)

	result := buf.String()

	v.Res.ActualScript = []byte(result)
	v.Res.SuggestedFileName = goctx.RootClassName + ".go"

	cliContent, err := GoCommonStructGeneratorCli(fields, ctx, goctx)
	if err != nil {
		return nil, err
	}

	k := &StructGenerationParticles{
		MainClass: v.Res,
	}

	f := GetCommonFlags(ctx)

	includeEmiGo := DetectIfEmiGoIsUsed2(fields)

	// the binary methods (go-binary.go) of any struct of the tree: encoding/binary, emigo for the error and the
	// Nullable, math for a float
	usesBinary, usesMath, usesEncoding := goBinaryUsage(v.RenderedClasses)
	if usesBinary {
		includeEmiGo = true
		if usesEncoding {
			k.MainClass.CodeChunkDependensies = append(k.MainClass.CodeChunkDependensies, core.CodeChunkDependency{Location: "encoding/binary"})
		}
		if usesMath {
			k.MainClass.CodeChunkDependensies = append(k.MainClass.CodeChunkDependensies, core.CodeChunkDependency{Location: "math"})
		}
	}

	if includeEmiGo {
		k.MainClass.CodeChunkDependensies = append(k.MainClass.CodeChunkDependensies, core.CodeChunkDependency{
			Location: f.Emigo,
		})
	}

	splitCli := ctx.HasTag(SplitCli)
	if splitCli {
		k.CliHelpers = cliContent
	} else {
		v.Res.ActualScript = append(v.Res.ActualScript, cliContent.ActualScript...)
		v.Res.CodeChunkDependensies = append(v.Res.CodeChunkDependensies, cliContent.CodeChunkDependensies...)
	}

	return k, nil
}

// Generates a class with getters and setters.
func GoCommonStructGeneratorCli(fields []*core.EmiField, ctx core.MicroGenContext, goctx GoCommonStructContext) (*core.CodeChunkCompiled, error) {

	v := PrepareStruct(fields, ctx, goctx)

	const tmpl = `
{{ if .SplitCli }}
//go:build !wasm
{{ end }}

{{ define "printClass" }}

{{ $item := index . 0 }}
{{ $enabledCli := index . 1 }}

{{ if $enabledCli }}
func Get{{ $item.FullClassName }}CliFlags(prefix string) []emigo.CliFlag {

	return []emigo.CliFlag{
		{{ range $item.Fields }}
		{
			Name: prefix + "{{ .CliName }}",
			Type: "{{ .Type }}",
			{{ if eq .Type "object" }}
			Children: Get{{ $item.FullClassName }}{{upper .Name}}CliFlags("{{ .CliName }}-"),
			{{ end }}
			{{ if .Description }}
			Description: {{escapeBackTick .Description}},
			{{ end }}
		},
		{{ end }}
	}
}


{{ $item.CliCastFunction }} {
	data := {{ $item.FullClassName }}{}

	{{ range $item.Fields }}
		{{ if .CliCaptureStatement }}
			{{ .CliCaptureStatement}}
		{{ end }}
	{{ end }}

	return data
}
{{ end }}

{{ range $item.SubClasses }}
	{{ template "printClass" (arr . $enabledCli) }}
{{ end }}


{{ end }}
{{ range .renderedClasses }}
	{{ template "printClass" (arr . $.EnabledCli) }}
{{ end }}
  
`

	t := template.Must(template.New("action").Funcs(core.CommonMap).Parse(tmpl))

	// By default cli and gin is enabled. But we can disable them
	EnabledCli := !ctx.HasTag(SkipCli)
	EnabledGin := !ctx.HasTag(SkipGin)

	SplitCli := ctx.HasTag(SplitCli)

	var buf bytes.Buffer
	if err := t.Execute(&buf, core.H{
		"renderedClasses":    v.RenderedClasses,
		"emiRuntimeLocation": v.EmiLocation,
		"rootClass":          core.ToUpper(goctx.RootClassName),
		"EnabledCli":         EnabledCli,
		"EnabledGin":         EnabledGin,
		"SplitCli":           SplitCli,
	}); err != nil {
		return nil, err
	}

	result := buf.String()

	j := &core.CodeChunkCompiled{}

	f := GetCommonFlags(ctx)

	// The generated Get{Name}CliFlags/Cast{Name}FromCli pair above always references
	// emigo.CliFlag/emigo.CliCastable once cli generation is enabled, regardless of
	// whether the type has any fields (an empty dto still gets both functions, just
	// with empty bodies) - so the dependency must follow EnabledCli, not field count.
	if EnabledCli {
		j.CodeChunkDependensies = append(j.CodeChunkDependensies, core.CodeChunkDependency{
			Location: f.Emigo,
		})

		// CliCaptureStatement's complex-field branch (go-common-fields.go) emits
		// an `any(&data.X).(encoding.TextUnmarshaler)` type assertion directly
		// into this chunk's script, so the bare "encoding" import has to travel
		// with it here - not with the main struct chunk, which never references
		// encoding.TextUnmarshaler itself. See PrepareStruct in
		// go-struct-generator-common.go for the fuller explanation.
		// Likewise, a field whose type is provided by another go package makes
		// the generated Cast<Type>FromCli call be qualified (userdefs.CastXFromCli),
		// so that package's import must travel with the split-off *Cli.go file too.
		// PrepareStruct computes it for the main chunk, but v.Res is discarded here.
		for _, item := range CollectTargets(fields, goctx.RootClassName) {
			j.CodeChunkDependensies = append(j.CodeChunkDependensies, castDtoNameToCodeChunk(item).CodeChunkDependensies...)
		}

		if DetectIfComplexIsUsed(fields) {
			j.CodeChunkDependensies = append(j.CodeChunkDependensies, core.CodeChunkDependency{
				Location: "encoding",
			})
		}
	}

	j.ActualScript = []byte(result)
	j.SuggestedFileName = goctx.RootClassName + "Cli"
	j.SuggestedExtension = ".go"

	return j, nil
}

func goBinaryUsage(classes []goRenderedStruct) (usesBinary, usesMath, usesEncoding bool) {
	for _, c := range classes {
		if c.BinaryCodec != "" {
			usesBinary = true
			usesMath = usesMath || c.BinaryUsesMath
			usesEncoding = usesEncoding || c.BinaryUsesEncoding
		}
		b, m, e := goBinaryUsage(c.SubClasses)
		usesBinary = usesBinary || b
		usesMath = usesMath || m
		usesEncoding = usesEncoding || e
	}
	return
}
