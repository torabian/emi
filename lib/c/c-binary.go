// The emi binary encoding of a struct (see lib/core/binary-layout.go for the format): for every struct made of
// numbers, booleans, strings and objects of those, Type_to_binary / Type_from_binary write and read it into a buffer
// of the caller, with no cJSON. A struct of numbers and booleans only takes no allocation and is straight line code.
// Off with --tags no-binary.
package c

import (
	"fmt"
	"strings"

	"github.com/torabian/emi/lib/core"
)

// cBinaryHelpers is put once into every header which has a binary struct (guarded, so many headers in one
// translation unit are fine): the byte order helpers the generated functions use. Shifts, not memcpy of the integer,
// so the bytes are little endian on any host; compilers make one load/store of them on a little endian one.
const cBinaryHelpers = `
#ifndef EMI_BINARY_HELPERS
#define EMI_BINARY_HELPERS
/* The emi binary encoding: [bit block: bools and has-value bits][numbers, fixed width, little endian]
 * [strings (varint length + bytes) and objects (inline), in declaration order].
 * Over http it is the media type below, as the Content-Type of a request body or in the Accept of a request. */
#define EMI_BINARY_CONTENT_TYPE "application/x-emi-binary"
static inline void emib_put32(uint8_t* p, uint32_t v) {
    p[0] = (uint8_t) v; p[1] = (uint8_t) (v >> 8); p[2] = (uint8_t) (v >> 16); p[3] = (uint8_t) (v >> 24);
}
static inline void emib_put64(uint8_t* p, uint64_t v) { emib_put32(p, (uint32_t) v); emib_put32(p + 4, (uint32_t) (v >> 32)); }
static inline uint32_t emib_get32(const uint8_t* p) {
    return (uint32_t) p[0] | ((uint32_t) p[1] << 8) | ((uint32_t) p[2] << 16) | ((uint32_t) p[3] << 24);
}
static inline uint64_t emib_get64(const uint8_t* p) { return (uint64_t) emib_get32(p) | ((uint64_t) emib_get32(p + 4) << 32); }
static inline uint32_t emib_f32_bits(float f) { uint32_t u; memcpy(&u, &f, sizeof(u)); return u; }
static inline float emib_bits_f32(uint32_t u) { float f; memcpy(&f, &u, sizeof(f)); return f; }
static inline uint64_t emib_f64_bits(double d) { uint64_t u; memcpy(&u, &d, sizeof(u)); return u; }
static inline double emib_bits_f64(uint64_t u) { double d; memcpy(&d, &u, sizeof(d)); return d; }
/* A string: its byte length as an unsigned LEB128 varint, then the bytes (no NUL). NULL is written as "". */
static inline size_t emib_str_size(const char* s) {
    size_t n = s ? strlen(s) : 0, k = 1;
    for (size_t v = n; v >= 0x80u; v >>= 7) k++;
    return k + n;
}
static inline uint8_t* emib_put_str(uint8_t* p, const char* s) {
    size_t n = s ? strlen(s) : 0, v = n;
    while (v >= 0x80u) { *p++ = (uint8_t) (v | 0x80u); v >>= 7; }
    *p++ = (uint8_t) v;
    if (n) memcpy(p, s, n);
    return p + n;
}
/* Reads a string at buf into *out (malloc-ed; the old *out is freed); returns the bytes it took, 0 when invalid. */
static inline size_t emib_get_str(char** out, const uint8_t* buf, size_t len) {
    uint64_t n = 0;
    size_t k = 0;
    for (unsigned shift = 0;; shift += 7) {
        if (k >= len || shift > 63) return 0;
        uint8_t b = buf[k++];
        n |= (uint64_t) (b & 0x7Fu) << shift;
        if (!(b & 0x80u)) break;
    }
    if (n > (uint64_t) (len - k)) return 0;
    char* s = (char*) malloc((size_t) n + 1);
    if (!s) return 0;
    if (n) memcpy(s, buf + k, (size_t) n);
    s[n] = 0;
    free(*out);
    *out = s;
    return k + (size_t) n;
}
/* true when a Content-Type / Accept header value names the binary encoding */
static inline bool emib_media_is_binary(const char* value) {
    return value && strstr(value, EMI_BINARY_CONTENT_TYPE) != NULL;
}
#endif
`

