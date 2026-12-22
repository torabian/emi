package emigorm

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/h22rana/jsonlogic2sql"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// registerQueryOperators adds the custom operators emi's Browse filter understands on
// top of jsonlogic2sql's own built-ins (==, !=, >, <, and, or, in, ...). "contains" -
// substring match via ILIKE - mirrors fireback's own JsonQueryTools.go exactly, since
// json-logic has no native substring operator. ILIKE (rather than LIKE) is
// Postgres-specific, so on sqlite (the one other database a query runs on, see dialect)
// it is a LIKE, which is case-insensitive there for ascii. Case-insensitive on purpose: a column-header/search-box "contains" filter
// (the only caller of this operator) is expected to match regardless of case.
//
// The generic mechanism for "the column's actual data type doesn't behave like plain
// text": cast the column to ::text before ILIKE-ing it, rather than assuming every
// filterable column is already a string. Without it, `name ILIKE '%...%'` against a
// `complex: TString` field (stored as a jsonb column - see complexes.TString's own
// GormDataType()) fails outright at the database ("operator does not exist: jsonb ~~*
// unknown") - and the same is true of any other non-text column a "contains" filter
// might be pointed at (int, bool, date, ...). ::text works uniformly across every
// Postgres type (a plain text/varchar column's ::text cast is a no-op), so this one
// cast covers every such column generically instead of needing this operator (or its
// caller) to know each field's specific emi/Go type. For a jsonb TString column
// specifically, casting renders its whole `{"en": "...", "fa": "..."}` object to text,
// so the substring match runs across every language's value at once (and, incidentally,
// the locale keys too - an acceptable false-positive rate for a free-text search box).
func registerQueryOperators(tr *jsonlogic2sql.Transpiler, dialect string) {
	tr.RegisterOperatorFunc("contains", func(op string, args []interface{}) (string, error) {
		if len(args) != 2 {
			return "", fmt.Errorf("contains requires 2 arguments")
		}
		column, _ := args[0].(string)
		value, _ := args[1].(string)
		// jsonlogic2sql has already quoted *and* escaped this as a SQL string
		// literal by this point (see its Parser.primitiveToSQL: `'` doubled,
		// then wrapped in `'...'`) - Trim only strips that outer quote pair
		// back off, it does not undo the escaping of any `'` still inside the
		// value. Escaping it again here would double it up (`''` -> `''''`),
		// corrupting the query - so this value is already safe to re-embed
		// as-is inside the new `'%...%'` literal below.
		value = strings.Trim(value, `"'`)
		// sqlite has neither ILIKE nor ::, but its LIKE ignores case for ascii, and CAST does
		// what ::text does.
		if dialect == "sqlite" {
			return fmt.Sprintf("CAST(%s AS TEXT) LIKE '%%%s%%'", column, value), nil
		}
		return fmt.Sprintf("%s::text ILIKE '%%%s%%'", column, value), nil
	})
}

// ApplyQueryFilter transpiles filter (a JSON-logic expression, https://jsonlogic.com -
// e.g. `{"contains":[{"var":"title"},"hello"]}` - empty means no filtering at all) to
// SQL via jsonlogic2sql and applies it to tx via Where(), returning the resulting
// *gorm.DB. filter is the *user*-controlled half of filtering - see ApplyQueryScope for
// the other half.
//
// Deliberately does *not* apply sort/paging - see ApplyQuerySort/ApplyQueryPage - since
// a caller almost always wants to run Count() against the filtered-but-unpaged query
// before paging the actual Find(), and gorm's Count() only ignores Limit/Offset
// reliably when they were never added to the statement being counted in the first
// place.
func ApplyQueryFilter(tx *gorm.DB, filter string) (*gorm.DB, error) {
	if filter == "" {
		return tx, nil
	}

	tr, err := jsonlogic2sql.NewTranspiler(jsonlogic2sql.DialectPostgreSQL)
	if err != nil {
		return nil, err
	}
	// The sql is the postgres dialect's; the one operator which is not standard sql (contains) is
	// written for the database the query runs on.
	registerQueryOperators(tr, tx.Dialector.Name())

	sql, err := tr.TranspileCondition(filter)
	if err != nil {
		return nil, err
	}
	if sql == "" {
		return tx, nil
	}
	return tx.Where(sql), nil
}

// ApplyQueryScope applies scope (a raw SQL WHERE fragment, optionally with `?`
// placeholders, values in scopeArgs - e.g. "workspace_id = ?" - empty means no scoping
// at all) via Where(), exactly like ApplyQueryFilter but for a condition the *caller's
// own handler* enforces - e.g. workspace/tenant isolation - rather than one derived
// from end-user input. Kept as its own step (rather than folded into ApplyQueryFilter)
// precisely so it can be applied unconditionally, with filter having no way to interact
// with or override it.
func ApplyQueryScope(tx *gorm.DB, scope string, scopeArgs ...interface{}) *gorm.DB {
	if scope == "" {
		return tx
	}
	return tx.Where(scope, scopeArgs...)
}

// ErrInvalidSort is what a query sorted by something else than its columns fails with.
var ErrInvalidSort = errors.New("invalid sort: only column names, with asc or desc")

var sortTermPattern = regexp.MustCompile(`(?i)^\s*(?:([a-z_][a-z0-9_]*)\.)?([a-z_][a-z0-9_]*)(?:\s+(?:asc|desc))?(?:\s+nulls\s+(?:first|last))?\s*$`)

