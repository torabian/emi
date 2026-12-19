package js

// Combines multiple parts of an EmiAction definition into a single file and generates
// the webrequestX based class for communication

import (
	"bytes"
	"embed"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/torabian/emi/lib/core"

	js_envelopes "github.com/torabian/emi/lib/js/js-envelopes"
	jssdk "github.com/torabian/emi/lib/js/js-sdk"
	ts_envelopes "github.com/torabian/emi/lib/js/ts-envelopes"
	tssdk "github.com/torabian/emi/lib/js/ts-sdk"
)

func AsFullDocument(x *core.CodeChunkCompiled, ctx core.MicroGenContext) string {
	discardTypePrefix := ctx.Flags["discard-type-prefix"] != ""

	importsList := CombineImportsJsWorld(*x, discardTypePrefix)
	var finalContent string = importsList + "\r\n" + string(x.ActualScript)

	// Assumed it's typescript for both js and ts. Not sure the impact.
	finalContent = FormatWithPrettier(string(core.EscapeLines([]byte(finalContent))), true)
	return finalContent
}

func FormatWithPrettier(code string, isTypeScript bool) string {
	// 1. Check env var
	prettierCmd := os.Getenv("PRETTIER_PATH")
	useNode := false

	// 2. Fallback to local .bin
	if prettierCmd == "" {
		localBin := filepath.Join("node_modules", ".bin", "prettier")
		if _, err := os.Stat(localBin); err == nil {
			prettierCmd = localBin
		}
	}

	// 3. Fallback to local prettier.cjs
	if prettierCmd == "" {
		localCJS := filepath.Join("node_modules", "prettier", "bin", "prettier.cjs")
		if _, err := os.Stat(localCJS); err == nil {
			prettierCmd = localCJS
			useNode = true
		}
	}

	// 4. Fallback to global prettier
	if prettierCmd == "" {
		prettierCmd = "prettier"
	}

	args := []string{"--stdin-filepath", "file.js"}
	if isTypeScript {
		args = []string{"--stdin-filepath", "file.ts", "--parser", "typescript"}
	}

	// If we need node, prepend it to command
	var cmd *exec.Cmd
	if useNode {
		args = append([]string{prettierCmd}, args...)
		cmd = exec.Command("node", args...)
	} else {
		cmd = exec.Command(prettierCmd, args...)
	}

	cmd.Stdin = bytes.NewBufferString(code)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return code
	}
	return out.String()
}

type JsModuleGenerationConfig struct {
	Actions []string
	Remotes []string
}

type JsModuleGenerationFlags struct {
	Actions  *string `json:"actions"`
	Remotes  *string `json:"remotes"`
	Dtos     *string `json:"dtos"`
	Entities *string `json:"entities"`
}

func (x JsModuleGenerationFlags) GetActions() []string {
	return strings.Split(*x.Actions, ",")
}

func (x JsModuleGenerationFlags) GetRemotes() []string {
	return strings.Split(*x.Remotes, ",")
}

func (x JsModuleGenerationFlags) GetDtos() []string {
	return strings.Split(*x.Dtos, ",")
}

func (x JsModuleGenerationFlags) GetEntities() []string {
	return strings.Split(*x.Entities, ",")
}

// Finds the ts/js compatible types.
func DiscoverComplexes(module *core.Emi) []RecognizedComplex {
	items := []RecognizedComplex{}
	for _, complex := range module.Complexes {

		// only pick general or js/ts specific complexes for js-modules
		if complex.Compiler == "js" || complex.Compiler == "ts" || complex.Compiler == "" {
			items = append(items, RecognizedComplex{
				Symbol:         complex.Name,
				ImportLocation: complex.Location,
			})
		}
	}

	return items
}