func cBinaryCType(k core.BinaryFieldKind) string {
	switch k {
	case core.BinaryInt32:
		return "int32_t"
	case core.BinaryInt64:
		return "int64_t"
	case core.BinaryFloat32:
		return "float"
	case core.BinaryFloat64:
		return "double"
	}
	return "bool"
}

// cBinaryPut is the statement writing the number `value` at `at`.
func cBinaryPut(k core.BinaryFieldKind, at, value string) string {
	switch k {
	case core.BinaryInt32:
		return fmt.Sprintf("emib_put32(%s, (uint32_t) %s);", at, value)
	case core.BinaryInt64:
		return fmt.Sprintf("emib_put64(%s, (uint64_t) %s);", at, value)
	case core.BinaryFloat32:
		return fmt.Sprintf("emib_put32(%s, emib_f32_bits(%s));", at, value)
	case core.BinaryFloat64:
		return fmt.Sprintf("emib_put64(%s, emib_f64_bits(%s));", at, value)
	}
	return ""
}

// cBinaryGet is the expression reading the number at `at`.
func cBinaryGet(k core.BinaryFieldKind, at string) string {
	switch k {
	case core.BinaryInt32:
		return fmt.Sprintf("(int32_t) emib_get32(%s)", at)
	case core.BinaryInt64:
		return fmt.Sprintf("(int64_t) emib_get64(%s)", at)
	case core.BinaryFloat32:
		return fmt.Sprintf("emib_bits_f32(emib_get32(%s))", at)
	case core.BinaryFloat64:
		return fmt.Sprintf("emib_bits_f64(emib_get64(%s))", at)
	}
	return ""
}

