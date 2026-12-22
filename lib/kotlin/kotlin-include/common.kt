package emikot

import kotlinx.serialization.*
import kotlinx.serialization.json.*
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.*
import kotlinx.serialization.json.*
import kotlinx.serialization.descriptors.*
import kotlinx.serialization.encoding.*

/**
 * The Json instance every generated action's compute() decodes its response with (see
 * kotlin-action-render.go/kotlin-action-reactive-render.go) - `coerceInputValues = true`
 * so a `null` for a non-nullable field (e.g. a Go nil slice/map, serialized as JSON
 * `null` rather than `[]`/`{}` - see CheckClassicPassportActionRes.flags: `List<String>`
 * on the Kotlin side, but sent back as `"flags":null` whenever empty) decodes to that
 * field's own default instead of throwing. The bare top-level `Json` object (used
 * everywhere else - dto en/decoding, FormState, etc.) intentionally stays strict.
 */
val EmiResponseJson: Json = Json { ignoreUnknownKeys = true; coerceInputValues = true }

@Serializable
sealed class Maybe<out T> {
    @Serializable
    @SerialName("absent")
    data object Absent : Maybe<Nothing>()

    @Serializable
    @SerialName("null")
    data object Null : Maybe<Nothing>()

    @Serializable
    @SerialName("value")
    data class Value<T>(val v: T) : Maybe<T>()
}

/**
 * `valueSerializer` is the serializer of T, which the kotlinx.serialization plugin passes for the MaybeField<T> at hand: a MaybeField<Boolean> is written as a json
 * boolean and read back as a Boolean, a MaybeField<SomeDto> as that object.
 */
class MaybeFieldSerializer<T>(private val valueSerializer: KSerializer<T>) : KSerializer<MaybeField<T>> {
    override val descriptor: SerialDescriptor =
        buildClassSerialDescriptor("MaybeField", valueSerializer.descriptor)

    @Suppress("UNCHECKED_CAST")
    override fun serialize(encoder: Encoder, value: MaybeField<T>) {
        val jsonEncoder = encoder as? JsonEncoder ?: error("JsonEncoder required")

        when (val v = value.value) {
            Maybe.Absent -> return   // <--- key will be omitted
            Maybe.Null -> jsonEncoder.encodeJsonElement(JsonNull)
            is Maybe.Value<*> -> jsonEncoder.encodeSerializableValue(valueSerializer, v.v as T)
        }
    }

    override fun deserialize(decoder: Decoder): MaybeField<T> {
        val jsonDecoder = decoder as? JsonDecoder ?: error("JsonDecoder required")
        val element = jsonDecoder.decodeJsonElement()
        if (element is JsonNull) return MaybeField(Maybe.Null)
        return MaybeField(Maybe.Value(jsonDecoder.json.decodeFromJsonElement(valueSerializer, element)))
    }
}

/**
 * A single HTTP/WebSocket request's url + headers, right before it's sent - the shape
 * ClientContext.onRequest is handed, and expected to return (possibly transformed).
 */
data class ClientRequestSpec(
    val url: String,
    val headers: Map<String, String>,
)

/**
 * Per-client (or, via ClientContext.Default, app-wide) request configuration for every
 * generated <Action>Client/reactive action object - the same role FetchxContext/
 * FetchxProvider play for the JS/TS SDK (see lib/js/ts-sdk/common/fetchx.ts): a base
 * URL prefix, headers merged into every request, and an `onRequest` interceptor hook
 * for anything more dynamic (a fresh auth token per request, request signing,
 * logging) - see the "Client context & authentication" Kotlin doc page and
 * examples/test-kt for a full worked example wiring this up with AuthState.
 *
 * Every generated action reads `context ?: ClientContext.Default` (see
 * kotlin-action-render.go/kotlin-action-reactive-render.go), so setting
 * `ClientContext.Default` once (e.g. at app startup) is enough for every action to
 * pick it up - assigning a client's own `.context` only when that one call needs to
 * deviate from the app-wide default.
 */
data class ClientContext(
    val baseUrl: String = "",
    val defaultHeaders: Map<String, String> = emptyMap(),
    val onRequest: ((ClientRequestSpec) -> ClientRequestSpec)? = null,
    /**
     * The OkHttpClient requests and websockets are made with; null is the action's own default one. For what is a property of the client rather than of one request:
     * timeouts, TLS, interceptors, or the network to go over (on Android, `socketFactory(network.socketFactory)` reaches a Wi-Fi which has no internet).
     */
    val httpClient: okhttp3.OkHttpClient? = null,
) {
    companion object {
        /**
         * The app-wide fallback every generated <Action>Client/reactive action object
         * uses when its own `context` var is left null.
         */
        var Default: ClientContext = ClientContext()
    }

    /**
     * Merges `headers` (the compute()/Create() call's own explicit headers argument)
     * over defaultHeaders - explicit call-site headers win on conflict, matching
     * FetchxContext.apply()'s merge order - then runs `onRequest` if set.
     */
    fun resolve(url: String, headers: Map<String, String>): ClientRequestSpec {
        val spec = ClientRequestSpec(url, defaultHeaders + headers)
        return onRequest?.invoke(spec) ?: spec
    }
}


// 2️⃣ Field wrapper with serializer
@Serializable(with = MaybeFieldSerializer::class)
data class MaybeField<T>(val value: Maybe<T> = Maybe.Absent) {
	override fun toString(): String = when (value) {
        is Maybe.Absent -> ""              // optional: treat absent as empty string
        is Maybe.Null -> "null"            // optional
        is Maybe.Value -> value.v.toString()
    }
}

// The base class definition for giantDto
@Serializable
data class GiantDto(
    @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER) @SerialName("firstName") var firstName: MaybeField<String> = MaybeField(Maybe.Absent)
) {
	fun toJson(pretty: Boolean = false): String {
        val json = Json {
            encodeDefaults = false      // omit Maybe.Absent
            prettyPrint = pretty
        }
        return json.encodeToString(this)
    }

	override fun toString(): String {
		return this.toJson()
	}

}
