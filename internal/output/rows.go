package output

import (
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// Rows is the subset of *sql.Rows used by the output formatters.
//
// A Rows implementation must keep the values for the current row available
// until Scan returns. *sql.Rows satisfies this interface directly. The
// optional ColumnTypes method is used when it is available to distinguish
// text returned as []byte from BLOB values.
type Rows interface {
	Columns() ([]string, error)
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close() error
}

var (
	// ErrDuplicateColumnName identifies a result set with ambiguous object
	// keys. JSON and JSONL cannot represent such a result unambiguously.
	ErrDuplicateColumnName = errors.New("DUPLICATE_COLUMN_NAME")

	// ErrUnsupportedFormat identifies a format that Write does not support.
	ErrUnsupportedFormat = errors.New("unsupported output format")
)

type columnTypesRows interface {
	ColumnTypes() ([]*sql.ColumnType, error)
}

type rowReader struct {
	rows        Rows
	columns     []string
	columnTypes []*sql.ColumnType
}

func newRowReader(rows Rows) (*rowReader, error) {
	if rows == nil {
		return nil, errors.New("output: nil rows")
	}

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("read columns: %w", err)
	}
	if err := validateColumns(columns); err != nil {
		return nil, err
	}

	var columnTypes []*sql.ColumnType
	if typedRows, ok := rows.(columnTypesRows); ok {
		columnTypes, err = typedRows.ColumnTypes()
		if err != nil {
			return nil, fmt.Errorf("read column types: %w", err)
		}
		if len(columnTypes) != len(columns) {
			return nil, fmt.Errorf("read column types: got %d types for %d columns", len(columnTypes), len(columns))
		}
	}

	return &rowReader{
		rows:        rows,
		columns:     columns,
		columnTypes: columnTypes,
	}, nil
}

func validateColumns(columns []string) error {
	seen := make(map[string]struct{}, len(columns))
	for _, column := range columns {
		if _, ok := seen[column]; ok {
			return fmt.Errorf("%w: %q", ErrDuplicateColumnName, column)
		}
		seen[column] = struct{}{}
	}
	return nil
}

func (r *rowReader) scan() ([]any, error) {
	values := make([]any, len(r.columns))
	destinations := make([]any, len(values))
	for i := range values {
		destinations[i] = &values[i]
	}

	if err := r.rows.Scan(destinations...); err != nil {
		return nil, fmt.Errorf("scan row: %w", err)
	}
	for i, value := range values {
		var columnType *sql.ColumnType
		if i < len(r.columnTypes) {
			columnType = r.columnTypes[i]
		}
		values[i] = normalizeValue(value, columnType)
	}
	return values, nil
}

func (r *rowReader) err() error {
	if err := r.rows.Err(); err != nil {
		return fmt.Errorf("iterate rows: %w", err)
	}
	return nil
}

func withRows(rows Rows, fn func(*rowReader) error) (err error) {
	if rows == nil {
		return errors.New("output: nil rows")
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close rows: %w", closeErr)
		}
	}()

	reader, err := newRowReader(rows)
	if err != nil {
		return err
	}
	return fn(reader)
}

func normalizeValue(value any, columnType *sql.ColumnType) any {
	switch value := value.(type) {
	case sql.RawBytes:
		valueCopy := append([]byte(nil), value...)
		if isTextColumn(columnType) {
			return string(valueCopy)
		}
		return valueCopy
	case []byte:
		valueCopy := append([]byte(nil), value...)
		if isTextColumn(columnType) {
			return string(valueCopy)
		}
		return valueCopy
	default:
		return value
	}
}

func isTextColumn(columnType *sql.ColumnType) bool {
	if columnType == nil {
		return false
	}
	name := columnType.DatabaseTypeName()
	if index := strings.IndexByte(name, '('); index >= 0 {
		name = name[:index]
	}
	name = strings.ToUpper(strings.TrimSpace(name))
	if name == "" {
		return columnType.ScanType() == reflect.TypeOf("")
	}
	return name == "TEXT" || name == "CHAR" || name == "CHARACTER" ||
		name == "VARCHAR" || name == "VARYING CHARACTER" || name == "NCHAR" ||
		name == "NATIVE CHARACTER" || name == "NVARCHAR" || name == "CLOB" ||
		containsTextAffinity(name)
}

func containsTextAffinity(name string) bool {
	return strings.Contains(name, "CHAR") || strings.Contains(name, "CLOB") || strings.Contains(name, "TEXT")
}
