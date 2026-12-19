# The emi binary encoding of dtos (application/x-emi-binary)

A compact alternative to json for dtos and action request/response bodies made of **numbers, booleans, strings
and objects of those** (nullable or not). It exists in the C, Go and JS/TS targets. Read this before you change it, or before you add it to another target
(kotlin, swift, js, dart, python, cpp, ...).

## Where it lives

| Layer | File | What |
|---|---|---|
| core | `lib/core/binary-layout.go` | `PlanBinaryLayout(fields)` decides whether a struct can be encoded, assigns its bits and gives the sizes. `EmiBinaryContentType`. **Every target plans with this function; none plans on its own.** |
| C | `lib/c/c-binary.go` | `renderCBinary`: `Type_to_binary`, `Type_from_binary`, `Type_EMI_BINARY` / `Type_EMI_BINARY_MAX` macros, and the guarded `emib_*` byte helpers (put once into each header). Hooked in `renderStructs` (`c-struct-generator.go`). |
| C server | `c-server-render.go`, `c-include/emihttpd_{mongoose,esp}.h` | The port has `emihttpd_req_body_n`, `emihttpd_req_is_binary`, `emihttpd_req_wants_binary` and `emihttpd_reply_binary`. A binary body is decoded into a struct on the stack. |
| C client | `c-action-render.go`, `c-include/fetchx.h` | `<action>_binary(...)` has the same signature as `<action>(...)`. `fetchx_request_body` sends a body with a length; `FetchxResponse.body_len` and `.is_binary` describe the answer. |
| Go | `lib/golang/go-binary.go` | `renderGoBinary`: `AppendEmiBinary`, `MarshalEmiBinary`, `UnmarshalEmiBinary` and `<Type>EmiBinaryMax`. Hooked in `goRenderStructs` (`go-struct-generator-common.go`) when `GoCommonStructContext.Binary` is set (dtos and action bodies; not entities, events or intents). |
| Go runtime | `emigo/EmiBinary.go`, `GinBinding.go`, `HttpBinding.go`, `ResponseFormats.go` | `EmiBinaryMarshaler` / `EmiBinaryUnmarshaler`. The request binders and response renderers pick the encoding from the headers and check the interface at run time, so generated handlers are unchanged. |
| Go client | `go-action-render.go` | `ClientBuildRequest` sends a binary body when `req.Headers` has the Content-Type. `ClientExecuteTyped` reads a binary answer into the ideal response type. |
| JS/TS | `lib/js/js-binary.go`, `js-static-fetch.go`, sdk `examples/js-sdk-kit/src/common/emiBinary.ts` (copied to `lib/js/{ts,js}-sdk` by `make build-js-sdks`) | `toBinary()`/`writeEmiBinary(w)`, `static fromBinary(data)`/`readEmiBinary(r)` on every eligible class (nested too). `Fetch(init, { binary: true })` calls `withEmiBinary`; `fetchx` also encodes a dto body when the caller sets the Content-Type; `handleFetchResponse` reads a binary answer with the response class's `fromBinary` (no envelope). |
| Tags | `c-compiler-tags.go`, `go-compiler-tags.go` | `no-binary` turns it off. |
| Tests | `lib/c/c_binary_test.go`, `lib/golang/go-binary_test.go`, `c_server_test.go` (ESP fake) | Both tests use `examples/binary-dto/thermo.emi.yml` and the same message bytes (`6d400000ac41…`). |
| Example and benchmark | `examples/binary-dto/` | `make bench EMI="go run ../../cmd/emi"`: 1000 json vs binary encodes and decodes in C. |

## Which structs get it

`PlanBinaryLayout` returns ok only when **every** field of the struct is one of `int int32 int64 float32 float64
bool string object`, nullable or not, has no `complex:`, and every object is itself eligible (planned recursively,
`BinaryLayoutField.Child`). It also needs at least one field. Planning is per generated struct, not
per dto: a nested `object` field is a struct of its own and is planned on its own. So `TaggedDto` (which has an
array) gets no binary encoding, but its nested `TaggedDtoMeta` does. Enums, strings, objects, arrays, maps and relations
all make a struct ineligible.

## Wire format. Do not change it; extend it only as described under "Extending"

```
[ bit block ][ numbers ][ variable part: strings and objects ]
```

- **Variable part** (after every number, declaration order): a string is its UTF-8 byte length as an unsigned LEB128
  varint, then the bytes; an object is the child's whole message inline (no prefix). `string?`/`object?` take a
  has-value bit and no bytes without a value. A struct with no string and no object has no variable part, so its
  bytes are unchanged from the numbers-only version. Shared vector with strings/objects: `DeviceDto`
  `0e2a000000000000005000000006626f696c65720000c03f01439a99999999194a400000000000003540`.
- A struct with a string has no max size (`Bounded == false`): C has `Type_binary_size(self)` and no
  `Type_EMI_BINARY_MAX`, the server/client then `malloc` the exact size. C decodes strings with `malloc`
  (freed by `_free_fields`); a NULL `string` is written as "", a NULL `object` as a zeroed struct.

- **Bit block.** Walk the fields in declaration order. A nullable field takes one *has-value* bit, then a bool takes
  one *value* bit, so a `bool?` takes two bits: has-value first, then value. Bit `i` is byte `i/8`, mask
  `1 << (i%8)`. The block is `ceil(bits/8)` bytes long, or no bytes when there are no bits.
