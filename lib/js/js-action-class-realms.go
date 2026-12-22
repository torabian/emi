package js

// Combines multiple parts of an EmiAction definition into a single file and generates
// the webrequestX based class for communication

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/torabian/emi/lib/core"
)

type jsActionRealms struct {
	ActionName           string
	HttpMethod           string
	UseQueryFunction     *core.CodeChunkCompiled
	ReactQueryOptions    *core.CodeChunkCompiled
	PathParameter        *core.CodeChunkCompiled
	OptionsType          *core.CodeChunkCompiled
	FetchMetaClass       *core.CodeChunkCompiled
	RequestClass         *core.CodeChunkCompiled
	ResponseClass        *core.CodeChunkCompiled
	QueryStringClass     *core.CodeChunkCompiled
	RequestHeadersClass  *core.CodeChunkCompiled
	ResponseHeadersClass *core.CodeChunkCompiled
	Fetchctx             fetchStaticFunctionContext
}

func JsActionManifestRealms(
	action core.EmiRpcAction,
	ctx core.MicroGenContext,
	complexes []RecognizedComplex,

) (*jsActionRealms, []core.CodeChunkDependency, error) {
	deps := []core.CodeChunkDependency{}
	actionRealms := jsActionRealms{
		ActionName: core.ToUpper(core.NormaliseKey(action.GetName())),
		HttpMethod: action.MethodUpper(),
	}
	isTypeScript := ctx.HasTag(Typescript)

	if action.HasRequestHeaders() {
		reqheaderctx := jsHeaderClassContext{
			ClassName: fmt.Sprintf("%vReqHeaders", actionRealms.ActionName),
		}

		reqheaderctx.Columns = action.GetRequestHeaders()

		requestHeader, err := JsHeaderClass(reqheaderctx, ctx)
		if err != nil {
			return nil, nil, err
		}

		if requestHeader != nil {
			deps = append(deps, requestHeader.CodeChunkDependensies...)
			actionRealms.RequestHeadersClass = requestHeader
		}

	}

	if action.HasResponseHeaders() {

		resheaderctx := jsHeaderClassContext{
			ClassName: fmt.Sprintf("%vResHeaders", actionRealms.ActionName),
		}

		if action.HasResponseHeaders() {
			resheaderctx.Columns = action.GetResponseHeaders()
		}
		responseHeader, err := JsHeaderClass(resheaderctx, ctx)
		if err != nil {
			return nil, nil, err
		}

		if responseHeader != nil {
			deps = append(deps, responseHeader.CodeChunkDependensies...)
			actionRealms.ResponseHeadersClass = responseHeader
		}
	}

	if isTypeScript {

		// Header is the http headers, extending the Headers class from standard javascript
		pathParameter, err := JsActionPathParams(action)
		if err != nil {
			return nil, nil, err
		}

		if pathParameter != nil {
			deps = append(deps, pathParameter.CodeChunkDependensies...)
			actionRealms.PathParameter = pathParameter
		}
	}

	// Options type, the type which defines how many different things can go
	// into this request.
	optionsctx := jsActionOptionsContext{
		ActionName:  actionRealms.ActionName,
		QsClassName: "URLSearchParams",
	}

	if len(action.GetQuery()) > 0 {

		qs, err := JsActionQsClass(action, ctx)
		if err != nil {
			return nil, nil, err
		}

		if qs != nil {
			deps = append(deps, qs.CodeChunkDependensies...)
			actionRealms.QueryStringClass = qs
			token := findTokenByName(qs.Tokens, TOKEN_ROOT_CLASS)
			if token != nil {
				optionsctx.QsClassName = token.Value
			}
		}
	}

	if actionRealms.PathParameter != nil {
		token := findTokenByName(actionRealms.PathParameter.Tokens, TOKEN_ROOT_CLASS)
		if token != nil {
			optionsctx.ParamsTypeName = token.Value
		}
	}

	if actionRealms.RequestHeadersClass != nil {
		token := findTokenByName(actionRealms.RequestHeadersClass.Tokens, TOKEN_ROOT_CLASS)
		if token != nil {
			optionsctx.RequestHeadersClassName = token.Value
		}
	}

	if actionRealms.ResponseHeadersClass != nil {
		token := findTokenByName(actionRealms.ResponseHeadersClass.Tokens, TOKEN_ROOT_CLASS)
		if token != nil {
			optionsctx.ResponseHeadersClassName = token.Value
		}
	}

	if isTypeScript {
		optionsType, err := TsActionOptionsTypeHelper(optionsctx, ctx)
		if err != nil {
			return nil, nil, err
		}
		deps = append(deps, optionsType.CodeChunkDependensies...)
		actionRealms.OptionsType = optionsType

	}

	// Action request (in)
	if action.HasRequestFields() {
		fields, err := JsCommonObjectGenerator(action.GetRequestFields(), ctx, JsCommonObjectContext{
			RootClassName:       actionRealms.ActionName + "Req",
			RecognizedComplexes: complexes,
			Binary:              true,
		})

		if err != nil {
			return nil, nil, err
		}

		deps = append(deps, fields.CodeChunkDependensies...)
		actionRealms.RequestClass = fields
	} else if action.HasRequestDto() {
		actionRealms.RequestClass = castDtoNameToCodeChunk(action.GetRequestDto(), ctx.HasTag(Typescript))
		deps = append(deps, actionRealms.RequestClass.CodeChunkDependensies...)
	}

	// Action response (out)
	if action.HasResponseFields() {
		outClassName := actionRealms.ActionName + "Res"
		fields, err := JsCommonObjectGenerator(action.GetResponseFields(), ctx, JsCommonObjectContext{
			RootClassName:       outClassName,
			RecognizedComplexes: complexes,
			Binary:              true,
		})
		if err != nil {
			return nil, nil, err
		}
		deps = append(deps, fields.CodeChunkDependensies...)
		actionRealms.ResponseClass = fields
	} else if action.HasResponseDto() {
		actionRealms.ResponseClass = castDtoNameToCodeChunk(action.GetResponseDto(), ctx.HasTag(Typescript))
		deps = append(deps, actionRealms.ResponseClass.CodeChunkDependensies...)
	}

	if actionRealms.ResponseClass != nil && action.GetResponseEnvelopeClass() != "" {
		actionRealms.ResponseClass.Tokens = append(actionRealms.ResponseClass.Tokens, core.GeneratedScriptToken{
			Name:  TOKEN_RESPONSE_ENVELOPE,
			Value: action.GetResponseEnvelopeClass(),
		})

		deps = append(deps, core.CodeChunkDependency{
			Objects:  []string{action.GetResponseEnvelopeClass()},
			Location: getSdkAwareLocation(ctx, INTERNAL_SDK_ENVELOPES_LOCATION, ""),
		})
	}

	fetch, fetchctx, err := JsActionFetchAndMetaData(action, actionRealms, ctx)
	if err != nil {
		return nil, nil, err
	}
	deps = append(deps, fetch.CodeChunkDependensies...)
	actionRealms.FetchMetaClass = fetch
	actionRealms.Fetchctx = fetchctx

	return &actionRealms, deps, nil
}