func checkSort(tx *gorm.DB, sort string) error {
	var model *schema.Schema
	if tx.Statement.Model != nil {
		stmt := &gorm.Statement{DB: tx}
		if err := stmt.Parse(tx.Statement.Model); err != nil {
			return err
		}
		model = stmt.Schema
	}

	for _, term := range strings.Split(sort, ",") {
		parts := sortTermPattern.FindStringSubmatch(term)
		if parts == nil {
			return ErrInvalidSort
		}
		if model == nil {
			continue
		}
		table, column := parts[1], parts[2]
		if table != "" && !strings.EqualFold(table, model.Table) {
			return ErrInvalidSort
		}
		if !isSortableColumn(model, column) {
			return ErrInvalidSort
		}
	}
	return nil
}

// isSortableColumn: unquoted names are case-insensitive in sql, so they are here too.
func isSortableColumn(model *schema.Schema, column string) bool {
	for _, field := range model.Fields {
		if field.DBName != "" && strings.EqualFold(field.DBName, column) {
			// the id is hidden from json too, but it is no secret and lists sort by it
			return field.PrimaryKey || field.Tag.Get("json") != "-"
		}
	}
	return false
}

// ApplyQuerySort applies sort via Order() - e.g. "created_at desc, id".
//
// sort comes from the request and ORDER BY is raw sql, so only column names are let through,
// each with an optional "asc" / "desc" and "nulls first" / "nulls last". Anything else (a
// function, a CASE, a sub query) fails the query with ErrInvalidSort: an ORDER BY which runs
// an expression lets the caller read any table through the order of the rows. When tx has a
// Model the names must also be columns of it, and not ones hidden from json (json:"-"), the primary key aside.
//
// Cursor-based paging (ApplyQueryCursor/BuildQueryCursor below) is
// unconditionally keyed on the row's internal auto-increment id ("id > n"),
// which is only a correct way to resume a query if rows actually come back
// in ascending id order. Without an explicit ORDER BY, a database is free to
// return rows in whatever order it finds convenient - not necessarily id
// order - and BuildQueryCursor would then encode whatever id happened to be
// *last* in that arbitrary page, silently skipping or repeating rows once
// ApplyQueryCursor resumes from it. Defaulting to "id asc" whenever the
// caller hasn't chosen a sort column keeps keyset pagination correct
// regardless of physical row order, without touching an explicit
// caller-provided sort.
func ApplyQuerySort(tx *gorm.DB, sort string) *gorm.DB {
	if sort == "" {
		return tx.Order("id asc")
	}
	if err := checkSort(tx, sort); err != nil {
		// Order first: it gives a new chain, so the error does not stay on the caller's tx.
		refused := tx.Order("id asc")
		_ = refused.AddError(err)
		return refused
	}
	return tx.Order(sort)
}

// ApplyQueryPage applies startIndex/itemsPerPage (values <= 0 mean that part of paging
// isn't applied - no offset / no limit, respectively) via Offset()/Limit().
func ApplyQueryPage(tx *gorm.DB, startIndex int, itemsPerPage int) *gorm.DB {
	if startIndex > 0 {
		tx = tx.Offset(startIndex)
	}
	if itemsPerPage > 0 {
		tx = tx.Limit(itemsPerPage)
	}
	return tx
}

// cursorPattern matches the "id(<value>)" cursor format ApplyQueryCursor/
// BuildQueryCursor use - mirrors fireback's own cursor encoding exactly (see
// fireback's CrudCoreActions.go, parseCursor/QueryEntitiesPointer), minus the
// "+sort(...)" suffix fireback tacks on (the same information already travels
// separately as the sort value, so it doesn't need to be re-embedded in the cursor).
var cursorPattern = regexp.MustCompile(`^(\w+)\((\d+)\)$`)

// ApplyQueryCursor applies cursor (if non-empty and well-formed) as a
// keyset-pagination WHERE clause, picking up right after the last row a previous page
// returned - id > n, where n is whatever BuildQueryCursor encoded into the cursor a
// prior call returned. Resumes a previous page - cursor is always exactly what a prior
// call's own emigo.QueryResultMeta.Cursor returned; empty means "start from the
// beginning" (or use startIndex, if set, for a plain offset instead). A malformed or
// empty cursor is silently ignored (same behavior ApplyQueryFilter has for a bad
// filter), returning tx unchanged.
//
// Like fireback's own implementation, the comparison operator is unconditionally ">" -
// correct for the common "ascending by id" case, but not adjusted for a descending
// sort. Keyset pagination direction-awareness is a real gap in both, not something
// unique to this port.
func ApplyQueryCursor(tx *gorm.DB, cursor string) *gorm.DB {
	if cursor == "" {
		return tx
	}
	matches := cursorPattern.FindStringSubmatch(cursor)
	if len(matches) != 3 || matches[1] != "id" {
		return tx
	}
	return tx.Where("id > ?", matches[2])
}

// BuildQueryCursor derives the outgoing cursor for a page of results: the last item's
// internal Id (see idOf - the real auto-increment primary key, never UniqueId), encoded
// the same "id(<value>)" way ApplyQueryCursor parses. nil once items is empty, since
// there's nothing to resume from.
func BuildQueryCursor[T any](items []*T) *string {
	if len(items) == 0 {
		return nil
	}
	cursor := "id(" + strconv.FormatInt(idOf(items[len(items)-1]), 10) + ")"
	return &cursor
}
