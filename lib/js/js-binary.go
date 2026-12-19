// The emi binary encoding of a dto class (see lib/core/binary-layout.go for the format and
// .claude/rules/binary-dto.md): every class made of numbers, booleans, strings and objects of those gets
// toBinary() / writeEmiBinary(w) and static fromBinary(data) / readEmiBinary(r), built on the SDK's
// EmiBinaryWriter / EmiBinaryReader (sdk/common/emiBinary). Off with --tags no-binary.
package js

import (
	"fmt"
	"strings"

	"github.com/torabian/emi/lib/core"
)

func jsBinaryWrite(k core.BinaryFieldKind) string {
	switch k {
	case core.BinaryInt32:
		return "i32"
	case core.BinaryInt64:
		return "i64"
	case core.BinaryFloat32:
		return "f32"
	case core.BinaryFloat64:
		return "f64"
	case core.BinaryString:
		return "str"
	}
	return ""
}

// renderJsBinary renders the binary methods of the class at classPath (DeviceDto, or DeviceDto.Reading for a nested
// one), or "" when its fields can not be encoded so. The class of an object field is classPath + "." + the field's
// name, as jsRenderDataClasses names it; it gets its own methods.
//
// A nullable field which is null or undefined has no value on the wire; reading leaves it undefined (unset), as
// json without the key does. A number, bool or string which is not nullable is written as 0, false or "" when it is
// missing, an object as an empty instance of its class.
func renderJsBinary(fields []*core.EmiField, classPath string, isTypeScript bool) string {
	layout, ok := core.PlanBinaryLayout(fields)
	if !ok {
		return ""
	}
	ts := func(s string) string {
		if isTypeScript {
			return s
		}
		return ""
	}
	instanceType := classPath
	if strings.Contains(classPath, ".") {
		instanceType = fmt.Sprintf("InstanceType<typeof %s>", classPath)
	}
	childPath := func(lf core.BinaryLayoutField) string { return classPath + "." + core.ToUpper(lf.Field.Name) }
	get := func(lf core.BinaryLayoutField) string { return "this." + lf.Field.Name }
	set := func(lf core.BinaryLayoutField) string { return "x." + lf.Field.Name }

	var enc, dec strings.Builder

	// the bit block
	if layout.BitBytes > 0 {
		names := make([]string, layout.BitBytes)
		for i := range names {
			names[i] = fmt.Sprintf("b%d = 0", i)
		}
		fmt.Fprintf(&enc, "let %s;\n", strings.Join(names, ", "))
	}
	for _, lf := range layout.Fields {
		if lf.PresenceBit >= 0 {
			i, m := core.BitMask(lf.PresenceBit)
			fmt.Fprintf(&enc, "if (%s != null) b%d |= 0x%02x;\n", get(lf), i, m)
		}
		if lf.ValueBit >= 0 {
			i, m := core.BitMask(lf.ValueBit)
			fmt.Fprintf(&enc, "if (%s) b%d |= 0x%02x;\n", get(lf), i, m)
		}
	}
	for i := 0; i < layout.BitBytes; i++ {
		fmt.Fprintf(&enc, "w.u8(b%d);\n", i)
		fmt.Fprintf(&dec, "const b%d = r.u8();\n", i)
	}

	// bools (from the bits), then the numbers and the variable part, in that order
	for _, lf := range layout.Fields {
		if lf.Kind != core.BinaryBool {
			continue
		}
		vi, vm := core.BitMask(lf.ValueBit)
		value := fmt.Sprintf("(b%d & 0x%02x) !== 0", vi, vm)
		if lf.Nullable {
			pi, pm := core.BitMask(lf.PresenceBit)
			fmt.Fprintf(&dec, "if (b%d & 0x%02x) %s = %s;\n", pi, pm, set(lf), value)
		} else {
			fmt.Fprintf(&dec, "%s = %s;\n", set(lf), value)
		}
	}
	emit := func(lf core.BinaryLayoutField) {
		var write, read string
		switch lf.Kind {
		case core.BinaryObject:
			if lf.Nullable {
				write = fmt.Sprintf("%s.writeEmiBinary(w);", get(lf))
			} else {
				write = fmt.Sprintf("(%s ?? new %s()).writeEmiBinary(w);", get(lf), childPath(lf))
			}
			read = fmt.Sprintf("%s = %s.readEmiBinary(r);", set(lf), childPath(lf))
		default:
			write = fmt.Sprintf("w.%s(%s);", jsBinaryWrite(lf.Kind), get(lf))
			read = fmt.Sprintf("%s = r.%s();", set(lf), jsBinaryWrite(lf.Kind))
		}
		if lf.Nullable {
			pi, pm := core.BitMask(lf.PresenceBit)
			fmt.Fprintf(&enc, "if (%s != null) %s\n", get(lf), write)
			fmt.Fprintf(&dec, "if (b%d & 0x%02x) %s\n", pi, pm, read)
		} else {
			fmt.Fprintf(&enc, "%s\n", write)
			fmt.Fprintf(&dec, "%s\n", read)
		}
	}
	for _, lf := range layout.Fields {
		if lf.Kind.IsNumber() {
			emit(lf)
		}
	}
	for _, lf := range layout.Fields {
		if lf.Kind.IsVariable() {
			emit(lf)
		}
	}

	capacity := layout.NumbersEnd + 64
	if layout.Bounded {
		capacity = layout.MaxSize
	}

	return fmt.Sprintf(`
/**
 * This dto in the emi binary encoding (application/x-emi-binary): the bytes the Go and C targets write and read.
 **/
toBinary()%[1]s {
const w = new EmiBinaryWriter(%[2]d);
this.writeEmiBinary(w);
return w.finish();
}
/**
 * Writes this dto in the emi binary encoding into w.
 **/
writeEmiBinary(w%[3]s)%[4]s {
%[5]s}
/**
 * Reads one whole message of the emi binary encoding (fromBinary throws an EmiBinaryError on a damaged one).
 **/
static fromBinary(data%[6]s)%[7]s {
const r = new EmiBinaryReader(data);
const x = %[8]s.readEmiBinary(r);
r.end();
return x;
}
/**
 * Reads the message at the reader's position.
 **/
static readEmiBinary(r%[9]s)%[7]s {
const x = new %[8]s();
%[10]s
return x;
}
`, ts(": Uint8Array"), capacity, ts(": EmiBinaryWriter"), ts(": void"), enc.String(),
		ts(": Uint8Array | ArrayBuffer"), ts(": "+instanceType), classPath, ts(": EmiBinaryReader"), dec.String())
}
