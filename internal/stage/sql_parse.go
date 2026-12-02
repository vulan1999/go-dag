package stage

import (
	"context"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/vulan1999/go-dag/internal/connection"
)

// ParseSelectColumns extracts output column names/aliases from the outermost
// SELECT projection of a SQL query, handling CTEs, scalar subqueries, and
// nested FROM subqueries.
func ParseSelectColumns(query string) []string {
	q := strings.TrimSpace(query)
	q = strings.TrimRight(q, "; \t\r\n")
	if q == "" {
		return nil
	}

	selectIdx := findTopLevelKeyword(q, 0, "SELECT")
	if selectIdx == -1 {
		return nil
	}

	projStart := selectIdx + len("SELECT")
	projStart = skipWhitespace(q, projStart)
	if hasKeywordAt(q, projStart, "DISTINCT") {
		projStart = skipWhitespace(q, projStart+len("DISTINCT"))
	} else if hasKeywordAt(q, projStart, "ALL") {
		projStart = skipWhitespace(q, projStart+len("ALL"))
	}

	fromIdx := findTopLevelKeyword(q, projStart, "FROM")
	var proj string
	if fromIdx == -1 {
		proj = q[projStart:]
	} else {
		proj = q[projStart:fromIdx]
	}

	parts := splitTopLevelCommas(proj)
	if len(parts) == 1 && (strings.TrimSpace(parts[0]) == "*" || strings.HasSuffix(strings.TrimSpace(parts[0]), ".*")) {
		if fromIdx != -1 {
			afterFrom := skipWhitespace(q, fromIdx+len("FROM"))
			if afterFrom < len(q) && q[afterFrom] == '(' {
				if inner, ok := extractParenContent(q, afterFrom); ok {
					return ParseSelectColumns(inner)
				}
			}
		}
		return nil
	}

	cols := make([]string, 0, len(parts))
	for _, part := range parts {
		if col := extractProjectionName(part); col != "" {
			cols = append(cols, col)
		}
	}
	return cols
}

// introspectTimeout bounds column detection, which runs while the user types,
// so an unreachable database cannot hang the form.
const introspectTimeout = 3 * time.Second

// emptyResultQuery wraps a query so it returns its columns but no rows, in the
// syntax the driver accepts.
func emptyResultQuery(driver, query string) string {
	switch driver {
	case "sqlserver":
		return "SELECT TOP 0 * FROM (" + query + ") AS q"
	case "oracle":
		// Oracle has no LIMIT and does not allow AS before a table alias.
		return "SELECT * FROM (" + query + ") q WHERE 1 = 0"
	default:
		return "SELECT * FROM (" + query + ") AS q LIMIT 0"
	}
}

// IntrospectQueryColumns inspects output column names by executing a query
// that returns no rows (see emptyResultQuery). For sqlite3 file DSNs, it
// skips execution if the file does not exist yet so it never creates stray
// empty database files.
func IntrospectQueryColumns(ctx context.Context, conn connection.Connection, query string) ([]string, error) {
	conn.Normalize()
	query = trimQuery(query)
	if conn.DataSourceName() == "" || query == "" {
		return nil, nil
	}
	if conn.Driver == "sqlite3" && conn.DSN != ":memory:" && !strings.HasPrefix(conn.DSN, "file:") {
		if _, err := os.Stat(conn.DSN); err != nil {
			return nil, err
		}
	}

	db, err := conn.Open()
	if err != nil {
		return nil, err
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(ctx, introspectTimeout)
	defer cancel()

	rows, err := db.QueryContext(ctx, emptyResultQuery(conn.Driver, query))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return rows.Columns()
}

func skipWhitespace(s string, idx int) int {
	for idx < len(s) && unicode.IsSpace(rune(s[idx])) {
		idx++
	}
	return idx
}

func isWordBoundary(s string, idx int) bool {
	if idx < 0 || idx >= len(s) {
		return true
	}
	r := rune(s[idx])
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
}

func hasKeywordAt(s string, idx int, kw string) bool {
	if idx+len(kw) > len(s) {
		return false
	}
	if !strings.EqualFold(s[idx:idx+len(kw)], kw) {
		return false
	}
	return isWordBoundary(s, idx-1) && isWordBoundary(s, idx+len(kw))
}

func findTopLevelKeyword(s string, start int, kw string) int {
	depth := 0
	var quote byte
	for i := start; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == quote {
				if i+1 < len(s) && s[i+1] == quote {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && hasKeywordAt(s, i, kw) {
				return i
			}
		}
	}
	return -1
}

func splitTopLevelCommas(s string) []string {
	var parts []string
	depth := 0
	var quote byte
	last := 0

	for i := 0; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == quote {
				if i+1 < len(s) && s[i+1] == quote {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, s[last:i])
				last = i + 1
			}
		}
	}
	parts = append(parts, s[last:])
	return parts
}

func extractParenContent(s string, openIdx int) (string, bool) {
	depth := 0
	var quote byte
	for i := openIdx; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == quote {
				if i+1 < len(s) && s[i+1] == quote {
					i++
					continue
				}
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[openIdx+1 : i], true
			}
		}
	}
	return "", false
}

func extractProjectionName(expr string) string {
	expr = strings.TrimSpace(expr)
	if expr == "" || expr == "*" || strings.HasSuffix(expr, ".*") {
		return ""
	}

	// Check for explicit "AS <alias>" at depth 0.
	if asIdx := findTopLevelKeyword(expr, 0, "AS"); asIdx != -1 {
		alias := strings.TrimSpace(expr[asIdx+2:])
		return cleanIdentifier(alias)
	}

	// Check for implicit alias after closing paren or whitespace (e.g. "COUNT(*) total" or "u.name user_name").
	depth := 0
	var quote byte
	lastSpace := -1
	for i := 0; i < len(expr); i++ {
		ch := expr[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && unicode.IsSpace(rune(ch)) {
				lastSpace = i
			}
		}
	}

	if lastSpace != -1 {
		tail := strings.TrimSpace(expr[lastSpace+1:])
		if tail != "" && !strings.HasPrefix(tail, "(") {
			return cleanIdentifier(tail)
		}
	}

	// Strip table prefix (e.g. "u.name" -> "name") when not inside a function call.
	if dotIdx := strings.LastIndex(expr, "."); dotIdx != -1 && !strings.Contains(expr, "(") {
		return cleanIdentifier(expr[dotIdx+1:])
	}

	return cleanIdentifier(expr)
}

func cleanIdentifier(ident string) string {
	ident = strings.TrimSpace(ident)
	ident = strings.Trim(ident, "\"`[]")
	if ident == "" || ident == "*" {
		return ""
	}
	return ident
}