func parseDtoPath(input string) (path string, className string) {
	if input == "" {
		return "./", ""
	}

	// normalize slashes
	input = filepath.ToSlash(input)

	dir := filepath.Dir(input)
	base := filepath.Base(input)

	if dir == "." {
		path = "./" + base
	} else {
		path = filepath.ToSlash(filepath.Join(dir, base))
		// Join cleans a leading "./" away, which turns a relative sibling-folder
		// import into a bare package specifier.
		if strings.HasPrefix(input, "./") {
			path = "./" + path
		}
	}

	className = base
	return
}

// isTypeScript gates the plain-type companion import - see
// entityTargetToCodeChunk's own doc comment for why plain JS output must
// never get it (the inline `import { type X }` marker isn't valid grammar
// there at all, even to a bundler just parsing the file as JavaScript).
func castDtoNameToCodeChunk(dtoName string, isTypeScript bool) *core.CodeChunkCompiled {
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

	// --tags no-class (js-tokens.go's TOKEN_TYPEDEF_NAME doc comment): best-
	// effort mirror of the referenced dto's own standalone type name, assuming
	// it follows the same "XDto" -> "XDtoType" convention every dto compiled by
	// this same package uses (js-common-object-types.go/js-common-object-jsdoc.go).
	typedefNames := make([]string, 0, len(names))
	for _, name := range names {
		typedefNames = append(typedefNames, strings.TrimSpace(name)+"Type")
	}
	chunk.Tokens = append(chunk.Tokens,
		core.GeneratedScriptToken{Name: TOKEN_TYPEDEF_NAME, Value: strings.Join(typedefNames, "|")},
	)

	for _, name := range names {
		directory, className := parseDtoPath(strings.TrimSpace(name))

		objects := []string{className}
		if isTypeScript {
			// The class's own plain-type companion (className+"Type", the same
			// name TOKEN_TYPEDEF_NAME above already assumes exists) - backs that
			// assumption with a real import, so a one/collection field
			// referencing this dto (tsTargetTypeName, js-common-object-types.go)
			// resolves <className>Type instead of a dangling reference. "type "
			// is the existing inline type-only-import marker (see
			// CombineImportsJsWorld) - required once a consuming tsconfig turns
			// on verbatimModuleSyntax, not just cosmetic. Skipped entirely for
			// plain JS output: that marker isn't valid JavaScript grammar at
			// all, and there's no plain type to import there anyway.
			objects = append(objects, "type "+className+"Type")
		}

		chunk.CodeChunkDependensies = append(chunk.CodeChunkDependensies,
			core.CodeChunkDependency{
				Objects:  objects,
				Location: directory,
			},
		)
	}

	return chunk
}
