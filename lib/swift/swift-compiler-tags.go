package swift

import "github.com/torabian/emi/lib/core"

// List of all compiler tags swift supports. Add them here before using them.
const NoSdk core.CTag = "no-sdk"
const Cli core.CTag = "cli"
const NoClient core.CTag = "no-client"
const CliOnly core.CTag = "cli-only"
const Mcp core.CTag = "mcp"
const McpOnly core.CTag = "mcp-only"

// CompilerTags lists every tag this package understands, for `emi tags` to display.
// Keep in sync with the const list above.
var CompilerTags = []core.CompilerTagDoc{
	{Tag: NoSdk, Description: "Skip emitting the runtime files (EmiAnyCodable/EmiClientConfig/EmiWebSocketX) - use when another `emi swift` invocation into the same Swift module already provides them, since they are module-global and may only exist once"},
	{Tag: Cli, Description: "Also emit a command line registry of the module's actions (<Module>Cli.swift): names, descriptions and fields of every action, and parsing of arguments into the generated request types, with its Foundation-only runtime (EmiCli.swift)"},
	{Tag: CliOnly, Description: "Emit only the cli registry and its runtime: no types and no clients. Inputs are not read into generated request types, which keeps a binary much smaller; whatever runs the action has to check the types of a --in or batch input itself"},
	{Tag: Mcp, Description: "Also emit the module's intents as tools of an MCP server (<Module>Mcp.swift): name, description, argument schema and hints of every one, with a Foundation-only server over stdio (EmiMcp.swift). What a tool does is written by hand"},
	{Tag: McpOnly, Description: "Emit only the mcp registry and its runtime: no types and no clients. May be combined with cli-only"},
	{Tag: NoClient, Description: "Skip the HTTP/WebSocket client of every action and keep only its request and response types, for actions which are not called over a network"},
}