// Combines entire features for a module, and creates a virtual map of the files
// which is necessary to run entire modules
func JsModuleFullVirtualFiles(module *core.Emi, ctx core.MicroGenContext) ([]core.VirtualFile, error) {
	globalPacakges := []string{"qs", "@types/qs"}

	complexes := DiscoverComplexes(module)
	files := []core.VirtualFile{}
	config := JsModuleGenerationFlags{}

	if ctx.Flags["dtos"] != "" {
		str := ctx.Flags["dtos"]
		config.Dtos = &str
	}

	// --tags json-schema (opt-in, off by default) makes every generated dto
	// class - module dto:, action/remote request/response, including entity-
	// synthesized CRUD scaffolding - carry its JSON Schema as `static
	// JsonSchema = {...}`, the same way action classes already carry `static
	// Definition = {...}` (see JsCommonObjectClassGenerator in
	// js-common-object-class.go, which is what every branch below eventually
	// calls). No special-casing here: it's an unconditional property of that
	// shared generator, driven purely by ctx.HasTag(JsonSchema).
	var actionsRendered []*core.CodeChunkCompiled

	for _, action := range module.Actions {
		// Filter the actions.
		if config.Actions != nil && len(*config.Actions) > 0 && !slices.Contains(config.GetActions(), action.Name) {
			continue
		}

		actionRendered, err := JsActionManifest(action, ctx, complexes)
		if err != nil {
			return nil, err
		}
		actionsRendered = append(actionsRendered, actionRendered)
	}

	for _, enum := range module.Enums {

		enumRendered, err := JsStandaloneEnum(enum, ctx)
		if err != nil {
			return nil, err
		}

		files = append(files, core.VirtualFile{
			Name:         enumRendered.SuggestedFileName,
			Extension:    enumRendered.SuggestedExtension,
			ActualScript: AsFullDocument(enumRendered, ctx),
		})
	}

	if len(module.Permissions) > 0 {
		permissionsRendered, err := JsStandalonePermissions(module.Permissions, ctx)
		if err != nil {
			return nil, err
		}

		files = append(files, core.VirtualFile{
			Name:         ctx.ModuleFileName(module, permissionsRendered.SuggestedFileName),
			Extension:    permissionsRendered.SuggestedExtension,
			ActualScript: AsFullDocument(permissionsRendered, ctx),
		})
	}

	if aliases, err := JsParamsDtoAliasesGenerate(module, ctx); err != nil {
		return nil, err
	} else if aliases != nil {
		files = append(files, core.VirtualFile{
			Name:         ctx.ModuleFileName(module, aliases.SuggestedFileName),
			Extension:    aliases.SuggestedExtension,
			ActualScript: AsFullDocument(aliases, ctx),
		})
	}

	for _, remote := range module.Remotes {
		if config.Remotes != nil && len(*config.Remotes) > 0 && !slices.Contains(config.GetRemotes(), remote.Name) {
			continue
		}

		actionRendered, err := JsActionManifest(remote, ctx, complexes)
		if err != nil {
			return nil, err
		}
		actionsRendered = append(actionsRendered, actionRendered)
	}

	// Interfaces declared here become their own TypeScript files. One declared in another
	// module (JsProvider set) is imported by the dtos implementing it instead.
	for i := range module.Interfaces {
		iface := &module.Interfaces[i]
		if iface.IsJsReference() {
			continue
		}
		rendered, err := JsInterfaceGenerate(iface, ctx, JsCommonObjectContext{RecognizedComplexes: complexes})
		if err != nil {
			return nil, err
		}
		if rendered == nil {
			continue
		}
		files = append(files, core.VirtualFile{
			Name:         rendered.SuggestedFileName,
			Extension:    rendered.SuggestedExtension,
			ActualScript: AsFullDocument(rendered, ctx),
		})
	}

	var dtos []*core.CodeChunkCompiled

	for _, dto := range module.Dto {
		if config.Dtos != nil && len(*config.Dtos) > 0 && !slices.Contains(config.GetDtos(), dto.Name) {
			continue
		}

		actionRendered, err := JsCommonObjectGenerator(dto.Fields, ctx, JsCommonObjectContext{
			RootClassName:       dto.GetClassName(),
			RecognizedComplexes: complexes,
			Description:         dto.Description,
			Implements:          JsInterfaceRefs(module, ctx, dto.Implements),
			Binary:              true,
		})
		if err != nil {
			return nil, err
		}
		dtos = append(dtos, actionRendered)
	}

	// An event's inline params compile into a <EventName>Params class through the
	// same common object generator dtos use. Events that reference a dto by name
	// (or declare no params) need no class of their own.
	for _, event := range module.Events {
		if event == nil || !event.HasParamsFields() {
			continue
		}

		paramsRendered, err := JsCommonObjectGenerator(event.GetParamsFields(), ctx, JsCommonObjectContext{
			RootClassName:       core.EventParamsClassName(event),
			RecognizedComplexes: complexes,
			Implements:          JsInterfaceRefs(module, ctx, event.Params.Implements),
		})
		if err != nil {
			return nil, err
		}
		dtos = append(dtos, paramsRendered)
	}

	// Same for permissions: every node (at any depth) declaring params compiles into
	// a <FullKey>PermissionParams class.
	for _, permission := range core.FlattenPermissions(module.Permissions) {
		if !permission.HasParamsFields() {
			continue
		}

		paramsRendered, err := JsCommonObjectGenerator(permission.GetParamsFields(), ctx, JsCommonObjectContext{
			RootClassName:       core.PermissionParamsClassName(permission),
			RecognizedComplexes: complexes,
			Implements:          JsInterfaceRefs(module, ctx, permission.Params.Implements),
		})
		if err != nil {
			return nil, err
		}
		dtos = append(dtos, paramsRendered)
	}

	// A vsql compiles into up to two more classes (Params always, Row when
	// Columns is declared) through that same dtos slice/file-writing loop
	// below - see JsVsqlGenerate's own doc comment for why the picker/
	// Prepare/execution machinery stays Go-only.
	for _, vsql := range module.Vsqls {
		vsqlChunks, err := JsVsqlGenerate(vsql, ctx, complexes)
		if err != nil {
			return nil, err
		}
		dtos = append(dtos, vsqlChunks...)
	}

	// Those actions are valid ts or js files, including some helpers for react, fetch
	// and couple of more, directly can be written on the disk
	for _, action := range actionsRendered {

		for _, loc := range action.CodeChunkDependensies {
			if strings.Contains(loc.Location, getSdkAwareLocation(ctx, INTERNAL_SDK_JS_LOCATION, "")) || strings.Contains(loc.Location, getSdkAwareLocation(ctx, INTERNAL_SDK_REACT_LOCATION, "")) {
				continue
			}

			globalPacakges = append(globalPacakges, loc.Location)
		}

		files = append(files, core.VirtualFile{
			Name:         action.SuggestedFileName,
			Extension:    action.SuggestedExtension,
			ActualScript: AsFullDocument(action, ctx),
		})
	}

	for _, dtoItem := range dtos {
		for _, loc := range dtoItem.CodeChunkDependensies {
			if strings.Contains(loc.Location, getSdkAwareLocation(ctx, INTERNAL_SDK_JS_LOCATION, "")) || strings.Contains(loc.Location, getSdkAwareLocation(ctx, INTERNAL_SDK_REACT_LOCATION, "")) {
				continue
			}
			globalPacakges = append(globalPacakges, loc.Location)
		}

		files = append(files, core.VirtualFile{
			Name:         dtoItem.SuggestedFileName,
			Extension:    dtoItem.SuggestedExtension,
			ActualScript: AsFullDocument(dtoItem, ctx),
		})
	}

	skipPackage := ctx.HasTag(NoPackage)

	if !skipPackage {
		// Let's add a package.json :)
		pkg, err := GeneratePackageJSON("sdk", globalPacakges, ctx)
		if err != nil {
			return nil, err
		}

		files = append(files, core.VirtualFile{
			Name:         "package.json",
			Extension:    "",
			ActualScript: string(pkg),
		})
	}

	// If user passed no-sdk as a tag, we do not add it at all.
	skipSDK := ctx.HasTag(NoSdk)
	if !skipSDK {

		if sdkFiles, err := JsGetTargetSdkFiles(ctx); err != nil {
			return files, nil
		} else {
			files = append(files, sdkFiles...)
		}
	}

	return files, nil
}

// Prints whatever sdk files it has into a directory, regardless of the usage.
// Useful when you want to build a single place for sdks, and change the import path
func JsGetTargetSdkFiles(ctx core.MicroGenContext) ([]core.VirtualFile, error) {
	sdkFiles := []core.VirtualFile{}
	isTypeScript := ctx.HasTag(Typescript)
	skipEnvelopes := ctx.HasTag(NoEnvelope)

	if !skipEnvelopes {
		var source *embed.FS

		if isTypeScript {
			source = &ts_envelopes.Content
		} else {
			source = &js_envelopes.Content
		}

		sdkFiles = append(sdkFiles, core.FsEmbedToVirtualFile(source, "sdk/envelopes")...)
	}

	if isTypeScript {
		sdkFiles = append(sdkFiles, core.FsEmbedToVirtualFile(&tssdk.Content, "sdk")...)
	} else {
		sdkFiles = append(sdkFiles, core.FsEmbedToVirtualFile(&jssdk.Content, "sdk")...)
	}

	files := []core.VirtualFile{}
	for _, sdkFile := range sdkFiles {
		files = append(files, sdkFile)
	}

	return files, nil
}
