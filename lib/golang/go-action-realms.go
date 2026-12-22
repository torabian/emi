package golang

import (
	"strings"

	"github.com/torabian/emi/lib/core"
)

type goActionRealms struct {
	IdealResponseType    string
	ActionName           string
	SafeUrl              string
	HttpMethod           string
	PathParameter        *core.CodeChunkCompiled
	PathParameterCli     *core.CodeChunkCompiled
	PathParameterGin     *core.CodeChunkCompiled
	FetchMetaClass       *core.CodeChunkCompiled
	RequestClass         *core.CodeChunkCompiled
	RequestClassCli      *core.CodeChunkCompiled
	ResponseClass        *core.CodeChunkCompiled
	CliName              string
	CliShort             string
	QueryStringClass     *core.CodeChunkCompiled
	QueryParams          *core.CodeChunkCompiled
	QueryParamsCli       *core.CodeChunkCompiled
	HeadersCli           *core.CodeChunkCompiled
	RequestHeadersClass  *core.CodeChunkCompiled
	ResponseHeadersClass *core.CodeChunkCompiled
	RequestClassName     string

	// Adds helper codes for gin, and adds it as dependency
	EnabledGin bool

	// Adds helper code for cli, might include urfave/v3
	EnabledCli bool

	SplitCli bool

	// Adds std net/http helper code (no external dependency, also wasm-safe)
	EnabledHttp bool

	// Adds a build contraint, which would exlucde wasm
	SkipGinWasm bool
}

