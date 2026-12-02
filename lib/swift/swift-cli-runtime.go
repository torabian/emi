package swift

import "github.com/torabian/emi/lib/core"

// SwiftCliRuntimeFile is the module-global part of the `cli` tag: what every generated
// command registry (see swift-cli.go) is written against. It uses Foundation only, so a
// command line tool gets no package dependency from it.
func SwiftCliRuntimeFile() core.VirtualFile {
	return core.VirtualFile{
		Name:         "EmiCli",
		Extension:    ".swift",
		ActualScript: swiftCliRuntime,
	}
}

const swiftCliRuntime = `import Foundation

/// How a field of a command is written on the command line.
enum EmiCliType: String {
    case string, int, float, bool
    case strings, ints, floats, bools
    /// Anything with a shape of its own (objects, lists of objects, maps): written as JSON.
    case json
}

struct EmiCliField {
    let name: String
    /// The name as a flag, without dashes: tab-index for tabIndex.
    let flag: String
    let type: EmiCliType
    let required: Bool
    let description: String
    /// The values of an enum.
    let choices: [String]
}

struct EmiCliError: LocalizedError {
    let message: String
    init(_ message: String) { self.message = message }
    var errorDescription: String? { message }
}

/// One action of a module as a command: what it takes, what it answers, and the way from
/// command line arguments to its input.
struct EmiCliCommand {
    /// The name of the action in the definition: drawRect.
    let name: String
    /// draw-rect, unless the definition sets cliName.
    let cliName: String
    /// Another, shorter name (cliShort), or empty.
    let shortName: String
    let description: String
    let fields: [EmiCliField]
    let returns: [EmiCliField]
    /// Reads the input into the generated request type and writes it again, which checks the
    /// types. Nil for an action without a typed input.
    let typed: ((Data) throws -> Data)?

    static func codable<T: Codable>(_ type: T.Type) -> (Data) throws -> Data {
        { data in try JSONEncoder().encode(JSONDecoder().decode(T.self, from: data)) }
    }

    /// Whether a word means this command: drawRect, draw-rect, DRAW_RECT and the short name.
    func matches(_ word: String) -> Bool {
        let wanted = Self.plain(word)
        return !wanted.isEmpty && [name, cliName, shortName].contains { Self.plain($0) == wanted }
    }

    static func plain(_ name: String) -> String {
        name.lowercased().filter { $0 != "-" && $0 != "_" }
    }

    func field(_ written: String) -> EmiCliField? {
        fields.first { $0.name == written || $0.flag == written }
            ?? fields.first { Self.plain($0.name) == Self.plain(written) }
    }

    /// The input of the action from command line arguments:
    ///
    ///     --field value    --field=value    field=value    --flag (a bool: true)
    ///     --field-file path      the field is the text of a file
    ///     --field-base64 path    the field is a file in base64
    ///     --in '{…}'             the whole input as JSON; single fields go over it
    ///     --in-file path         the same from a file
    ///
    /// A path "-" is the standard input. An argument which is none of these is given to
    /// "other", with a way to take its value; it answers false if the argument is not its
    /// own either.
    func parse(
        _ arguments: [String],
        read: (String) throws -> Data = EmiCliCommand.readFile,
        other: (String, () throws -> String) throws -> Bool = { _, _ in false }
    ) throws -> [String: Any] {
        var whole: [String: Any] = [:]
        var single: [String: Any] = [:]
        var index = 0
        while index < arguments.count {
            let argument = arguments[index]
            index += 1

            var key = argument
            var attached: String?
            if let equals = argument.firstIndex(of: "=") {
                key = String(argument[..<equals])
                attached = String(argument[argument.index(after: equals)...])
            }
            func value() throws -> String {
                if let attached { return attached }
                guard index < arguments.count else { throw EmiCliError("\(key) needs a value") }
                index += 1
                return arguments[index - 1]
            }

            let dashed = key.hasPrefix("--")
            let written = dashed ? String(key.dropFirst(2)) : key
            // field=value, without dashes.
            let plainPair = !key.hasPrefix("-") && attached != nil && field(written) != nil

            if dashed || plainPair {
                if let found = field(written) {
                    if single[found.name] != nil { throw EmiCliError("\(found.name) is given twice") }
                    if found.type == .bool && attached == nil && dashed {
                        // "--flag" alone is true; "--flag false" is also understood.
                        if index < arguments.count && ["true", "false"].contains(arguments[index]) {
                            single[found.name] = arguments[index] == "true"
                            index += 1
                        } else {
                            single[found.name] = true
                        }
                    } else {
                        single[found.name] = try Self.convert(try value(), to: found)
                    }
                    continue
                }
                if dashed, written == "in" || written == "in-file" {
                    let text = try written == "in" ? Data(try value().utf8) : read(try value())
                    guard let object = try? JSONSerialization.jsonObject(with: text) as? [String: Any] else {
                        throw EmiCliError("--\(written) is not a JSON object")
                    }
                    whole.merge(object) { _, new in new }
                    continue
                }
                if dashed, let (found, encoding) = fileField(written) {
                    let data = try read(try value())
                    if encoding == "base64" {
                        guard found.type == .string else { throw EmiCliError("\(found.name) is not text") }
                        single[found.name] = data.base64EncodedString()
                    } else {
                        guard let text = String(data: data, encoding: .utf8) else {
                            throw EmiCliError("--\(written): the file is not UTF-8 text")
                        }
                        single[found.name] = try Self.convert(text, to: found)
                    }
                    continue
                }
            }

            if try !other(key, value) {
                throw EmiCliError("\(cliName) does not take \"\(argument)\". Its fields: \(flagList)")
            }
        }
        return whole.merging(single) { _, new in new }
    }

    private func fileField(_ written: String) -> (EmiCliField, String)? {
        for encoding in ["file", "base64"] where written.hasSuffix("-" + encoding) {
            if let found = field(String(written.dropLast(encoding.count + 1))) { return (found, encoding) }
        }
        return nil
    }

    var flagList: String {
        fields.isEmpty ? "none" : fields.map { "--" + $0.flag }.joined(separator: " ")
    }

    static func readFile(_ path: String) throws -> Data {
        if path == "-" { return FileHandle.standardInput.readDataToEndOfFile() }
        return try Data(contentsOf: URL(fileURLWithPath: path))
    }

    static func convert(_ text: String, to field: EmiCliField) throws -> Any {
        func wrong(_ wanted: String) -> EmiCliError { EmiCliError("\(field.name) is \(wanted), not \"\(text)\"") }
        func int(_ part: String) throws -> Int {
            guard let number = Int(part.trimmingCharacters(in: .whitespaces)) else { throw wrong("a whole number") }
            return number
        }
        func float(_ part: String) throws -> Double {
            guard let number = Double(part.trimmingCharacters(in: .whitespaces)), number.isFinite else { throw wrong("a number") }
            return number
        }
        func bool(_ part: String) throws -> Bool {
            switch part.trimmingCharacters(in: .whitespaces) {
            case "true": return true
            case "false": return false
            default: throw wrong("true or false")
            }
        }
        // A list is "1,2,3", or JSON, which also allows commas inside a text.
        func list<T>(_ item: (String) throws -> T) throws -> Any {
            if text.hasPrefix("[") { return try json() }
            return text.isEmpty ? [] : try text.split(separator: ",", omittingEmptySubsequences: false).map { try item(String($0)) }
        }
        func json() throws -> Any {
            guard let value = try? JSONSerialization.jsonObject(with: Data(text.utf8), options: .fragmentsAllowed) else {
                throw wrong("JSON")
            }
            return value
        }
        switch field.type {
        case .string:
            if !field.choices.isEmpty && !field.choices.contains(text) {
                throw wrong("one of " + field.choices.joined(separator: ", "))
            }
            return text
        case .int: return try int(text)
        case .float: return try float(text)
        case .bool: return try bool(text)
        case .strings: return try list { $0 }
        case .ints: return try list(int)
        case .floats: return try list(float)
        case .bools: return try list(bool)
        case .json: return try json()
        }
    }

    /// Checks an input and gives it as JSON, as the action takes it. Nil for an action
    /// without fields.
    func encode(_ input: [String: Any]) throws -> Data? {
        let unknown = input.keys.filter { key in !fields.contains { $0.name == key } }.sorted()
        if !unknown.isEmpty {
            throw EmiCliError("\(cliName) has no field \(unknown.joined(separator: ", ")). Its fields: \(flagList)")
        }
        let missing = fields.filter { $0.required && (input[$0.name] == nil || input[$0.name] is NSNull) }
        if !missing.isEmpty {
            throw EmiCliError("\(cliName) needs " + missing.map { "--" + $0.flag }.joined(separator: " "))
        }
        if fields.isEmpty { return nil }
        let data = try JSONSerialization.data(withJSONObject: input)
        guard let typed else { return data }
        do {
            return try typed(data)
        } catch let error as DecodingError {
            throw EmiCliError("\(cliName): " + Self.describe(error))
        }
    }

    private static func describe(_ error: DecodingError) -> String {
        switch error {
        case .typeMismatch(_, let context), .valueNotFound(_, let context), .dataCorrupted(let context):
            let path = context.codingPath.map { $0.stringValue }.joined(separator: ".")
            return "\(path): \(context.debugDescription)"
        case .keyNotFound(let key, _):
            return "\(key.stringValue) is missing"
        @unknown default:
            return error.localizedDescription
        }
    }

    /// The text of "help <command>". "program" is how the tool is called.
    func help(program: String) -> String {
        var lines = ["\(program) \(cliName)" + (shortName.isEmpty ? "" : " (\(shortName))")]
        if !description.isEmpty { lines.append(description) }
        func list(_ title: String, _ items: [EmiCliField], input: Bool) {
            if items.isEmpty { return }
            lines += ["", title]
            for item in items {
                var kind = item.type.rawValue
                if input { kind += item.required ? ", required" : ", optional" }
                lines.append("  \(input ? "--" + item.flag : item.name)  <\(kind)>")
                if !item.choices.isEmpty { lines.append("      One of: " + item.choices.joined(separator: ", ")) }
                if !item.description.isEmpty { lines.append("      " + item.description) }
            }
        }
        list("Fields:", fields, input: true)
        list("Answers with:", returns, input: false)
        return lines.joined(separator: "\n")
    }

    /// The same for programs, as an object JSONSerialization can write.
    var manifest: [String: Any] {
        func describe(_ field: EmiCliField) -> [String: Any] {
            var value: [String: Any] = ["name": field.name, "flag": field.flag, "type": field.type.rawValue, "required": field.required]
            if !field.description.isEmpty { value["description"] = field.description }
            if !field.choices.isEmpty { value["choices"] = field.choices }
            return value
        }
        return ["name": name, "cliName": cliName, "description": description,
                "fields": fields.map(describe), "returns": returns.map(describe)]
    }
}
`
