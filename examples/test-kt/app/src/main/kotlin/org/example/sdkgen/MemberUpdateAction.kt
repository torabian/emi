package unknownpackage
import emikot.ClientContext
import emikot.GResponse
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.*
import kotlinx.serialization.json.*
import okhttp3.*
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
/**
 * Action to communicate with the action MemberUpdateAction
 */
data class MemberUpdateActionMeta(
    val name: String = "MemberUpdateAction",
    val url: String = "/member/:uniqueId",
    val method: String = "patch"
)
/*data class MemberUpdateActionRequest(val call: io.ktor.server.application.ApplicationCall)*/
data class MemberUpdateActionResponse(
    val statusCode: Int = 200,
    val headers: Map<String, String> = emptyMap(),
    val rawBody: String? = null,
    val payload: GResponse<MemberDto>? = null
)
	/**
 * Path parameters for MemberUpdateAction
 */
data class MemberUpdateActionPathParameter (
	var UniqueId: String,
)
// Converts a placeholder url, and applies the parameters to it.
fun MemberUpdateActionPathParameterApply(params: MemberUpdateActionPathParameter, templateUrl: String): String {
	var url = templateUrl
		url = url.replace(":uniqueId", params.UniqueId)
	return url
}
object MemberUpdateActionClient {
	public var context: ClientContext? = null
    private val client = OkHttpClient()
    private val jsonType = "application/json".toMediaType()
    fun buildUrl(base: String, path: String, query: Map<String, String>): String {
        val baseUrl = base.toHttpUrl()   // parses full URL like "http://asdasda/"
        val urlBuilder = baseUrl
            .newBuilder()
            .encodedPath(path)
        query.forEach { (k, v) ->
            urlBuilder.addQueryParameter(k, v)
        }
        return urlBuilder.build().toString()
    }
    // compute() actually serializes the typed MemberOptionalDto body
    // via kotlinx.serialization before sending, and decodes the raw response body
    // into GResponse<MemberDto> once the call returns -
    // both ends are real, not stubbed.
    suspend fun compute(
		path: MemberUpdateActionPathParameter,
		query: Map<String, String> = emptyMap(),
		headers: Map<String, String> = emptyMap()
		, body: MemberOptionalDto? = null,
		// for this call only: another device or account, without touching the context every other caller shares
		clientContext: ClientContext? = null
	): MemberUpdateActionResponse =
        withContext(Dispatchers.IO) {
            val meta = MemberUpdateActionMeta()
            // Falls back to the app-wide ClientContext.Default when this client's own
            // .context hasn't been set - see ClientContext's doc comment (common.kt)
            // and the "Client context & authentication" Kotlin doc page.
            val effectiveContext = clientContext ?: context ?: ClientContext.Default
            var url = buildUrl(effectiveContext.baseUrl, meta.url, query)
            	url = MemberUpdateActionPathParameterApply(path, url)
            // OkHttp refuses a POST / PUT / PATCH with no body at all: an action which sends nothing sends an empty one.
            val emptyBody: RequestBody? = if (meta.method.uppercase() in listOf("POST", "PUT", "PATCH")) "".toRequestBody(jsonType) else null
            val body0: RequestBody? = body?.let { Json.encodeToString(it).toRequestBody(jsonType) } ?: emptyBody
            // Merges defaultHeaders under the explicit headers argument, then runs
            // ClientContext.onRequest if set (e.g. injecting a fresh auth token).
            val resolved = effectiveContext.resolve(url, headers)
            val requestBuilder = Request.Builder()
                .url(resolved.url)
                // HTTP methods are conventionally sent uppercase (meta.method itself
                // stays exactly as declared in the .emi.yml, e.g. "get"/"post", for
                // backwards-compat with anything already reading it) - some servers
                // are strict about it, and OkHttp itself special-cases request-body
                // permission (HttpMethod.permitsRequestBody/...) on the uppercase form.
                .method(meta.method.uppercase(), body0)
                .addHeader("Accept", "application/json")
            resolved.headers.forEach { (k, v) -> requestBuilder.addHeader(k, v) }
            (effectiveContext.httpClient ?: client).newCall(requestBuilder.build()).execute().use { resp ->
                val rawBody = resp.body?.string()
                val parsedPayload: GResponse<MemberDto>? = rawBody?.let {
                    when {
                        it.isEmpty() -> null
                        resp.isSuccessful -> emikot.EmiResponseJson.decodeFromString<GResponse<MemberDto>>(it)
                        // an error may not have the shape of the answer: statusCode and rawBody still say what happened
                        else -> runCatching { emikot.EmiResponseJson.decodeFromString<GResponse<MemberDto>>(it) }.getOrNull()
                    }
                }
                MemberUpdateActionResponse(
                    statusCode = resp.code,
                    headers = resp.headers.toMap(),
                    rawBody = rawBody,
                    payload = parsedPayload
                )
            }
        }
}