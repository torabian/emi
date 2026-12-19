// The emi binary encoding of a struct (see lib/core/binary-layout.go for the format): every struct made of numbers,
// booleans, strings and objects of those gets AppendEmiBinary / MarshalEmiBinary / UnmarshalEmiBinary, which emigo uses for the
// application/x-emi-binary bodies of the actions (BindGinRequestBody, RenderGinResult and their net/http twins).
// Off with --tags no-binary.
package golang

import (
	"fmt"
	"strings"

	"github.com/torabian/emi/lib/core"
)

// goBinaryScalar is the go type of a field of the layout, without the Nullable wrapper.
func goBinaryScalar(f *core.EmiField) string {
	return strings.TrimSuffix(string(f.Type), "?")
}

// goBinaryPut is the statement appending the number `value` (of go type scalar) to b.
func goBinaryPut(k core.BinaryFieldKind, scalar, value string) string {
	switch k {
	case core.BinaryInt32:
		if scalar != "int32" {
			value = "int32(" + value + ")"
		}
		return fmt.Sprintf("b = binary.LittleEndian.AppendUint32(b, uint32(%s))", value)
	case core.BinaryInt64:
		return fmt.Sprintf("b = binary.LittleEndian.AppendUint64(b, uint64(%s))", value)
	case core.BinaryFloat32:
		return fmt.Sprintf("b = binary.LittleEndian.AppendUint32(b, math.Float32bits(%s))", value)
	case core.BinaryFloat64:
		return fmt.Sprintf("b = binary.LittleEndian.AppendUint64(b, math.Float64bits(%s))", value)
	}
	return ""
}

// goBinaryGet is the expression (of go type scalar) reading the number at data[p:].
func goBinaryGet(k core.BinaryFieldKind, scalar string) string {
	switch k {
	case core.BinaryInt32:
		read := "int32(binary.LittleEndian.Uint32(data[p:]))"
		if scalar != "int32" {
			read = scalar + "(" + read + ")"
		}
		return read
	case core.BinaryInt64:
		return "int64(binary.LittleEndian.Uint64(data[p:]))"
	case core.BinaryFloat32:
		return "math.Float32frombits(binary.LittleEndian.Uint32(data[p:]))"
	case core.BinaryFloat64:
		return "math.Float64frombits(binary.LittleEndian.Uint64(data[p:]))"
	}
	return ""
}

// goBinaryHasAlias: an object somewhere under the struct typeName renders as an alias of another type (an interface's
// nested class, GoCommonStructContext.Aliases), which may have no binary methods.
func goBinaryHasAlias(typeName string, layout *core.BinaryLayout, aliases map[string]string) bool {
	for _, lf := range layout.Fields {
		if lf.Child == nil {
			continue
		}
		child := typeName + core.ToUpper(lf.Field.Name)
		if _, ok := aliases[child]; ok || goBinaryHasAlias(child, lf.Child, aliases) {
			return true
		}
	}
	return false
}

