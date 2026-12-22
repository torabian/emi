package org.example.inventory
import emikot.Maybe
import emikot.MaybeField
import kotlinx.serialization.*
import kotlinx.serialization.json.*
import org.example.billing.InvoiceLineDto
import org.example.money.Money
  // The base class definition for productDto
@Serializable
data class ProductDto (
		@SerialName("uniqueId")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val uniqueId: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("title")  val title: String  = "",
		@SerialName("sku")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val sku: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("active")  val active: Boolean  = false,
		@SerialName("featured")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val featured: MaybeField<Boolean>  = MaybeField(Maybe.Absent),
		@SerialName("viewCount")  val viewCount: Int  = 0,
		@SerialName("viewCountOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val viewCountOpt: MaybeField<Int>  = MaybeField(Maybe.Absent),
		@SerialName("smallCount")  val smallCount: Int  = 0,
		@SerialName("smallCountOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val smallCountOpt: MaybeField<Int>  = MaybeField(Maybe.Absent),
		@SerialName("bigCount")  val bigCount: Long  = 0,
		@SerialName("bigCountOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val bigCountOpt: MaybeField<Long>  = MaybeField(Maybe.Absent),
		@SerialName("ratio32")  val ratio32: Float  = 0.0f,
		@SerialName("ratio32Opt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val ratio32Opt: MaybeField<Float>  = MaybeField(Maybe.Absent),
		@SerialName("ratio64")  val ratio64: Double  = 0.0,
		@SerialName("ratio64Opt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val ratio64Opt: MaybeField<Double>  = MaybeField(Maybe.Absent),
		@SerialName("status")  val status: String  = "",
		@SerialName("statusOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val statusOpt: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("tags")  val tags: List<String>  = emptyList(),
		@SerialName("tagsOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val tagsOpt: MaybeField<List<String>>  = MaybeField(Maybe.Absent),
		@SerialName("labelsMeta")  val labelsMeta: Map<String, String>  = emptyMap(),
		@SerialName("labelsMetaOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val labelsMetaOpt: MaybeField<Map<String, String>>  = MaybeField(Maybe.Absent),
		@SerialName("gallery")  val gallery: List<ProductDtoGallery>  = emptyList(),
		@SerialName("galleryOpt")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val galleryOpt: MaybeField<List<ProductDtoGalleryOpt>>  = MaybeField(Maybe.Absent),
		@SerialName("specs")  val specs:  ProductDtoSpecs ,
		@SerialName("price")  val price: Money ,
		@SerialName("misc")  @Serializable(with = emikot.AnySerializer::class)  val misc: Any ,
		@SerialName("category")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val category: MaybeField<CategoryDto>  = MaybeField(Maybe.Absent),
		@SerialName("invoiceLines")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val invoiceLines: MaybeField<List<InvoiceLineDto>>  = MaybeField(Maybe.Absent),
)
  // The base class definition for gallery
@Serializable
data class ProductDtoGallery (
		@SerialName("url")  val url: String  = "",
)
  // The base class definition for galleryOpt
@Serializable
data class ProductDtoGalleryOpt (
		@SerialName("url")  val url: String  = "",
)
  // The base class definition for specs
@Serializable
data class ProductDtoSpecs (
		@SerialName("weightGrams")  val weightGrams: Int  = 0,
)