// renderCBinary renders the binary functions of the struct typeName, or "" when its fields can not be encoded so.
// The struct of an object field is typeName + the field's name (as renderStructs names it); it is rendered, with its
// own binary functions, before this one.
//
// A C struct has no null numbers (see extractPrimitive), so the encoder always sets the has-value bit of a nullable
// number and writes the value: the bit block and the numbers are always NumbersEnd bytes, at fixed offsets. Strings
// and objects are pointers, so a NULL `string?` / `object?` is written as no value; a NULL `string` is written as ""
// and a NULL `object` as a zeroed struct. The decoder reads messages of any sender, so it follows the has-value
// bits: a number without a value becomes 0 / false, a string or object without one NULL. A decoded string is
// malloc-ed (freed by the struct's _free_fields, as one from json is).
func renderCBinary(typeName string, fields []*core.EmiField) string {
	layout, ok := core.PlanBinaryLayout(fields)
	if !ok {
		return ""
	}
	childType := func(lf core.BinaryLayoutField) string { return typeName + core.ToUpper(lf.Field.Name) }
	member := func(lf core.BinaryLayoutField) string { return "self->" + cMember(lf.Field.Name) }

	// the bit block as the encoder writes it: per byte, the constant bits and the expressions of the others
	type bitByte struct {
		constant uint8
		dynamic  []string
	}
	bytesOut := make([]bitByte, layout.BitBytes)
	for _, lf := range layout.Fields {
		if lf.PresenceBit >= 0 {
			i, m := core.BitMask(lf.PresenceBit)
			if lf.Kind.IsVariable() {
				bytesOut[i].dynamic = append(bytesOut[i].dynamic, fmt.Sprintf("(%s ? 0x%02Xu : 0u)", member(lf), m))
			} else {
				bytesOut[i].constant |= m
			}
		}
		if lf.ValueBit >= 0 {
			i, m := core.BitMask(lf.ValueBit)
			bytesOut[i].dynamic = append(bytesOut[i].dynamic, fmt.Sprintf("(%s ? 0x%02Xu : 0u)", member(lf), m))
		}
	}

	// size: the exact bytes of self
	var size strings.Builder
	if layout.HasVariable() {
		fmt.Fprintf(&size, "    if (!self) { %[1]s zero; memset(&zero, 0, sizeof(zero)); return %[1]s_binary_size(&zero); }\n", typeName)
		fmt.Fprintf(&size, "    size_t n = %d;\n", layout.NumbersEnd)
		for _, lf := range layout.Fields {
			var add string
			switch lf.Kind {
			case core.BinaryString:
				add = fmt.Sprintf("n += emib_str_size(%s);", member(lf))
			case core.BinaryObject:
				add = fmt.Sprintf("n += %s_binary_size(%s);", childType(lf), member(lf))
			default:
				continue
			}
			if lf.Nullable {
				fmt.Fprintf(&size, "    if (%s) %s\n", member(lf), add)
			} else {
				fmt.Fprintf(&size, "    %s\n", add)
			}
		}
		size.WriteString("    return n;\n")
	} else {
		fmt.Fprintf(&size, "    (void) self;\n    return %d;\n", layout.NumbersEnd)
	}

	// write: no checks, buf has the room
	var enc strings.Builder
	if layout.HasVariable() {
		fmt.Fprintf(&enc, "    if (!self) { %[1]s zero; memset(&zero, 0, sizeof(zero)); return %[1]s_binary_write(&zero, buf); }\n", typeName)
	}
	for i, b := range bytesOut {
		parts := []string{}
		if b.constant != 0 || len(b.dynamic) == 0 {
			parts = append(parts, fmt.Sprintf("0x%02Xu", b.constant))
		}
		parts = append(parts, b.dynamic...)
		fmt.Fprintf(&enc, "    buf[%d] = (uint8_t) (%s);\n", i, strings.Join(parts, " | "))
	}
	offset := layout.BitBytes
	for _, lf := range layout.Fields {
		if !lf.Kind.IsNumber() {
			continue
		}
		fmt.Fprintf(&enc, "    %s\n", cBinaryPut(lf.Kind, fmt.Sprintf("buf + %d", offset), member(lf)))
		offset += lf.Kind.Width()
	}
	if layout.HasVariable() {
		fmt.Fprintf(&enc, "    uint8_t* p = buf + %d;\n", layout.NumbersEnd)
		for _, lf := range layout.Fields {
			var put string
			switch lf.Kind {
			case core.BinaryString:
				put = fmt.Sprintf("p = emib_put_str(p, %s);", member(lf))
			case core.BinaryObject:
				put = fmt.Sprintf("p = %s_binary_write(%s, p);", childType(lf), member(lf))
			default:
				continue
			}
			if lf.Nullable {
				fmt.Fprintf(&enc, "    if (%s) %s\n", member(lf), put)
			} else {
				fmt.Fprintf(&enc, "    %s\n", put)
			}
		}
		enc.WriteString("    return p;\n")
	} else {
		fmt.Fprintf(&enc, "    return buf + %d;\n", layout.NumbersEnd)
	}

	// the decoder: first how long the bit block and numbers are, from the has-value bits
	var dec strings.Builder
	if layout.FixedSize > 0 {
		fmt.Fprintf(&dec, "    if (!self || !buf || len < %d) return 0;\n", layout.FixedSize)
	} else {
		dec.WriteString("    if (!self || !buf) return 0;\n")
	}
	need := []string{fmt.Sprintf("%d", layout.FixedSize)}
	for _, lf := range layout.Fields {
		if lf.Nullable && lf.Kind.IsNumber() {
			i, m := core.BitMask(lf.PresenceBit)
			need = append(need, fmt.Sprintf("((buf[%d] & 0x%02Xu) ? %d : 0)", i, m, lf.Kind.Width()))
		}
	}
	if len(need) > 1 {
		fmt.Fprintf(&dec, "    size_t need = %s;\n", strings.Join(need, " + "))
		dec.WriteString("    if (len < need) return 0;\n")
	} else {
		fmt.Fprintf(&dec, "    size_t need = %s;\n", need[0])
	}

	numbers := 0
	for _, lf := range layout.Fields {
		if lf.Kind.IsNumber() {
			numbers++
		}
	}
	if numbers > 0 {
		fmt.Fprintf(&dec, "    const uint8_t* p = buf + %d;\n", layout.BitBytes)
	}
	seen := 0
	for _, lf := range layout.Fields {
		switch {
		case lf.Kind == core.BinaryBool:
			i, m := core.BitMask(lf.ValueBit)
			fmt.Fprintf(&dec, "    %s = (buf[%d] & 0x%02Xu) != 0;\n", member(lf), i, m)
		case lf.Kind.IsNumber():
			seen++
			advance := ""
			if seen < numbers {
				advance = fmt.Sprintf(" p += %d;", lf.Kind.Width())
			}
			read := fmt.Sprintf("%s = %s;%s", member(lf), cBinaryGet(lf.Kind, "p"), advance)
			if lf.Nullable {
				i, m := core.BitMask(lf.PresenceBit)
				fmt.Fprintf(&dec, "    if (buf[%d] & 0x%02Xu) { %s } else { %s = (%s) 0; }\n", i, m, read, member(lf), cBinaryCType(lf.Kind))
			} else {
				fmt.Fprintf(&dec, "    %s\n", read)
			}
		}
	}
	if layout.HasVariable() {
		dec.WriteString("    size_t at = need;\n")
		for _, lf := range layout.Fields {
			var read, clear string
			switch lf.Kind {
			case core.BinaryString:
				read = fmt.Sprintf("size_t k = emib_get_str(&%s, buf + at, len - at); if (!k) return 0; at += k;", member(lf))
				clear = fmt.Sprintf("free(%[1]s); %[1]s = NULL;", member(lf))
			case core.BinaryObject:
				read = fmt.Sprintf("if (!%[1]s) %[1]s = %[2]s_new(); if (!%[1]s) return 0; size_t k = %[2]s_from_binary(%[1]s, buf + at, len - at); if (!k) return 0; at += k;", member(lf), childType(lf))
				clear = fmt.Sprintf("%[2]s_free(%[1]s); %[1]s = NULL;", member(lf), childType(lf))
			default:
				continue
			}
			if lf.Nullable {
				i, m := core.BitMask(lf.PresenceBit)
				fmt.Fprintf(&dec, "    if (buf[%d] & 0x%02Xu) { %s } else { %s }\n", i, m, read, clear)
			} else {
				fmt.Fprintf(&dec, "    { %s }\n", read)
			}
		}
		dec.WriteString("    return at;\n")
	} else {
		dec.WriteString("    return need;\n")
	}

	var sb strings.Builder
	if layout.Bounded {
		fmt.Fprintf(&sb, `
/* %[1]s in the emi binary encoding (no allocation, no cJSON). %[1]s_EMI_BINARY_MAX is the most a message
 * takes: a buffer of it on the stack always fits. */
#define %[1]s_EMI_BINARY 1
#define %[1]s_EMI_BINARY_MAX %[2]d
`, typeName, layout.MaxSize)
	} else {
		fmt.Fprintf(&sb, `
/* %[1]s in the emi binary encoding (no cJSON). It has a string, so it has no most size: %[1]s_binary_size gives
 * the bytes of one value, and decoding mallocs its strings (freed by %[1]s_free_fields). */
#define %[1]s_EMI_BINARY 1
`, typeName)
	}
	fmt.Fprintf(&sb, `
/* The exact bytes self takes. */
static inline size_t %[1]s_binary_size(const %[1]s* self) {
%[2]s}

/* Writes self at buf, which has %[1]s_binary_size(self) bytes of room; returns the end of what it wrote. */
static inline uint8_t* %[1]s_binary_write(const %[1]s* self, uint8_t* buf) {
%[3]s}

/* Writes self into buf; returns the bytes written, 0 when cap is too small. */
static inline size_t %[1]s_to_binary(const %[1]s* self, uint8_t* buf, size_t cap) {
    if (!self || !buf) return 0;
    size_t n = %[1]s_binary_size(self);
    if (cap < n) return 0;
    %[1]s_binary_write(self, buf);
    return n;
}

/* Reads the message at the start of buf (len bytes) into self (an _init-ed one); returns the bytes it took, 0
 * when buf is too short or damaged. A message of the exact length: check the result equals len. */
static inline size_t %[1]s_from_binary(%[1]s* self, const uint8_t* buf, size_t len) {
%[4]s}
`, typeName, size.String(), enc.String(), dec.String())
	return sb.String()
}