// renderGoBinary renders the binary methods of the struct typeName, or "" when its fields can not be encoded so.
// usesMath tells the caller to import math (a float field); usesEncoding to import encoding/binary. The struct of an
// object field is typeName + the field's name, as goRenderStructs names it; it gets its own methods.
//
// A nullable field which is unset or null has no value on the wire (its has-value bit is 0); decoding gives back
// an unset Nullable then, the same as a json body without the key.
func renderGoBinary(typeName string, fields []*core.EmiField, aliases map[string]string) (code string, usesMath, usesEncoding bool) {
	layout, ok := core.PlanBinaryLayout(fields)
	if !ok || goBinaryHasAlias(typeName, layout, aliases) {
		return "", false, false
	}
	childType := func(lf core.BinaryLayoutField) string { return typeName + core.ToUpper(lf.Field.Name) }

	var enc, dec strings.Builder
	if layout.BitBytes > 0 {
		fmt.Fprintf(&enc, "\tvar bits [%d]byte\n", layout.BitBytes)
	}
	for _, lf := range layout.Fields {
		member := "x." + lf.Field.PublicName()
		switch {
		case lf.Kind == core.BinaryBool && lf.Nullable:
			pi, pm := core.BitMask(lf.PresenceBit)
			vi, vm := core.BitMask(lf.ValueBit)
			fmt.Fprintf(&enc, "\tif v := %s.Ptr(); v != nil {\n\t\tbits[%d] |= 0x%02X\n\t\tif *v {\n\t\t\tbits[%d] |= 0x%02X\n\t\t}\n\t}\n", member, pi, pm, vi, vm)
		case lf.Kind == core.BinaryBool:
			vi, vm := core.BitMask(lf.ValueBit)
			fmt.Fprintf(&enc, "\tif %s {\n\t\tbits[%d] |= 0x%02X\n\t}\n", member, vi, vm)
		case lf.Nullable:
			pi, pm := core.BitMask(lf.PresenceBit)
			fmt.Fprintf(&enc, "\tif %s.Ptr() != nil {\n\t\tbits[%d] |= 0x%02X\n\t}\n", member, pi, pm)
		}
	}
	if layout.BitBytes > 0 {
		enc.WriteString("\tb = append(b, bits[:]...)\n")
	}
	for _, lf := range layout.Fields {
		if !lf.Kind.IsNumber() {
			continue
		}
		usesEncoding = true
		member := "x." + lf.Field.PublicName()
		scalar := goBinaryScalar(lf.Field)
		if lf.Nullable {
			fmt.Fprintf(&enc, "\tif v := %s.Ptr(); v != nil {\n\t\t%s\n\t}\n", member, goBinaryPut(lf.Kind, scalar, "*v"))
		} else {
			fmt.Fprintf(&enc, "\t%s\n", goBinaryPut(lf.Kind, scalar, member))
		}
		if lf.Kind.IsFloat() {
			usesMath = true
		}
	}
	for _, lf := range layout.Fields {
		member := "x." + lf.Field.PublicName()
		switch {
		case lf.Kind == core.BinaryString && lf.Nullable:
			usesEncoding = true
			fmt.Fprintf(&enc, "\tif v := %s.Ptr(); v != nil {\n\t\tb = binary.AppendUvarint(b, uint64(len(*v)))\n\t\tb = append(b, *v...)\n\t}\n", member)
		case lf.Kind == core.BinaryString:
			usesEncoding = true
			fmt.Fprintf(&enc, "\tb = binary.AppendUvarint(b, uint64(len(%[1]s)))\n\tb = append(b, %[1]s...)\n", member)
		case lf.Kind == core.BinaryObject && lf.Nullable:
			fmt.Fprintf(&enc, "\tif v := %s.Ptr(); v != nil {\n\t\tb = v.AppendEmiBinary(b)\n\t}\n", member)
		case lf.Kind == core.BinaryObject:
			fmt.Fprintf(&enc, "\tb = %s.AppendEmiBinary(b)\n", member)
		}
	}

	// the decoder: the bit block and the numbers, whose length the has-value bits give, then the variable part
	if layout.FixedSize > 0 {
		fmt.Fprintf(&dec, "\tif len(data) < %d {\n\t\treturn 0, &emigo.EmiBinaryLengthError{Type: %q, Got: len(data), Want: %d}\n\t}\n", layout.FixedSize, typeName, layout.FixedSize)
	}
	fmt.Fprintf(&dec, "\tneed := %d\n", layout.FixedSize)
	hasNullableNumber := false
	for _, lf := range layout.Fields {
		if lf.Nullable && lf.Kind.IsNumber() {
			hasNullableNumber = true
			i, m := core.BitMask(lf.PresenceBit)
			fmt.Fprintf(&dec, "\tif data[%d]&0x%02X != 0 {\n\t\tneed += %d\n\t}\n", i, m, lf.Kind.Width())
		}
	}
	if hasNullableNumber {
		fmt.Fprintf(&dec, "\tif len(data) < need {\n\t\treturn 0, &emigo.EmiBinaryLengthError{Type: %q, Got: len(data), Want: need}\n\t}\n", typeName)
	}

	numbers := 0
	for _, lf := range layout.Fields {
		if lf.Kind.IsNumber() {
			numbers++
		}
	}
	if numbers > 0 {
		fmt.Fprintf(&dec, "\tp := %d\n", layout.BitBytes)
	}
	seen := 0
	for _, lf := range layout.Fields {
		member := "x." + lf.Field.PublicName()
		scalar := goBinaryScalar(lf.Field)
		switch {
		case lf.Kind == core.BinaryBool:
			vi, vm := core.BitMask(lf.ValueBit)
			value := fmt.Sprintf("data[%d]&0x%02X != 0", vi, vm)
			if lf.Nullable {
				pi, pm := core.BitMask(lf.PresenceBit)
				fmt.Fprintf(&dec, "\tif data[%d]&0x%02X != 0 {\n\t\t%s = emigo.NullableOf(%s)\n\t} else {\n\t\t%s.Reset()\n\t}\n", pi, pm, member, value, member)
			} else {
				fmt.Fprintf(&dec, "\t%s = %s\n", member, value)
			}
		case lf.Kind.IsNumber():
			seen++
			advance := ""
			if seen < numbers {
				advance = fmt.Sprintf("\n\tp += %d", lf.Kind.Width())
			}
			if lf.Nullable {
				pi, pm := core.BitMask(lf.PresenceBit)
				inner := ""
				if seen < numbers {
					inner = fmt.Sprintf("\n\t\tp += %d", lf.Kind.Width())
				}
				fmt.Fprintf(&dec, "\tif data[%d]&0x%02X != 0 {\n\t\t%s = emigo.NullableOf(%s)%s\n\t} else {\n\t\t%s.Reset()\n\t}\n", pi, pm, member, goBinaryGet(lf.Kind, scalar), inner, member)
			} else {
				fmt.Fprintf(&dec, "\t%s = %s%s\n", member, goBinaryGet(lf.Kind, scalar), advance)
			}
		}
	}
	if layout.HasVariable() {
		dec.WriteString("\tat := need\n")
		for _, lf := range layout.Fields {
			member := "x." + lf.Field.PublicName()
			var read, set string
			switch lf.Kind {
			case core.BinaryString:
				read = fmt.Sprintf("s, k, err := emigo.ReadEmiBinaryString(data[at:], %q)\n\t\tif err != nil {\n\t\t\treturn 0, err\n\t\t}\n\t\tat += k", typeName+"."+lf.Field.PublicName())
				set = "s"
			case core.BinaryObject:
				read = fmt.Sprintf("var v %s\n\t\tk, err := v.DecodeEmiBinary(data[at:])\n\t\tif err != nil {\n\t\t\treturn 0, err\n\t\t}\n\t\tat += k", childType(lf))
				set = "v"
			default:
				continue
			}
			if lf.Nullable {
				pi, pm := core.BitMask(lf.PresenceBit)
				fmt.Fprintf(&dec, "\tif data[%d]&0x%02X != 0 {\n\t\t%s\n\t\t%s = emigo.NullableOf(%s)\n\t} else {\n\t\t%s.Reset()\n\t}\n", pi, pm, read, member, set, member)
			} else {
				fmt.Fprintf(&dec, "\t{\n\t\t%s\n\t\t%s = %s\n\t}\n", read, member, set)
			}
		}
		dec.WriteString("\treturn at, nil\n")
	} else {
		dec.WriteString("\treturn need, nil\n")
	}

	maxDecl, capacity := "", fmt.Sprintf("%d", layout.NumbersEnd+64)
	if layout.Bounded {
		maxDecl = fmt.Sprintf("\n// %[1]sEmiBinaryMax is the most bytes %[1]s takes in the emi binary encoding (application/x-emi-binary).\nconst %[1]sEmiBinaryMax = %[2]d\n", typeName, layout.MaxSize)
		capacity = typeName + "EmiBinaryMax"
	}

	code = fmt.Sprintf(`%[5]s
// AppendEmiBinary appends x in the emi binary encoding to b: no field names, bools as bits, numbers fixed width,
// strings and objects after them.
func (x %[1]s) AppendEmiBinary(b []byte) []byte {
%[2]s	return b
}

// MarshalEmiBinary is x in the emi binary encoding (emigo.EmiBinaryMarshaler).
func (x %[1]s) MarshalEmiBinary() ([]byte, error) {
	return x.AppendEmiBinary(make([]byte, 0, %[6]s)), nil
}

// UnmarshalEmiBinary reads one whole message of the emi binary encoding into x (emigo.EmiBinaryUnmarshaler).
func (x *%[1]s) UnmarshalEmiBinary(data []byte) error {
	n, err := x.DecodeEmiBinary(data)
	if err != nil {
		return err
	}
	if n != len(data) {
		return &emigo.EmiBinaryLengthError{Type: %[4]q, Got: len(data), Want: n}
	}
	return nil
}

// DecodeEmiBinary reads the message at the start of data into x and returns the bytes it took.
func (x *%[1]s) DecodeEmiBinary(data []byte) (int, error) {
%[3]s}
`, typeName, enc.String(), dec.String(), typeName, maxDecl, capacity)
	return code, usesMath, usesEncoding
}
