# Field features (`features:` on a field)

A feature says something about a value; emi declares **none**. It provides the mechanism, an application registers its own
(fireback's `secret` and `sensitive` are in `fireback/modules/fireback/emifeatures`). Never add a named feature to emi.

```yaml
features: [name]
features:
  - name: { parameter: 4 }
```

## Registering
`golang.RegisterFieldFeatures(generate, defs...)` (`lib/golang/go-dto-features.go`), before compiling or writing the schema.
- A `core.FieldFeatureDef`: `Name`, `Description`, `Params` (`integer`, `string` or `boolean`, maybe `Required`, `Min`,
  `Max`), optional `Check`. Validation and the editor schema both come from it.
- `generate` returns the code appended after the structs and its imports. It names every import its code needs, the struct
  generator guesses none. Features writing the same methods share one generator, which runs once.
- To change the **definition** (add a tag, ...), set `Preprocess` on the def. It runs after templates and interfaces, for
  every language, must be safe to run twice, and replaces maps and slices instead of writing into shared ones.
- To act on **parsed values**, return `AfterParse` (statements for a struct, `x` in them). The compiler writes the one
  `UnmarshalJSON` / `UnmarshalYAML` and joins every feature's statements; a generator never writes those itself. Binary
  decoding, CLI flags and Go code do not pass through them.
- `core.RegisterFieldFeature` alone registers a name without Go output; Go generation then fails for a struct using it.

## Things to keep
- An unknown feature or parameter is a compile error, never ignored. So a compiler without the registrations (the
  standalone `emi` binary) refuses a module which uses them.
- Do not add feature code to the struct generator, and do not add an `emi` struct tag to generated code.
- Features only add up through templates (`use:`) and interfaces; the field's own parameters win.
- **`field.Features` is an ordered list**: inherited ones first, then the field's own as written. A generator which
  chains several features has to follow that order, not one of its own.
- A nested struct declared by an interface takes its features from the interface only.
- A code path which copies or converts fields (entity dtos, hidden gorm siblings) has to carry `Features`.
- Only the Go compiler has a generation hook.
- The committed schemas list no feature (`make spec`, a test keeps them current). Tests register their own and remove it.
