package emikot

import kotlinx.serialization.json.JsonPrimitive

/**
 * Plain-string projection of a MaybeField's current value, used by every generated
 * <Dto>FormState.fromDto() (see kotlin-form-state.go, --tags android-forms) to seed the
 * MutableState<String> of a nullable string or scalar field. Absent and null are "".
 * Lists, maps and dtos do not go through here: fromDto() encodes those as json.
 */
fun <T> MaybeField<T>.toDisplayString(): String {
    return when (val v = this.value) {
        is Maybe.Value<*> -> when (val inner = v.v) {
            is JsonPrimitive -> inner.content
            null -> ""
            else -> inner.toString()
        }
        else -> ""
    }
}
