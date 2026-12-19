package core

// The emi binary encoding of a dto: a compact alternative to json for the dtos (and action request/response bodies)
// made of numbers, booleans, strings and objects of those. Every target which supports it plans the bytes with
// PlanBinaryLayout, so all of them agree on the wire; the format is described in .claude/rules/binary-dto.md.
//
//	[ bit block ][ numbers ][ variable part ]
//
//	bit block  one bit per bool field (its value) and one per nullable field (1 = has a value), assigned in the
//	           order the fields are declared: a nullable field takes its presence bit first, then a bool its value
//	           bit. Bit i is byte i/8, mask 1<<(i%8). ceil(bits/8) bytes, none when there are no bits.
//	numbers    every int/float field in declaration order, fixed width, little endian: int and int32 4 bytes (two's
//	           complement), int64 8, float32 4 and float64 8 (IEEE 754 bits). A nullable number without a value
//	           takes no bytes.
//	variable   every string and object field in declaration order: a string is its UTF-8 byte length as an unsigned
//	           LEB128 varint, then the bytes; an object is the child's own whole message, inline (it knows its own
//	           length, so it has no prefix). A nullable one without a value takes no bytes. A struct with no string
//	           and no object has no variable part, so its bytes are those of version 1.
//
// There are no field names, no tags and no header: both sides have to compile the same dto, so a field may only be
// appended to a dto both sides have been rebuilt with. Over http the format is chosen with the media type
// EmiBinaryContentType: the Content-Type of a binary request body, the Accept of a request which wants a binary answer.

// EmiBinaryContentType is the media type of a body in the emi binary encoding.
const EmiBinaryContentType = "application/x-emi-binary"

type BinaryFieldKind int

const (
	BinaryBool BinaryFieldKind = iota
	BinaryInt32
	BinaryInt64
	BinaryFloat32
	BinaryFloat64
	// BinaryString and BinaryObject live in the variable part, after every number.
	BinaryString
	BinaryObject
)

// Width is the number of bytes the value takes in the numbers part (0 for a bool, which lives in the bit block).
func (k BinaryFieldKind) Width() int {
	switch k {
	case BinaryInt32, BinaryFloat32:
		return 4
	case BinaryInt64, BinaryFloat64:
		return 8
	}
	return 0
}

func (k BinaryFieldKind) IsFloat() bool { return k == BinaryFloat32 || k == BinaryFloat64 }

// IsNumber: an int or float, in the numbers part.
func (k BinaryFieldKind) IsNumber() bool { return k.Width() > 0 }

// IsVariable: a string or an object, in the variable part.
func (k BinaryFieldKind) IsVariable() bool { return k == BinaryString || k == BinaryObject }

type BinaryLayoutField struct {
	Field    *EmiField
	Kind     BinaryFieldKind
	Nullable bool
	// PresenceBit is the bit saying a nullable field has a value; -1 for a field which is not nullable.
	PresenceBit int
	// ValueBit is the bit holding a bool's value; -1 for anything else.
	ValueBit int
	// Child is the layout of an object field's own struct (planned from Field.Fields); nil for anything else.
	Child *BinaryLayout
}

type BinaryLayout struct {
	Fields []BinaryLayoutField
	// BitCount bits, in BitBytes bytes at the start of the message.
	BitCount int
	BitBytes int
	// FixedSize: the bit block plus every number which is always there (not nullable): the least a message takes
	// before its variable part. NumbersEnd: the bit block plus every number, nullable ones too; the variable part
	// starts there in a message which has every nullable number.
	FixedSize  int
	NumbersEnd int
	// Bounded: no string anywhere in the struct or its objects, so a message has a most size: MaxSize, a buffer of
	// it always fits. MaxSize is 0 when the struct is not bounded.
	Bounded bool
	MaxSize int
	// HasFloat, HasString, HasObject: the struct itself (not its objects) has such a field.
	HasFloat  bool
	HasString bool
	HasObject bool
}

// HasVariable: the struct has a variable part (a string or an object field).
func (l *BinaryLayout) HasVariable() bool { return l.HasString || l.HasObject }

// BitMask is the byte and the mask of bit i of the bit block.
func BitMask(bit int) (byteIndex int, mask uint8) {
	return bit / 8, uint8(1) << uint(bit%8)
}

func binaryKindOf(t FieldType) (BinaryFieldKind, bool, bool) {
	switch t {
	case FieldTypeBool:
		return BinaryBool, false, true
	case FieldTypeBoolNullable:
		return BinaryBool, true, true
	case FieldTypeInt, FieldTypeInt32:
		return BinaryInt32, false, true
	case FieldTypeIntNullable, FieldTypeInt32Nullable:
		return BinaryInt32, true, true
	case FieldTypeInt64:
		return BinaryInt64, false, true
	case FieldTypeInt64Nullable:
		return BinaryInt64, true, true
	case FieldTypeFloat32:
		return BinaryFloat32, false, true
	case FieldTypeFloat32Nullable:
		return BinaryFloat32, true, true
	case FieldTypeFloat64:
		return BinaryFloat64, false, true
	case FieldTypeFloat64Nullable:
		return BinaryFloat64, true, true
	case FieldTypeString:
		return BinaryString, false, true
	case FieldTypeStringNullable:
		return BinaryString, true, true
	case FieldTypeObject:
		return BinaryObject, false, true
	case FieldTypeObjectNullable:
		return BinaryObject, true, true
	}
	return 0, false, false
}

// PlanBinaryLayout gives the binary layout of a struct made of fields. An object field is planned too (its Child):
// the struct is encodable only when every object in it is. ok is false when the struct can not be encoded this way:
// it (or an object in it) has no fields, or a field which is not a number, bool, string or object (enum, array,
// map, relation, complex...).
func PlanBinaryLayout(fields []*EmiField) (layout *BinaryLayout, ok bool) {
	layout = &BinaryLayout{}
	bit := 0
	for _, f := range fields {
		if f == nil {
			continue
		}
		if f.Complex != "" {
			return nil, false
		}
		kind, nullable, eligible := binaryKindOf(f.Type)
		if !eligible {
			return nil, false
		}
		lf := BinaryLayoutField{Field: f, Kind: kind, Nullable: nullable, PresenceBit: -1, ValueBit: -1}
		if kind == BinaryObject {
			child, childOk := PlanBinaryLayout(f.Fields)
			if !childOk {
				return nil, false
			}
			lf.Child = child
			layout.HasObject = true
		}
		if kind == BinaryString {
			layout.HasString = true
		}
		if nullable {
			lf.PresenceBit = bit
			bit++
		}
		if kind == BinaryBool {
			lf.ValueBit = bit
			bit++
		}
		if kind.IsFloat() {
			layout.HasFloat = true
		}
		layout.Fields = append(layout.Fields, lf)
	}
	if len(layout.Fields) == 0 {
		return nil, false
	}
	layout.BitCount = bit
	layout.BitBytes = (bit + 7) / 8
	layout.FixedSize = layout.BitBytes
	layout.NumbersEnd = layout.BitBytes
	layout.Bounded = !layout.HasString
	for _, lf := range layout.Fields {
		layout.NumbersEnd += lf.Kind.Width()
		if !lf.Nullable {
			layout.FixedSize += lf.Kind.Width()
		}
		if lf.Child != nil && !lf.Child.Bounded {
			layout.Bounded = false
		}
	}
	if layout.Bounded {
		layout.MaxSize = layout.NumbersEnd
		for _, lf := range layout.Fields {
			if lf.Child != nil {
				layout.MaxSize += lf.Child.MaxSize
			}
		}
	}
	return layout, true
}
