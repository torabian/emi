package swift

import (
	"bytes"
	"reflect"
	"text/template"

	"github.com/torabian/emi/lib/core"
)

// SwiftActionRender templates one non-reactive action's Meta/Response/Req/Res/Client.
// The generated compute() sets `Accept: application/json` and, whenever it has a body,
// `Content-Type: application/json` too - the latter was missing entirely until fixed
// here, confirmed live against a real fireback server: gin's `c.ShouldBind` picks its
// binding engine from the request's Content-Type (binding.Default(method,
// contentType)), and falls back to form-urlencoded, not JSON, when it's absent for a
// POST - so a real, correctly-JSON-encoded request body silently bound to an
// all-zero-value struct server-side (every field read as "", not merely optional
// fields), which for CheckClassicPassportAction's `value` surfaced as a misleading
// "The email address is not valid" (empty string fails the email format regex too) with
// no hint the client's own JSON was ever received.
func SwiftActionRender(
	action core.EmiRpcAction,
	ctx core.MicroGenContext,
	complexes []RecognizedComplex,
) (*core.CodeChunkCompiled, error) {

	if action == nil || reflect.ValueOf(action).IsNil() {
		return nil, nil
	}

	if action.GetMethod() == "reactive" && !ctx.HasTag(NoClient) {
		return SwiftActionRenderReactive(action, ctx, complexes)
	}

	realms, deps, err := GetActionRealms(action, ctx, complexes)
	if err != nil {
		return nil, err
	}

	res := &core.CodeChunkCompiled{
		Tokens: []core.GeneratedScriptToken{
			{
				Name:  core.TOKEN_ORIGINAL_NAME,
				Value: realms.ActionName,
			},
		},
	}

	const tmpl = `import Foundation
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif

/**
 Action to communicate with the action {{ .realms.ActionName }}
 */
struct {{ .realms.ActionName }}Meta {
    let name: String = "{{ .realms.ActionName }}"
    let url: String = "{{ .safeUrl }}"
    let method: String = "{{ .methodUpper }}"
}

/*
 struct {{ .realms.ActionName }}Request {
     // reserved
 }
 */

struct {{ .realms.ActionName }}Response {
    let statusCode: Int
    let headers: [String: String]
    let payload: Data?

    init(
        statusCode: Int = 200,
        headers: [String: String] = [:],
        payload: Data? = nil
    ) {
        self.statusCode = statusCode
        self.headers = headers
        self.payload = payload
    }
}

{{ if .realms.PathParameter }}
{{ b2s .realms.PathParameter.ActualScript }}
{{ end }}

final class {{ .realms.ActionName }}Client {

    private static let session: URLSession = .shared

    private static func buildUrl(
        base: String,
        path: String,
        query: [String: String]
    ) -> URL? {
        guard var components = URLComponents(string: base) else {
            return nil
        }

        components.path = path
        if !query.isEmpty {
            components.queryItems = query.map {
                URLQueryItem(name: $0.key, value: $0.value)
            }
        }

        return components.url
    }

    static func compute(
        {{ if .realms.PathParameter }}
        path: {{ .realms.ActionName }}PathParameter,
        {{ end }}
        query: [String: String] = [:],
        headers: [String: String] = [:],
        body: Data? = nil
    ) async throws -> {{ .realms.ActionName }}Response {

        let meta = {{ .realms.ActionName }}Meta()
        let baseUrl = EmiClientConfig.baseUrl

        {{ if .realms.PathParameter }}
        let resolvedPath = {{ .realms.ActionName }}PathParameterApply(path, meta.url)
        {{ else }}
        let resolvedPath = meta.url
        {{ end }}

        guard let url = buildUrl(
            base: baseUrl,
            path: resolvedPath,
            query: query
        ) else {
            throw URLError(.badURL)
        }

        var request = URLRequest(url: url)
        request.httpMethod = meta.method
        request.httpBody = body
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if body != nil {
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }

        headers.forEach {
            request.setValue($0.value, forHTTPHeaderField: $0.key)
        }

        let (data, response) = try await session.data(for: request)

        guard let http = response as? HTTPURLResponse else {
            throw URLError(.badServerResponse)
        }

        return {{ .realms.ActionName }}Response(
            statusCode: http.statusCode,
            headers: http.allHeaderFields.reduce(into: [:]) { acc, item in
                if let k = item.key as? String,
                   let v = item.value as? String {
                    acc[k] = v
                }
            },
            payload: data
        )
    }
}

{{ if .realms.RequestClass }}
{{ b2s .realms.RequestClass.ActualScript }}
{{ end }}

{{ if .realms.ResponseClass }}
{{ b2s .realms.ResponseClass.ActualScript }}
{{ end }}
`

	// no-client: only the types of the request and the response.
	const typesTmpl = `{{ if or .realms.RequestClass .realms.ResponseClass }}import Foundation
{{ if .realms.RequestClass }}
{{ b2s .realms.RequestClass.ActualScript }}
{{ end }}
{{ if .realms.ResponseClass }}
{{ b2s .realms.ResponseClass.ActualScript }}
{{ end }}
{{ end }}`

	chosen := tmpl
	if ctx.HasTag(NoClient) {
		chosen = typesTmpl
	}

	t := template.Must(template.New("action").Funcs(core.CommonMap).Parse(chosen))

	var buf bytes.Buffer
	if err := t.Execute(&buf, core.H{
		"action":      action,
		"safeUrl":     core.RemoveTypeAnnotations(action.GetUrl()),
		"methodUpper": action.MethodUpper(),
		"realms":      realms,
	}); err != nil {
		return nil, err
	}

	res.ActualScript = buf.Bytes()
	res.SuggestedFileName = realms.ActionName
	res.SuggestedExtension = ".swift"
	res.CodeChunkDependensies = deps

	return res, nil
}
