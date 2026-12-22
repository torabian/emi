package org.example.billing
import emikot.Maybe
import emikot.MaybeField
import kotlinx.serialization.*
import kotlinx.serialization.json.*
import org.example.inventory.ProductDto
import org.example.money.Money
  // The base class definition for invoiceLineOptionalDto
@Serializable
data class InvoiceLineOptionalDto (
		@SerialName("uniqueId")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val uniqueId: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("description")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val description: MaybeField<String>  = MaybeField(Maybe.Absent),
		@SerialName("quantity")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val quantity: MaybeField<Int>  = MaybeField(Maybe.Absent),
		@SerialName("unitPrice")  val unitPrice: Money ,
		@SerialName("product")  @OptIn(ExperimentalSerializationApi::class) @EncodeDefault(EncodeDefault.Mode.NEVER)  val product: MaybeField<ProductDto>  = MaybeField(Maybe.Absent),
)