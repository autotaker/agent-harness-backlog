package output

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Format identifies a supported output representation.
type Format string

const (
	// FormatTable is a human-readable aligned table.
	FormatTable Format = "table"
	// FormatJSON is one JSON array containing one object per row.
	FormatJSON Format = "json"
	// FormatJSONL is one JSON object per line.
	FormatJSONL Format = "jsonl"
	// FormatCSV is an RFC 4180-compatible CSV document with a header row.
	FormatCSV Format = "csv"
)

// TableOptions controls optional table-only presentation behavior.
// A zero value preserves every cell without truncation.
type TableOptions struct {
	// MaxColumnWidth truncates cells, including headers, when positive. A
	// Unicode ellipsis is used when there is room for one.
	MaxColumnWidth int
	// NoTruncate disables MaxColumnWidth. It is useful when the option is
	// passed through from a CLI flag while retaining the configured width.
	NoTruncate bool
}

// Write formats rows using format and writes the result to w. JSON, JSONL,
// and CSV consume rows one at a time; table output buffers formatted cells so
// that column widths can be aligned.
func Write(w io.Writer, rows Rows, format Format) error {
	switch format {
	case FormatTable:
		return WriteTable(w, rows)
	case FormatJSON:
		return WriteJSON(w, rows)
	case FormatJSONL:
		return WriteJSONL(w, rows)
	case FormatCSV:
		return WriteCSV(w, rows)
	default:
		return fmt.Errorf("%w: %q", ErrUnsupportedFormat, format)
	}
}

// WriteTable writes a stable header, separator, and aligned rows. The
// optional argument controls presentation only; it does not alter row data
// in the machine-readable formats.
func WriteTable(w io.Writer, rows Rows, options ...TableOptions) error {
	option := TableOptions{}
	if len(options) > 0 {
		option = options[0]
	}
	return withRows(rows, func(reader *rowReader) error {
		formattedRows := make([][]string, 0)
		for reader.rows.Next() {
			values, err := reader.scan()
			if err != nil {
				return err
			}
			formattedRows = append(formattedRows, formatTableRow(values))
		}
		if err := reader.err(); err != nil {
			return err
		}
		return renderTable(w, reader.columns, formattedRows, option)
	})
}

// WriteJSON streams rows as one JSON array of objects. Column order from the
// SQL result is retained in each object.
func WriteJSON(w io.Writer, rows Rows) error {
	return withRows(rows, func(reader *rowReader) error {
		if err := writeString(w, "["); err != nil {
			return err
		}
		first := true
		for reader.rows.Next() {
			values, err := reader.scan()
			if err != nil {
				return err
			}
			if !first {
				if err := writeString(w, ","); err != nil {
					return err
				}
			}
			if err := writeJSONObject(w, reader.columns, values); err != nil {
				return err
			}
			first = false
		}
		if err := reader.err(); err != nil {
			return err
		}
		return writeString(w, "]")
	})
}

// WriteJSONL streams rows as one JSON object followed by a newline per row.
func WriteJSONL(w io.Writer, rows Rows) error {
	return withRows(rows, func(reader *rowReader) error {
		for reader.rows.Next() {
			values, err := reader.scan()
			if err != nil {
				return err
			}
			if err := writeJSONObject(w, reader.columns, values); err != nil {
				return err
			}
			if err := writeString(w, "\n"); err != nil {
				return err
			}
		}
		return reader.err()
	})
}

// WriteCSV streams an RFC 4180-compatible CSV document with column names as
// its first row. NULL is represented by an empty field and BLOB values use
// the same readable byte-count representation as table output.
func WriteCSV(w io.Writer, rows Rows) error {
	return withRows(rows, func(reader *rowReader) error {
		writer := csv.NewWriter(w)
		writer.UseCRLF = true
		if err := writer.Write(reader.columns); err != nil {
			return fmt.Errorf("write CSV header: %w", err)
		}
		for reader.rows.Next() {
			values, err := reader.scan()
			if err != nil {
				return err
			}
			if err := writer.Write(formatCSVRow(values)); err != nil {
				return fmt.Errorf("write CSV row: %w", err)
			}
		}
		writer.Flush()
		if err := writer.Error(); err != nil {
			return fmt.Errorf("flush CSV: %w", err)
		}
		return reader.err()
	})
}

// WriteJSONValue writes an application-defined JSON document. It is useful
// for mutation envelopes whose resource and event types belong to the
// application layer; output does not need to import those domain types.
func WriteJSONValue(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("encode JSON value: %w", err)
	}
	return nil
}

func formatTableRow(values []any) []string {
	formatted := make([]string, len(values))
	for i, value := range values {
		formatted[i] = tableCell(value)
	}
	return formatted
}