func GoActionRealms(
	action core.EmiRpcAction,
	ctx core.MicroGenContext,
	complexes []RecognizedComplex,
) (goActionRealms, []core.CodeChunkDependency, error) {

	skipGoClient := ctx.HasTag(NoClient)

	f := GetCommonFlags(ctx)

	realms := goActionRealms{
		ActionName: core.ToUpper(core.NormaliseKey(action.GetName())),
		CliName:    ActionToCliName(action),
		SafeUrl:    core.RemoveTypeAnnotations(action.GetUrl()),
	}

	// By default cli and gin is enabled. But we can disable them
	realms.EnabledCli = !ctx.HasTag(SkipCli)
	realms.SplitCli = ctx.HasTag(SplitCli)
	realms.EnabledGin = !ctx.HasTag(SkipGin)
	realms.EnabledHttp = !ctx.HasTag(SkipHttp)
	realms.SkipGinWasm = ctx.HasTag(SkipWasmGin)

	deps := []core.CodeChunkDependency{
		{
			Location: "net/http",
		},
		{
			Location: "io",
		},
		{
			Location: f.Emigo,
		},
	}

	// Urfave is no longer needed directly.
	// if realms.EnabledCli {
	// 	deps = append(deps, core.CodeChunkDependency{
	// 		Location: "github.com/urfave/cli/v3",
	// 	})
	// }

	// Gin is being injected by go-action-gin
	// if realms.EnabledGin {
	// 	deps = append(deps, core.CodeChunkDependency{
	// 		Location: "github.com/gin-gonic/gin",
	// 	})
	// }

	if !skipGoClient {
		deps = append(
			deps,
			core.CodeChunkDependency{Location: "encoding/json"},
			core.CodeChunkDependency{Location: "io"},
			core.CodeChunkDependency{Location: "net/url"},
		)

	}

	if action.GetCliShort() != "" {
		realms.CliShort = action.GetCliShort()
	}

	pathParameter, err := GoActionPathParams(action, ctx)
	if err != nil {
		return realms, nil, err
	}
	if pathParameter != nil {
		deps = append(deps, pathParameter.CodeChunkDependensies...)
		realms.PathParameter = pathParameter
	}

	if realms.EnabledCli {
		pathParameterCli, err := GoActionPathParamsCli(action, ctx)
		if err != nil {
			return realms, nil, err
		}
		if pathParameterCli != nil {
			if !realms.SplitCli {
				deps = append(deps, pathParameterCli.CodeChunkDependensies...)
			}
			realms.PathParameterCli = pathParameterCli
		}
	}

	pathParameterGin, err := GoActionPathParamsGin(action, ctx)
	if err != nil {
		return realms, nil, err
	}
	if pathParameterGin != nil {
		deps = append(deps, pathParameterGin.CodeChunkDependensies...)
		realms.PathParameterGin = pathParameterGin
	}

	queryParams, err := GoActionQueryParams(action, ctx)
	if err != nil {
		return realms, nil, err
	}
	if queryParams != nil {
		deps = append(deps, queryParams.CodeChunkDependensies...)
		realms.QueryParams = queryParams
	}

	if realms.EnabledCli {
		queryParamsCli, err := GoActionQueryParamsCli(action, ctx)
		if err != nil {
			return realms, nil, err
		}
		if queryParamsCli != nil {
			if !realms.SplitCli {
				deps = append(deps, queryParamsCli.CodeChunkDependensies...)
			}
			realms.QueryParamsCli = queryParamsCli
		}

		headersCli, err := GoActionHeadersCli(action, ctx)
		if err != nil {
			return realms, nil, err
		}
		if headersCli != nil {
			if !realms.SplitCli {
				deps = append(deps, headersCli.CodeChunkDependensies...)
			}
			realms.HeadersCli = headersCli
		}
	}

	if action.HasRequestFields() {
		fields, err := GoCommonStructGenerator(action.GetRequestFields(), ctx, GoCommonStructContext{
			RootClassName:       realms.ActionName + "Req",
			RecognizedComplexes: complexes,
			Binary:              true,
		})

		if err != nil {
			return realms, nil, err
		}

		if fields.MainClass != nil {
			deps = append(deps, fields.MainClass.CodeChunkDependensies...)
			realms.RequestClass = fields.MainClass
		}

		if fields.CliHelpers != nil {
			realms.RequestClassCli = fields.CliHelpers
		}

	} else if action.HasRequestDto() {
		realms.RequestClass = castDtoNameToCodeChunk(action.GetRequestDto())
		// Not sure if this is needed in golang
		// deps = append(deps, realms.RequestClass.CodeChunkDependensies...)
	}

	// Action response (out)
	if action.HasResponseFields() {
		outClassName := realms.ActionName + "Res"
		fields, err := GoCommonStructGenerator(action.GetResponseFields(), ctx, GoCommonStructContext{
			RootClassName:       outClassName,
			RecognizedComplexes: complexes,
			Binary:              true,
		})
		if err != nil {
			return realms, nil, err
		}
		if fields.MainClass != nil {
			deps = append(deps, fields.MainClass.CodeChunkDependensies...)
			realms.ResponseClass = fields.MainClass
			realms.IdealResponseType = outClassName
		}
	} else if action.HasResponseDto() {
		realms.ResponseClass = castDtoNameToCodeChunk(action.GetResponseDto())
		// Not sure if this is needed in golang
		// deps = append(deps, realms.ResponseClass.CodeChunkDependensies...)
		if token := core.FindTokenByName(realms.ResponseClass.Tokens, TOKEN_ROOT_CLASS); token != nil {
			realms.IdealResponseType = token.Value
		}
	}

	if realms.RequestClass != nil {
		if token := core.FindTokenByName(realms.RequestClass.Tokens, TOKEN_ROOT_CLASS); token != nil {
			realms.RequestClassName = token.Value
		}
	}

	// At the moment we need bytes when the request class is there for golang.
	if realms.RequestClass != nil && !skipGoClient {
		deps = append(deps, core.CodeChunkDependency{
			Location: "bytes",
		})
	}

	return realms, deps, nil
}

func ActionToCliName(x core.EmiRpcAction) string {
	if x.GetCliName() != "" {
		return x.GetCliName()
	}

	return strings.ReplaceAll(core.ToSnakeCase((x.GetName())), "_", "-")
}

func FieldToCliName(x string) string {
	if x != "" {
		return x
	}

	return strings.ReplaceAll(core.ToSnakeCase((x)), "_", "-")
}
