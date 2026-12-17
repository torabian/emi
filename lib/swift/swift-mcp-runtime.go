package swift

import "github.com/torabian/emi/lib/core"

// SwiftMcpRuntimeFile is the module-global part of the `mcp` tag: what every generated tool
// registry (see swift-mcp.go) is written against, and an MCP server over the standard input
// and output. It uses Foundation only, so a program gets no package dependency from it.
func SwiftMcpRuntimeFile() core.VirtualFile {
	return core.VirtualFile{
		Name:         "EmiMcp",
		Extension:    ".swift",
		ActualScript: swiftMcpRuntime,
	}
}

const swiftMcpRuntime = `import Foundation

/// One tool: what a model reads to decide whether and how to call it.
struct EmiMcpTool {
    let name: String
    let title: String
    let description: String
    /// JSON Schema of the arguments, as text.
    let inputSchema: String
    /// JSON Schema of structuredContent, for a tool which answers with data of a known shape.
    let outputSchema: String?
    let readOnly: Bool
    let destructive: Bool
    let idempotent: Bool
    let openWorld: Bool
    /// What a model should do after a failed call, or empty.
    let recovery: String

    private static func object(_ text: String) -> [String: Any] {
        (try? JSONSerialization.jsonObject(with: Data(text.utf8))) as? [String: Any] ?? [:]
    }

    /// The tool as tools/list gives it.
    var listing: [String: Any] {
        var value: [String: Any] = [
            "name": name,
            "description": description,
            "inputSchema": Self.object(inputSchema),
            "annotations": [
                "readOnlyHint": readOnly, "destructiveHint": destructive,
                "idempotentHint": idempotent, "openWorldHint": openWorld,
            ],
        ]
        if !title.isEmpty { value["title"] = title }
        if let outputSchema { value["outputSchema"] = Self.object(outputSchema) }
        return value
    }

    /// Refuses arguments the schema does not name, and says which required ones are missing.
    func check(_ arguments: [String: Any]) throws {
        let schema = Self.object(inputSchema)
        let known = (schema["properties"] as? [String: Any] ?? [:]).keys.sorted()
        let unknown = arguments.keys.filter { !known.contains($0) }.sorted()
        if !unknown.isEmpty {
            throw EmiMcpError("\(name) has no argument \(unknown.joined(separator: ", ")). Its arguments: " +
                              (known.isEmpty ? "none" : known.joined(separator: ", ")))
        }
        let missing = (schema["required"] as? [String] ?? []).filter { arguments[$0] == nil || arguments[$0] is NSNull }
        if !missing.isEmpty { throw EmiMcpError("\(name) needs \(missing.joined(separator: ", "))") }
    }
}

/// A failed call. The model is told the message, so write it for the model.
struct EmiMcpError: LocalizedError {
    let message: String
    init(_ message: String) { self.message = message }
    var errorDescription: String? { message }
}

enum EmiMcpContent {
    case text(String)
    case image(base64: String, mimeType: String)

    var value: [String: Any] {
        switch self {
        case .text(let text): return ["type": "text", "text": text]
        case .image(let base64, let mimeType): return ["type": "image", "data": base64, "mimeType": mimeType]
        }
    }
}

struct EmiMcpResult {
    var content: [EmiMcpContent]
    /// For a tool with an outputSchema.
    var structured: [String: Any]?

    init(_ content: [EmiMcpContent], structured: [String: Any]? = nil) {
        self.content = content
        self.structured = structured
    }

    static func text(_ text: String) -> EmiMcpResult { EmiMcpResult([.text(text)]) }
}

/// A Model Context Protocol server with tools only, over the standard input and output: one
/// JSON-RPC message a line. Nothing else may be printed to the standard output while it runs.
struct EmiMcpServer {
    /// The newest version of the protocol this was written for, first.
    static let versions = ["2025-06-18", "2025-03-26", "2024-11-05"]

    let name: String
    let version: String
    /// Told to the model once, with the tools.
    var instructions = ""
    let tools: [EmiMcpTool]
    /// Does what a tool does. The arguments have the names the tool declares, and the required
    /// ones are there; their types are not checked.
    let call: (EmiMcpTool, [String: Any]) throws -> EmiMcpResult

    /// Serves until the input ends, which is how a client says goodbye.
    func run() {
        while let line = readLine(strippingNewline: true) {
            if line.trimmingCharacters(in: .whitespaces).isEmpty { continue }
            guard let answer = answer(line: line) else { continue }
            FileHandle.standardOutput.write(answer)
            FileHandle.standardOutput.write(Data("\n".utf8))
        }
    }

    /// The reply to one line, as one line. Nil for a notification.
    func answer(line: String) -> Data? {
        let reply: [String: Any]?
        if let message = (try? JSONSerialization.jsonObject(with: Data(line.utf8))) as? [String: Any] {
            reply = answer(message)
        } else {
            reply = failure(NSNull(), -32700, "Not a JSON-RPC message")
        }
        guard let reply else { return nil }
        return try? JSONSerialization.data(withJSONObject: reply, options: [.sortedKeys, .withoutEscapingSlashes])
    }

    func answer(_ message: [String: Any]) -> [String: Any]? {
        // A reply of the client to us, which asks nothing, has no method.
        guard let method = message["method"] as? String else { return nil }
        // A notification has no id and gets no reply.
        guard let id = message["id"] else { return nil }
        let params = message["params"] as? [String: Any] ?? [:]
        switch method {
        case "initialize":
            let asked = params["protocolVersion"] as? String ?? ""
            var result: [String: Any] = [
                "protocolVersion": Self.versions.contains(asked) ? asked : Self.versions[0],
                "capabilities": ["tools": [String: Any]()],
                "serverInfo": ["name": name, "version": version],
            ]
            if !instructions.isEmpty { result["instructions"] = instructions }
            return success(id, result)
        case "ping":
            return success(id, [:])
        case "tools/list":
            return success(id, ["tools": tools.map(\.listing)])
        case "tools/call":
            guard let wanted = params["name"] as? String, let tool = tools.first(where: { $0.name == wanted }) else {
                return failure(id, -32602, "Unknown tool")
            }
            return success(id, outcome(tool, params["arguments"] as? [String: Any] ?? [:]))
        default:
            return failure(id, -32601, "Method not found: \(method)")
        }
    }

    /// A tool which fails answers with isError, so that the model reads why and can try again.
    private func outcome(_ tool: EmiMcpTool, _ arguments: [String: Any]) -> [String: Any] {
        do {
            try tool.check(arguments)
            let result = try call(tool, arguments)
            var value: [String: Any] = ["content": result.content.map(\.value)]
            if let structured = result.structured { value["structuredContent"] = structured }
            return value
        } catch {
            var text = error.localizedDescription
            if !tool.recovery.isEmpty { text += "\n" + tool.recovery }
            return ["content": [EmiMcpContent.text(text).value], "isError": true]
        }
    }

    private func success(_ id: Any, _ result: [String: Any]) -> [String: Any] {
        ["jsonrpc": "2.0", "id": id, "result": result]
    }

    private func failure(_ id: Any, _ code: Int, _ message: String) -> [String: Any] {
        ["jsonrpc": "2.0", "id": id, "error": ["code": code, "message": message]]
    }
}
`