func formatCSVRow(values []any) []string {
	formatted := make([]string, len(values))
	for i, value := range values {
		if value == nil {
			formatted[i] = ""
			continue
		}
		formatted[i] = csvCell(value)
	}
	return formatted
}

func tableCell(value any) string {
	if value == nil {
		return "NULL"
	}
	if blob, ok := blobBytes(value); ok {
		return fmt.Sprintf("<blob:%d bytes>", len(blob))
	}
	return escapeTableCell(fmt.Sprint(value))
}

func csvCell(value any) string {
	if blob, ok := blobBytes(value); ok {
		return fmt.Sprintf("<blob:%d bytes>", len(blob))
	}
	return fmt.Sprint(value)
}

func blobBytes(value any) ([]byte, bool) {
	switch value := value.(type) {
	case sql.RawBytes:
		return []byte(value), true
	case []byte:
		return value, true
	default:
		return nil, false
	}
}

func escapeTableCell(value string) string {
	return strings.NewReplacer("\\", "\\\\", "\r", "\\r", "\n", "\\n", "\t", "\\t").Replace(value)
}

func renderTable(w io.Writer, columns []string, rows [][]string, options TableOptions) error {
	header := make([]string, len(columns))
	for i, column := range columns {
		header[i] = escapeTableCell(column)
	}
	if !options.NoTruncate && options.MaxColumnWidth > 0 {
		for i := range header {
			header[i] = truncate(header[i], options.MaxColumnWidth)
		}
		for rowIndex := range rows {
			for columnIndex := range rows[rowIndex] {
				rows[rowIndex][columnIndex] = truncate(rows[rowIndex][columnIndex], options.MaxColumnWidth)
			}
		}
	}

	widths := make([]int, len(header))
	for i, column := range header {
		widths[i] = len([]rune(column))
	}
	for _, row := range rows {
		for i, cell := range row {
			if width := len([]rune(cell)); width > widths[i] {
				widths[i] = width
			}
		}
	}

	if err := writeTableRecord(w, header, widths); err != nil {
		return err
	}
	if err := writeTableSeparator(w, widths); err != nil {
		return err
	}
	for _, row := range rows {
		if err := writeTableRecord(w, row, widths); err != nil {
			return err
		}
	}
	return nil
}

func writeTableRecord(w io.Writer, cells []string, widths []int) error {
	var line bytes.Buffer
	for i, cell := range cells {
		if i > 0 {
			line.WriteString(" | ")
		}
		line.WriteString(cell)
		line.WriteString(strings.Repeat(" ", widths[i]-len([]rune(cell))))
	}
	line.WriteByte('\n')
	return writeBytes(w, line.Bytes())
}

func writeTableSeparator(w io.Writer, widths []int) error {
	var line bytes.Buffer
	for i, width := range widths {
		if i > 0 {
			line.WriteByte('+')
		}
		line.WriteString(strings.Repeat("-", width))
	}
	line.WriteByte('\n')
	return writeBytes(w, line.Bytes())
}

func truncate(value string, maxWidth int) string {
	if maxWidth <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= maxWidth {
		return value
	}
	if maxWidth < 4 {
		return string(runes[:maxWidth])
	}
	return string(runes[:maxWidth-1]) + "…"
}

func writeJSONObject(w io.Writer, columns []string, values []any) error {
	if len(columns) != len(values) {
		panic(fmt.Sprintf("write JSON object: got %d values for %d columns", len(values), len(columns)))
	}
	if err := writeString(w, "{"); err != nil {
		return err
	}
	for i, column := range columns {
		if i > 0 {
			if err := writeString(w, ","); err != nil {
				return err
			}
		}
		key, err := json.Marshal(column)
		if err != nil {
			return fmt.Errorf("encode JSON column name: %w", err)
		}
		if err := writeBytes(w, key); err != nil {
			return err
		}
		if err := writeString(w, ":"); err != nil {
			return err
		}
		if err := writeJSONValue(w, values[i]); err != nil {
			return err
		}
	}
	return writeString(w, "}")
}

func writeJSONValue(w io.Writer, value any) error {
	if blob, ok := blobBytes(value); ok {
		encoded := base64.StdEncoding.EncodeToString(blob)
		value = struct {
			Base64 string `json:"$base64"`
		}{Base64: encoded}
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode JSON value: %w", err)
	}
	return writeBytes(w, encoded)
}

func writeString(w io.Writer, value string) error {
	return writeBytes(w, []byte(value))
}

func writeBytes(w io.Writer, value []byte) error {
	written, err := w.Write(value)
	if err != nil {
		return err
	}
	if written != len(value) {
		return io.ErrShortWrite
	}
	return nil
}
