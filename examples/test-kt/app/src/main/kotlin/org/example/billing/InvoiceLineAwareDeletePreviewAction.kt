package org.example.billing
import emikot.ClientContext
import emikot.GResponse
import emikot.Maybe
import emikot.MaybeField
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.*
import kotlinx.serialization.json.*
import okhttp3.*
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.RequestBody.Companion.toRequestBody
/**
 * Action to communicate with the action InvoiceLineAwareDeletePreviewAction
 */
data class InvoiceLineAwareDeletePreviewActionMeta(
    val name: String = "InvoiceLineAwareDeletePreviewAction",
    val url: String = "/invoiceLine/delete-preview",
    val method: String = "get"
)
/*data class InvoiceLineAwareDeletePreviewActionRequest(val call: io.ktor.server.application.ApplicationCall)*/
data class InvoiceLineAwareDeletePreviewActionResponse(
    val statusCode: Int = 200,
    val headers: Map<String, String> = emptyMap(),
    val rawBody: String? = null,
    val payload: GResponse<InvoiceLineAwareDeletePreviewActionRes>? = null
)
object InvoiceLineAwareDeletePreviewActionClient {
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
    // compute() actually serializes no body (this action has none)
    // via kotlinx.serialization before sending, and decodes the raw response body
    // into GResponse<InvoiceLineAwareDeletePreviewActionRes> once the call returns -
    // both ends are real, not stubbed.
    suspend fun compute(
		query: Map<String, String> = emptyMap(),
		headers: Map<String, String> = emptyMap()
		,
		// for this call only: another device or account, without touching the context every other caller shares
		clientContext: ClientContext? = null
	): InvoiceLineAwareDeletePreviewActionResponse =
        withContext(Dispatchers.IO) {
            val meta = InvoiceLineAwareDeletePreviewActionMeta()
            // Falls back to the app-wide ClientContext.Default when this client's own
            // .context hasn't been set - see ClientContext's doc comment (common.kt)
            // and the "Client context & authentication" Kotlin doc page.
            val effectiveContext = clientContext ?: context ?: ClientContext.Default
            var url = buildUrl(effectiveContext.baseUrl, meta.url, query)
            // OkHttp refuses a POST / PUT / PATCH with no body at all: an action which sends nothing sends an empty one.
            val emptyBody: RequestBody? = if (meta.method.uppercase() in listOf("POST", "PUT", "PATCH")) "".toRequestBody(jsonType) else null
            val body0: RequestBody? = emptyBody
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
                val parsedPayload: GResponse<InvoiceLineAwareDeletePreviewActionRes>? = rawBody?.let {
                    when {
                        it.isEmpty() -> null
                        resp.isSuccessful -> emikot.EmiResponseJson.decodeFromString<GResponse<InvoiceLineAwareDeletePreviewActionRes>>(it)
                        // an error may not have the shape of the answer: statusCode and rawBody still say what happened
                        else -> runCatching { emikot.EmiResponseJson.decodeFromString<GResponse<InvoiceLineAwareDeletePreviewActionRes>>(it) }.getOrNull()
                    }
                }
                InvoiceLineAwareDeletePreviewActionResponse(
                    statusCode = resp.code,
                    headers = resp.headers.toMap(),
                    rawBody = rawBody,
                    payload = parsedPayload
                )
            }
        }
}
  // The base class definition for invoiceLineAwareDeletePreviewActionRes
@Serializable
data class InvoiceLineAwareDeletePreviewActionRes (
		@SerialName("message")  val message: String  = "",
		@SerialName("affected")  val affected: List<InvoiceLineAwareDeletePreviewActionResAffected>  = emptyList(),
)
  // The base class definition for affected
@Serializable
data class InvoiceLineAwareDeletePreviewActionResAffected (
		@SerialName("relation")  val relation: String  = "",
		@SerialName("count")  val count: Long  = 0,
)