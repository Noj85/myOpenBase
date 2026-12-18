package sqlconsole

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode"

	"myopenbase/internal/sqliteutil"

	_ "modernc.org/sqlite"
)

const maxRows = 500

// Result is a read-only query result formatted for the editor.
type Result struct {
	Columns    []string `json:"columns"`
	Rows       [][]any  `json:"rows"`
	DurationMs int64    `json:"durationMs"`
	Truncated  bool     `json:"truncated"`
}

// Column describes one table column.
type Column struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	NotNull bool   `json:"notNull"`
	PK      bool   `json:"pk"`
}

// Table is one entry in the schema sidebar.
type Table struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	System    bool     `json:"system"`
	Columns   []Column `json:"columns"`
	CreateSQL string   `json:"createSql,omitempty"`
}

// Schema is the sidebar model for one database file.
type Schema struct {
	Database string  `json:"database"`
	Tables   []Table `json:"tables"`
}

// Split divides a script into statements, keeping semicolons that sit inside
// strings, comments, or trigger bodies.
func Split(script string) ([]string, error) {
	var out []string
	var b strings.Builder
	depth := 0
	inS, inD, inLine, inBlock := false, false, false, false
	runes := []rune(script)
	flush := func() {
		stmt := strings.TrimSpace(b.String())
		b.Reset()
		if stmt != "" {
			out = append(out, stmt)
		}
	}
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		next := rune(0)
		if i+1 < len(runes) {
			next = runes[i+1]
		}
		if inLine {
			b.WriteRune(c)
			if c == '\n' {
				inLine = false
			}
			continue
		}
		if inBlock {
			b.WriteRune(c)
			if c == '*' && next == '/' {
				b.WriteRune(next)
				i++
				inBlock = false
			}
			continue
		}
		if inS {
			b.WriteRune(c)
			if c == '\'' && next == '\'' {
				b.WriteRune(next)
				i++
				continue
			}
			if c == '\'' {
				inS = false
			}
			continue
		}
		if inD {
			b.WriteRune(c)
			if c == '"' && next == '"' {
				b.WriteRune(next)
				i++
				continue
			}
			if c == '"' {
				inD = false
			}
			continue
		}
		if c == '-' && next == '-' {
			b.WriteRune(c)
			b.WriteRune(next)
			i++
			inLine = true
			continue
		}
		if c == '/' && next == '*' {
			b.WriteRune(c)
			b.WriteRune(next)
			i++
			inBlock = true
			continue
		}
		if c == '\'' {
			inS = true
			b.WriteRune(c)
			continue
		}
		if c == '"' {
			inD = true
			b.WriteRune(c)
			continue
		}
		if c == ';' && depth == 0 {
			flush()
			continue
		}
		b.WriteRune(c)
		if isWordBoundary(runes, i) {
			word := readWord(runes, i)
			switch strings.ToUpper(word) {
			case "BEGIN":
				if !beginsTransaction(runes, i+len([]rune(word))) {
					depth++
				}
			case "END":
				if depth > 0 {
					depth--
				}
			}
		}
	}
	if inS || inD || inBlock {
		return nil, fmt.Errorf("the script has an unclosed string or comment")
	}
	flush()
	return out, nil
}

func isWordBoundary(runes []rune, i int) bool {
	if i == 0 {
		return true
	}
	return !isWord(runes[i-1])
}

func isWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func readWord(runes []rune, i int) string {
	j := i
	for j < len(runes) && isWord(runes[j]) {
		j++
	}
	return string(runes[i:j])
}

func beginsTransaction(runes []rune, i int) bool {
	for i < len(runes) && unicode.IsSpace(runes[i]) {
		i++
	}
	word := strings.ToUpper(readWord(runes, i))
	switch word {
	case "TRANSACTION", "DEFERRED", "IMMEDIATE", "EXCLUSIVE":
		return true
	default:
		return false
	}
}

// IsReadOnly reports whether a single statement is safe for the read-only console.
func IsReadOnly(stmt string) bool {
	stripped := stripLiterals(stmt)
	upper := strings.ToUpper(stripped)
	fields := strings.Fields(upper)
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "SELECT", "WITH", "EXPLAIN", "VALUES":
	case "PRAGMA":
		if len(fields) < 2 {
			return false
		}
		name := strings.Trim(fields[1], "('\"`;")
		switch name {
		case "TABLE_INFO", "TABLE_LIST", "TABLE_XINFO", "INDEX_LIST", "INDEX_INFO", "DATABASE_LIST", "FOREIGN_KEY_LIST", "INDEX_XINFO":
		default:
			return false
		}
	default:
		return false
	}
	for _, word := range strings.FieldsFunc(upper, func(r rune) bool {
		return !unicode.IsLetter(r) && r != '_'
	}) {
		switch word {
		case "INSERT", "UPDATE", "DELETE", "DROP", "CREATE", "ALTER", "REPLACE", "VACUUM", "ATTACH", "DETACH", "REINDEX", "BEGIN", "COMMIT", "ROLLBACK", "LOAD_EXTENSION":
			return false
		}
	}
	return true
}

