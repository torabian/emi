package swift

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/torabian/emi/lib/core"
)

// SwiftMcpGenerate renders the `mcp` tag's registry of a module: one EmiMcpTool per intent
// (name, description, JSON Schema of its arguments, behaviour hints), and the list of all of
// them as <Module>Mcp.tools. The code it is written against, which also serves them over
// stdio, is SwiftMcpRuntimeFile. What a tool does is the program's own to write.
func SwiftMcpGenerate(module *core.Emi) (*core.VirtualFile, error) {
	dtos := map[string]core.EmiDto{}
	for i := range module.Dto {
		dtos[module.Dto[i].GetClassName()] = module.Dto[i]
	}

	var declarations strings.Builder
	names := []string{}

	for _, intent := range module.Intents {
		if intent == nil || intent.Name == "" {
			continue
		}

		input := swiftMcpBodySchema(intent.In, dtos)
		// An action's query and path parameters are arguments of the tool too.
		if source := intent.GetResolvedFrom(); source != nil {
			var extra []*core.EmiField
			for _, query := range source.GetQuery() {
				if field := core.EmiQueryFieldToEmiField(query); field != nil {
					extra = append(extra, field)
				}
			}
			extra = append(extra, core.EmiPathParamsToFields(source.GetUrl())...)
			if len(extra) > 0 {
				input = swiftMcpMerge(input, core.EmiFieldsToObjectSchema(extra))
			}
		}
		// A tool without arguments still has to say that it takes an object.
		if input == nil {
			input = map[string]any{"type": "object", "properties": map[string]any{}}
		}

		inputText, err := json.Marshal(input)
		if err != nil {
			return nil, fmt.Errorf("intent %q: %w", intent.Name, err)
		}
		outputText := "nil"
		if output := swiftMcpBodySchema(intent.Out, dtos); output != nil && output["type"] == "object" {
			encoded, err := json.Marshal(output)
			if err != nil {
				return nil, fmt.Errorf("intent %q: %w", intent.Name, err)
			}
			outputText = swiftCliString(string(encoded))
		}

		hints := core.EmiIntentAnnotations{}
		if intent.Annotations != nil {
			hints = *intent.Annotations
		}

		variable := core.ToLower(core.NormaliseKey(intent.Name)) + "Tool"
		names = append(names, variable)

		fmt.Fprintf(&declarations, `
    static let %v = EmiMcpTool(
        name: %v,
        title: %v,
        description: %v,
        inputSchema: %v,
        outputSchema: %v,
        readOnly: %v,
        destructive: %v,
        idempotent: %v,
        openWorld: %v,
        recovery: %v)
`,
			variable,
			swiftCliString(intent.Name),
			swiftCliString(intent.Title),
			swiftCliString(intent.Description),
			swiftCliString(string(inputText)),
			outputText,
			hints.ReadOnlyHint,
			hints.DestructiveHint,
			hints.IdempotentHint,
			hints.OpenWorldHint,
			swiftCliString(intent.Recovery),
		)
	}

	if len(names) == 0 {
		return nil, nil
	}

	typeName := core.ToUpper(module.Name) + "Mcp"
	content := fmt.Sprintf(`import Foundation

/// The intents of this module as tools of an MCP server.
enum %v {
    static let tools: [EmiMcpTool] = [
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

// swiftMcpFiles are the registry and the runtime, or nothing for a module without intents.
func swiftMcpFiles(module *core.Emi) ([]core.VirtualFile, error) {
	registry, err := SwiftMcpGenerate(module)
	if err != nil || registry == nil {
		return nil, err
	}
	return []core.VirtualFile{*registry, SwiftMcpRuntimeFile()}, nil
}

// swiftMcpBodySchema is the JSON Schema of an intent's in or out. Nil for none.
func swiftMcpBodySchema(body *core.EmiActionBody, dtos map[string]core.EmiDto) map[string]any {
	if body == nil {
		return nil
	}
	if body.Dto != "" {
		if dto, found := dtos[body.Dto]; found {
			return core.EmiFieldsToObjectSchema(dto.Fields)
		}
		return nil
	}
	if len(body.Fields) > 0 {
		return core.EmiFieldsToObjectSchema(body.Fields)
	}
	return nil
}

// swiftMcpMerge adds the properties of one object schema to another.
func swiftMcpMerge(base, extra map[string]any) map[string]any {
	if base == nil {
		return extra
	}
	properties, _ := base["properties"].(map[string]any)
	added, _ := extra["properties"].(map[string]any)
	for name, schema := range added {
		properties[name] = schema
	}
	if more, ok := extra["required"].([]string); ok {
		required, _ := base["required"].([]string)
		base["required"] = append(required, more...)
	}
	return base
}
