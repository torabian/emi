package org.example.inventory
import emikot.Maybe
import emikot.MaybeField
import kotlinx.serialization.*
import kotlinx.serialization.json.*
  // The base class definition for categoryOptionalDto
@Serializable
data class CategoryOptionalDto (
		@SerialName("uniqueId")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val uniqueId: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("name")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val name: MaybeField<String>  = MaybeField(Maybe.Absent),
)