func stripLiterals(stmt string) string {
	var b strings.Builder
	inS, inD, inLine, inBlock := false, false, false, false
	runes := []rune(stmt)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		next := rune(0)
		if i+1 < len(runes) {
			next = runes[i+1]
		}
		switch {
		case inLine:
			if c == '\n' {
				inLine = false
				b.WriteRune('\n')
			}
		case inBlock:
			if c == '*' && next == '/' {
				i++
				inBlock = false
			}
		case inS:
			if c == '\'' && next == '\'' {
				i++
			} else if c == '\'' {
				inS = false
			}
		case inD:
			if c == '"' && next == '"' {
				i++
			} else if c == '"' {
				inD = false
			}
		default:
			if c == '-' && next == '-' {
				inLine = true
				i++
			} else if c == '/' && next == '*' {
				inBlock = true
				i++
			} else if c == '\'' {
				inS = true
			} else if c == '"' {
				inD = true
			} else {
				b.WriteRune(c)
			}
		}
	}
	return b.String()
}

// Dangerous reports statements the hook should refuse.
func Dangerous(stmt string) bool {
	upper := strings.ToUpper(stripLiterals(stmt))
	for _, word := range strings.FieldsFunc(upper, func(r rune) bool {
		return !unicode.IsLetter(r) && r != '_'
	}) {
		switch word {
		case "ATTACH", "DETACH", "LOAD_EXTENSION", "VACUUM":
			return true
		}
	}
	return false
}

// DDL reports schema-changing statements.
func DDL(stmt string) bool {
	fields := strings.Fields(strings.ToUpper(stripLiterals(stmt)))
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "CREATE", "ALTER", "DROP", "RENAME":
		return true
	default:
		return false
	}
}

func Query(ctx context.Context, dbPath, stmt string) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	started := time.Now()
	db, err := sql.Open("sqlite", sqliteutil.FileDSN(dbPath, true))
	if err != nil {
		return Result{}, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, `PRAGMA query_only = ON`); err != nil {
		return Result{}, err
	}
	rows, err := db.QueryContext(ctx, stmt)
	if err != nil {
		return Result{}, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return Result{}, err
	}
	result := Result{Columns: cols}
	for rows.Next() {
		if len(result.Rows) >= maxRows {
			result.Truncated = true
			break
		}
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return Result{}, err
		}
		line := make([]any, len(cols))
		for i, v := range raw {
			line[i] = cell(v)
		}
		result.Rows = append(result.Rows, line)
	}
	if err := rows.Err(); err != nil {
		return Result{}, err
	}
	if result.Rows == nil {
		result.Rows = [][]any{}
	}
	result.DurationMs = time.Since(started).Milliseconds()
	return result, nil
}

func cell(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case []byte:
		if len(t) > 200 {
			return fmt.Sprintf("[blob %d bytes]", len(t))
		}
		return string(t)
	case int64:
		if t > 9007199254740991 || t < -9007199254740991 {
			return fmt.Sprintf("%d", t)
		}
		return t
	case time.Time:
		return t.UTC().Format(time.RFC3339)
	default:
		return t
	}
}

func LoadSchema(ctx context.Context, dbPath, database string) (Schema, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out := Schema{Database: database, Tables: []Table{}}
	db, err := sql.Open("sqlite", sqliteutil.FileDSN(dbPath, true))
	if err != nil {
		return out, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.QueryContext(ctx, `SELECT name, type, sql FROM sqlite_master WHERE type IN ('table','view') AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	type item struct {
		name, kind, sql string
	}
	var items []item
	for rows.Next() {
		var it item
		var create sql.NullString
		if err := rows.Scan(&it.name, &it.kind, &create); err != nil {
			return out, err
		}
		it.sql = create.String
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	for _, it := range items {
		table := Table{
			Name:      it.name,
			Kind:      it.kind,
			System:    strings.HasPrefix(it.name, "_"),
			CreateSQL: it.sql,
		}
		info, err := db.QueryContext(ctx, `SELECT name, type, "notnull", pk FROM pragma_table_info(?)`, it.name)
		if err != nil {
			return out, err
		}
		for info.Next() {
			var col Column
			var nn, pk int
			if err := info.Scan(&col.Name, &col.Type, &nn, &pk); err != nil {
				info.Close()
				return out, err
			}
			col.NotNull = nn == 1
			col.PK = pk > 0
			table.Columns = append(table.Columns, col)
		}
		info.Close()
		if table.Columns == nil {
			table.Columns = []Column{}
		}
		out.Tables = append(out.Tables, table)
	}
	return out, nil
}

// QuoteIdent quotes a SQLite identifier.
func QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