- **Numbers.** Every non-bool field, in declaration order, fixed width and little endian:
  - `int` and `int32`: 4 bytes, two's complement. Go's `int` is truncated to 32 bits, as C's `int32_t` is.
  - `int64`: 8 bytes.
  - `float32`: 4 bytes (IEEE 754 bits); `float64`: 8 bytes.
  - A nullable number without a value takes **no** bytes.
- `MaxSize` = the bit block plus every width. `FixedSize` = the bit block plus the widths of the fields that are not
  nullable. A decoder reads the has-value bits, works out the exact length, and refuses a message that is shorter.
  Go also refuses one that is longer. C returns the bytes it used; the server checks that this equals the body length.
- There are no field names, no header and no schema id. Both sides must be built from the same yml, so you may only
  **append** fields to a dto, and only once both sides are rebuilt. Reordering or retyping a field silently changes
  the meaning of the bytes.

Null semantics: an unset value and an explicit null are the same on the wire (has-value = 0). Go decodes either as an
*unset* `Nullable` (`IsSet() == false`), just like json without the key. C structs cannot represent null (see
`extractPrimitive`), so the C encoder always sets has-value and writes the value. A C message therefore always has
`MaxSize` bytes, at fixed offsets: straight-line code with no branches. The C decoder follows the bits and gives `0` or
`false` when there is no value.

## HTTP contract

- `Content-Type: application/x-emi-binary` means the request body is binary.
- `Accept: application/x-emi-binary` means the client wants a binary answer. The server answers with the bare struct:
  **no envelope**, even if the action has `envelope:`, because the client asked for exactly that type.
- If a type has no encoding, the server falls back. A binary *answer* falls back to json (in emigo, `marshalResponse`
  returns `ErrEmiBinaryUnsupported`, and every caller already falls back to json). A binary *body* gets 415 in Go
  (`EmiBinaryUnsupported`) and is treated as json in C, where the `#ifdef` is not defined.
- A damaged binary body gets 400 (`EmiBinaryDecodingError` in Go, `"invalid binary body"` in C).
- Not covered: list responses (`out.list`), reactive and websocket actions, the C text transport (`emitext`, which
  is line based), and C query or path structs.

How a target that cannot see a referenced dto decides at generation time: an action's `in: dto: X` is just a name to
the action generator. C solves this with the preprocessor: each eligible header defines `X_EMI_BINARY`, and action code
is wrapped in `#ifdef X_EMI_BINARY`. Go solves it at run time with interface assertions. A new target needs one of
these mechanisms, or it must look the dto up in the module (`module.Dto`) and call `PlanBinaryLayout` on its fields.

## Adding the encoding to another target: checklist

1. **Codec.** Write `lib/<lang>/<lang>-binary.go` with `render<Lang>Binary(typeName, fields) string`, built on
   `core.PlanBinaryLayout` and `core.BitMask`. Use the language's fixed little-endian primitives, such as
   `DataView.setFloat32(off, v, true)` in js, `ByteBuffer.order(LITTLE_ENDIAN)` in kotlin/java, `struct.pack('<f')` in
   python, or `ByteData.setFloat32(off, v, Endian.little)` in dart. The encoder needs no allocation beyond its output,
   and the decoder checks the length before reading. Name the API like the target's json API: `toBinary/fromBinary`,
   `MAX_BINARY_SIZE`.
2. **Hook** it into that target's struct generator, for each generated struct (nested ones too). Gate it on the
   target's own `NoBinary core.CTag = "no-binary"`, added to its `CompilerTags` list, and skip entities.
3. **Nullables.** If the target has real nullables (Kotlin `Int?`, Swift `Int?`, TS `number | null`), map
   has-value=0 to null or undefined, as Go does. If it has none, write the value always, as C does.
4. **HTTP.** For a client: send `Content-Type` and `Accept` when the caller opts in (C uses a separate `_binary`
   function; Go uses request headers), and decode by the answer's `Content-Type`, falling back to json. For a server:
   decode by `Content-Type`, and answer binary only when `Accept` names the encoding *and* the type has one.
5. **Test with the shared vector.** Generate `examples/binary-dto/thermo.emi.yml`. Check that `TelemetryDto` with
   temperature 21.5, humidity 0.25, count -7, uptime 2^40, on, heater=false (set), fan, door and eco (offset, pump and
   valve unset) encodes to `6d400000ac41000000000000d03ff9ffffff0000000000010000`, and decodes back. Check that every
   cut prefix is refused, and that `LabelDto` has no codec while `LabelDtoPos` has one. If the target has a toolchain
   on the host, compile and run the generated code as `c_binary_test.go` and `go-binary_test.go` do.
6. Document the tag in the target's README or generated README, and add the target to the table at the top of this
   file.

## Extending (strings, enums, nested objects)

These need a design decision first, because of C's no-allocation goal. Keep version 1 bytes unchanged for structs
that stay eligible:

- **Enum:** an ordinal byte (or a varint) in the numbers part. This is cheap and safe, but the enum's member order
  then becomes part of the wire format.
- **String:** a varint length plus UTF-8 bytes, placed **after** all fixed-width numbers, so the fixed offsets stay
  fixed. In C the decoder either allocates (`strdup`, as `_from_json` does) or points into the caller's buffer
  (zero-copy, but only valid while the buffer lives). A `maxLength:` on the field could bound
  `Type_EMI_BINARY_MAX` and keep a stack buffer possible. A string with no `maxLength` has no max size.
- **Nested object:** inline the child's encoding at its place. Its max size adds to the parent's.

When a struct becomes eligible under a new rule, its wire format is new. Old peers never had a codec for it, so
nothing breaks. Never change how an already-eligible struct is laid out.
