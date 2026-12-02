package swift

import (
	"fmt"
	"reflect"
	"strings"
	"unicode"

	"github.com/torabian/emi/lib/core"
)

// SwiftCliGenerate renders the `cli` tag's registry of a module: one EmiCliCommand per
// action (names, descriptions, input and output fields) wired to the generated request
// type, and the list of all of them as <Module>Cli.commands. The code it is written
// against is SwiftCliRuntimeFile. Reactive actions are left out: a command answers once.
func SwiftCliGenerate(module *core.Emi, ctx core.MicroGenContext) (*core.VirtualFile, error) {
	var declarations strings.Builder
	names := []string{}

	for _, action := range module.Actions {
		if action == nil || reflect.ValueOf(action).IsNil() || action.GetMethod() == "reactive" {
			continue
		}

		actionName := core.ToUpper(core.NormaliseKey(action.GetName()))

		var inputs []*core.EmiField
		typed := "nil"
		// With cli-only there are no generated types to name.
		withTypes := !ctx.HasTag(CliOnly)
		if action.HasRequestFields() {
			inputs = action.GetRequestFields()
			if withTypes {
				typed = fmt.Sprintf("EmiCliCommand.codable(%vReq.self)", actionName)
			}
		} else if action.HasRequestDto() {
			dto := swiftCliFindDto(module, action.GetRequestDto())
			if dto != nil {
				inputs = dto.Fields
				if withTypes {
					typed = fmt.Sprintf("EmiCliCommand.codable(%v.self)", dto.GetClassName())
				}
			}
		}

		var outputs []*core.EmiField
		if action.HasResponseFields() {
			outputs = action.GetResponseFields()
		} else if action.HasResponseDto() {
			if dto := swiftCliFindDto(module, action.GetResponseDto()); dto != nil {
				outputs = dto.Fields
			}
		}

		cliName := action.CliName
		if cliName == "" {
			cliName = swiftCliKebab(action.Name)
		}

		variable := core.ToLower(core.NormaliseKey(action.Name)) + "Command"
		names = append(names, variable)

		// Each command is a declaration of its own: Swift's type checker takes very long over
		// one large literal of them.
		fmt.Fprintf(&declarations, `
    static let %v = EmiCliCommand(
        name: %v,
        cliName: %v,
        shortName: %v,
        description: %v,
        fields: %v,
        returns: %v,
        typed: %v)
`,
			variable,
			swiftCliString(action.Name),
			swiftCliString(cliName),
			swiftCliString(action.CliShort),
			swiftCliString(action.Description),
			swiftCliFields(inputs),
			swiftCliFields(outputs),
			typed,
		)
	}

	if len(names) == 0 {
		return nil, nil
	}

	typeName := core.ToUpper(module.Name) + "Cli"
	content := fmt.Sprintf(`import Foundation

/// The actions of this module as commands of a command line tool.
enum %v {
    static let commands: [EmiCliCommand] = [
        %v,
    ]
%v}
`, typeName, strings.Join(names, ",\n        "), declarations.String())

	return &core.VirtualFile{
		Name:         typeName,
		Extension:    ".swift",
		ActualScript: content,
	}, nil
}

// swiftCliFiles are the registry and the runtime, or nothing for a module without commands.
func swiftCliFiles(module *core.Emi, ctx core.MicroGenContext) ([]core.VirtualFile, error) {
	registry, err := SwiftCliGenerate(module, ctx)
	if err != nil || registry == nil {
		return nil, err
	}
	return []core.VirtualFile{*registry, SwiftCliRuntimeFile()}, nil
}

// swiftCliFindDto resolves an action's `dto:` reference, written as the dto's name or as
// its class name. Nil for a dto of another module, whose fields are not known here.
func swiftCliFindDto(module *core.Emi, reference string) *core.EmiDto {
	for i := range module.Dto {
		dto := &module.Dto[i]
		if strings.EqualFold(reference, dto.Name) || strings.EqualFold(reference, dto.GetClassName()) {
			return dto
		}
	}
	return nil
}

func swiftCliFields(fields []*core.EmiField) string {
	items := []string{}
	for _, field := range fields {
		if field == nil {
			continue
		}
		choices := []string{}
		for _, choice := range field.OfType {
			if choice != nil {
				choices = append(choices, swiftCliString(choice.Key))
			}
		}
		flag := field.CliName
		if flag == "" {
			flag = swiftCliKebab(field.Name)
		}
		items = append(items, fmt.Sprintf(
			"\n            EmiCliField(name: %v, flag: %v, type: .%v, required: %v, description: %v, choices: [%v]),",
			swiftCliString(field.Name),
			swiftCliString(flag),
			swiftCliType(field),
			!core.IsNullable(string(field.Type)),
			swiftCliString(field.Description),
			strings.Join(choices, ", "),
		))
	}
	if len(items) == 0 {
		return "[]"
	}
	return "[" + strings.Join(items, "") + "\n        ]"
}

func swiftCliType(field *core.EmiField) string {
	scalar := func(name string) string {
		switch name {
		case "string", "enum":
			return "string"
		case "int", "int32", "int64":
			return "int"
		case "float32", "float64":
			return "float"
		case "bool":
			return "bool"
		}
		return ""
	}
	name := strings.TrimSuffix(string(field.Type), "?")
	if found := scalar(name); found != "" {
		return found
	}
	if name == "slice" {
		if found := scalar(field.Primitive); found != "" {
			return found + "s"
		}
	}
	return "json"
}

// swiftCliKebab writes a camel case name as a command line word: drawRect -> draw-rect,
// exportPDFFile -> export-pdf-file.
func swiftCliKebab(name string) string {
	runes := []rune(name)
	var out strings.Builder
	for i, r := range runes {
		if r == '_' {
			out.WriteRune('-')
			continue
		}
		if unicode.IsUpper(r) && i > 0 && runes[i-1] != '_' &&
			(!unicode.IsUpper(runes[i-1]) || (i+1 < len(runes) && unicode.IsLower(runes[i+1]))) {
			out.WriteRune('-')
		}
		out.WriteRune(unicode.ToLower(r))
	}
	return out.String()
}

// swiftCliString renders any text as a Swift string literal. A backslash is escaped first,
// so no text of a definition can start an interpolation.
func swiftCliString(text string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' {
			return -1
		}
		return r
	}, strings.TrimSpace(text))
	return `"` + replacer.Replace(cleaned) + `"`
}
