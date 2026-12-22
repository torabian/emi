package unknownpackage
import emikot.Maybe
import emikot.MaybeField
import kotlinx.serialization.*
import kotlinx.serialization.json.*
  // The base class definition for memberOptionalDto
@Serializable
data class MemberOptionalDto (
		@SerialName("uniqueId")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val uniqueId: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("fullName")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val fullName: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("email")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val email: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("active")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val active: MaybeField<Boolean>  = MaybeField(Maybe.Absent),
		@SerialName("score")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val score: MaybeField<Int>  = MaybeField(Maybe.Absent),
		@SerialName("team")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val team: MaybeField<TeamDto>  = MaybeField(Maybe.Absent),
		@SerialName("badges")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val badges: MaybeField<List<MemberOptionalDtoBadges>>  = MaybeField(Maybe.Absent),
)
  // The base class definition for badges
@Serializable
data class MemberOptionalDtoBadges (
		@SerialName("uniqueId")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val uniqueId: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("label")  val label: String  = "",
)