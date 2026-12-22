package org.example.inventory
import emikot.Maybe
import emikot.MaybeField
import kotlinx.serialization.*
import kotlinx.serialization.json.*
import org.example.billing.InvoiceLineDto
import org.example.money.Money
  // The base class definition for productOptionalDto
@Serializable
data class ProductOptionalDto (
		@SerialName("uniqueId")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val uniqueId: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("title")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val title: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("sku")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val sku: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("active")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val active: MaybeField<Boolean>  = MaybeField(Maybe.Absent),
		@SerialName("featured")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val featured: MaybeField<Boolean>  = MaybeField(Maybe.Absent),
		@SerialName("viewCount")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val viewCount: MaybeField<Int>  = MaybeField(Maybe.Absent),
		@SerialName("viewCountOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val viewCountOpt: MaybeField<Int>  = MaybeField(Maybe.Absent),
		@SerialName("smallCount")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val smallCount: MaybeField<Int>  = MaybeField(Maybe.Absent),
		@SerialName("smallCountOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val smallCountOpt: MaybeField<Int>  = MaybeField(Maybe.Absent),
		@SerialName("bigCount")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val bigCount: MaybeField<Long>  = MaybeField(Maybe.Absent),
		@SerialName("bigCountOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val bigCountOpt: MaybeField<Long>  = MaybeField(Maybe.Absent),
		@SerialName("ratio32")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val ratio32: MaybeField<Float>  = MaybeField(Maybe.Absent),
		@SerialName("ratio32Opt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val ratio32Opt: MaybeField<Float>  = MaybeField(Maybe.Absent),
		@SerialName("ratio64")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val ratio64: MaybeField<Double>  = MaybeField(Maybe.Absent),
		@SerialName("ratio64Opt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val ratio64Opt: MaybeField<Double>  = MaybeField(Maybe.Absent),
		@SerialName("status")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val status: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("statusOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val statusOpt: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("tags")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val tags: MaybeField<List<String>>  = MaybeField(Maybe.Absent),
		@SerialName("tagsOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val tagsOpt: MaybeField<List<String>>  = MaybeField(Maybe.Absent),
		@SerialName("labelsMeta")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val labelsMeta: MaybeField<Map<String, String>>  = MaybeField(Maybe.Absent),
		@SerialName("labelsMetaOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val labelsMetaOpt: MaybeField<Map<String, String>>  = MaybeField(Maybe.Absent),
		@SerialName("gallery")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val gallery: MaybeField<List<ProductOptionalDtoGallery>>  = MaybeField(Maybe.Absent),
		@SerialName("galleryOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val galleryOpt: MaybeField<List<ProductOptionalDtoGalleryOpt>>  = MaybeField(Maybe.Absent),
		@SerialName("specs")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val specs: MaybeField<ProductOptionalDtoSpecs>  = MaybeField(Maybe.Absent),
		@SerialName("price")  val price: Money ,
		@SerialName("misc")  @Serializable(with = emikot.AnySerializer::class)  val misc: Any ,
		@SerialName("category")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val category: MaybeField<CategoryDto>  = MaybeField(Maybe.Absent),
		@SerialName("invoiceLines")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val invoiceLines: MaybeField<List<InvoiceLineDto>>  = MaybeField(Maybe.Absent),
)
  // The base class definition for gallery
@Serializable
data class ProductOptionalDtoGallery (
		@SerialName("uniqueId")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val uniqueId: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("url")  val url: String  = "",
)
  // The base class definition for galleryOpt
@Serializable
data class ProductOptionalDtoGalleryOpt (
		@SerialName("uniqueId")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val uniqueId: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("url")  val url: String  = "",
)
  // The base class definition for specs
@Serializable
data class ProductOptionalDtoSpecs (
		@SerialName("weightGrams")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val weightGrams: MaybeField<Int>  = MaybeField(Maybe.Absent),
)