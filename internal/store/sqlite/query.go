package sqlite

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

var forbiddenQueryTokens = map[string]struct{}{
	"INSERT": {}, "UPDATE": {}, "DELETE": {}, "REPLACE": {}, "UPSERT": {},
	"CREATE": {}, "DROP": {}, "ALTER": {}, "ATTACH": {}, "DETACH": {},
	"PRAGMA": {}, "VACUUM": {}, "REINDEX": {}, "BEGIN": {}, "COMMIT": {},
	"ROLLBACK": {}, "SAVEPOINT": {}, "RELEASE": {},
}

// QueryOptions controls arbitrary read-only query execution.
type QueryOptions struct {
	// MaxRows limits materialized rows. Zero means no application-level limit.
	MaxRows int
}

// QueryResult is a dynamic result suitable for CLI formatters.
type QueryResult struct {
	Columns   []string
	Rows      [][]any
	Truncated bool
}

// Query executes one SELECT/WITH statement against a query-only connection.
func (s *Store) Query(ctx context.Context, statement string, options QueryOptions) (QueryResult, error) {
	if s == nil || s.db == nil {
		return QueryResult{}, errors.New("store is nil")
	}
	if err := ValidateReadOnlyQuery(statement); err != nil {
		return QueryResult{}, err
	}
	if options.MaxRows < 0 {
		return QueryResult{}, errors.New("max rows must not be negative")
	}
	rows, err := s.db.QueryContext(ctx, statement)
	if err != nil {
		return QueryResult{}, fmt.Errorf("execute query: %w", err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return QueryResult{}, fmt.Errorf("read query columns: %w", err)
	}
	if err := validateUniqueColumns(columns); err != nil {
		return QueryResult{}, err
	}
	result := QueryResult{Columns: append([]string(nil), columns...)}
	for rows.Next() {
		if options.MaxRows > 0 && len(result.Rows) >= options.MaxRows {
			result.Truncated = true
			break
		}
		values := make([]any, len(columns))
		destinations := make([]any, len(columns))
		for i := range values {
			destinations[i] = &values[i]
		}
		if err := rows.Scan(destinations...); err != nil {
			return QueryResult{}, fmt.Errorf("scan query row: %w", err)
		}
		for i, value := range values {
			if blob, ok := value.([]byte); ok {
				values[i] = NewQueryBlob(blob)
			}
		}
		result.Rows = append(result.Rows, values)
	}
	if err := rows.Err(); err != nil {
		return QueryResult{}, fmt.Errorf("read query rows: %w", err)
	}
	return result, nil
}

// QueryBlob is the JSON-safe representation of a SQLite BLOB.
type QueryBlob struct {
	Base64 string `json:"$base64"`
}

// NewQueryBlob converts raw BLOB bytes to the public representation.
func NewQueryBlob(value []byte) QueryBlob {
	return QueryBlob{Base64: base64.StdEncoding.EncodeToString(value)}
}

// ValidateReadOnlyQuery validates a single statement before it reaches SQLite.
func ValidateReadOnlyQuery(statement string) error {
	if strings.TrimSpace(statement) == "" {
		return errors.New("query is empty")
	}
	tokens, semicolonCount, err := tokenizeQuery(statement)
	if err != nil {
		return err
	}
	if semicolonCount > 1 {
		return errors.New("query must contain one statement")
	}
	if len(tokens) == 0 || (tokens[0] != "SELECT" && tokens[0] != "WITH") {
		return errors.New("query must begin with SELECT or WITH")
	}
	for _, token := range tokens {
		if _, forbidden := forbiddenQueryTokens[token]; forbidden {
			return fmt.Errorf("query token %s is not allowed", token)
		}
	}
	return nil
}

func validateUniqueColumns(columns []string) error {
	seen := make(map[string]struct{}, len(columns))
	for _, column := range columns {
		if _, exists := seen[column]; exists {
			return fmt.Errorf("duplicate query column %q", column)
		}
		seen[column] = struct{}{}
	}
	return nil
}

func tokenizeQuery(statement string) ([]string, int, error) {
	tokens := make([]string, 0)
	semicolonCount := 0
	for i := 0; i < len(statement); {
		character := statement[i]
		if unicode.IsSpace(rune(character)) {
			i++
			continue
		}
		if character == ';' {
			semicolonCount++
			if strings.TrimSpace(statement[i+1:]) != "" {
				return nil, semicolonCount, errors.New("query must contain one statement")
			}
			i++
			continue
		}
		if character == '-' && i+1 < len(statement) && statement[i+1] == '-' {
			return nil, semicolonCount, errors.New("SQL comments are not allowed")
		}
		if character == '/' && i+1 < len(statement) && statement[i+1] == '*' {
			return nil, semicolonCount, errors.New("SQL comments are not allowed")
		}
		if character == '\'' {
			i = skipQuoted(statement, i, '\'')
			if i < 0 {
				return nil, semicolonCount, errors.New("unterminated SQL string")
			}
			continue
		}
		if character == '"' || character == '`' {
			i = skipQuoted(statement, i, character)
			if i < 0 {
				return nil, semicolonCount, errors.New("unterminated SQL identifier")
			}
			continue
		}
		if character == '[' {
			end := strings.IndexByte(statement[i+1:], ']')
			if end < 0 {
				return nil, semicolonCount, errors.New("unterminated SQL identifier")
			}
			i += end + 2
			continue
		}
		if isSQLWordCharacter(character) {
			start := i
			for i < len(statement) && isSQLWordCharacter(statement[i]) {
				i++
			}
			tokens = append(tokens, strings.ToUpper(statement[start:i]))
			continue
		}
		i++
	}
	return tokens, semicolonCount, nil
}

func skipQuoted(statement string, start int, quote byte) int {
	for i := start + 1; i < len(statement); i++ {
		if statement[i] != quote {
			continue
		}
		if i+1 < len(statement) && statement[i+1] == quote {
			i++
			continue
		}
		return i + 1
	}
	return -1
}

func isSQLWordCharacter(value byte) bool {
	return value == '_' || value >= '0' && value <= '9' || value >= 'A' && value <= 'Z' || value >= 'a' && value <= 'z'
}
