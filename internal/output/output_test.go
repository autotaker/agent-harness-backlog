package output

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

func init() {
	sql.Register("output-test-driver", outputTestDriver{})
}

func TestWriteJSONPreservesSQLValues(t *testing.T) {
	rows := newFakeRows(
		[]string{"id", "name", "ratio", "missing", "payload"},
		[]any{int64(42), "worker-1", float64(1.5), nil, []byte{0x00, 0xff}},
	)

	var got bytes.Buffer
	if err := WriteJSON(&got, rows); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}

	const want = `[{"id":42,"name":"worker-1","ratio":1.5,"missing":null,"payload":{"$base64":"AP8="}}]`
	if got.String() != want {
		t.Fatalf("WriteJSON() = %q, want %q", got.String(), want)
	}
	if !rows.closed {
		t.Fatal("WriteJSON() did not close rows")
	}
}

func TestWriteJSONAcceptsSQLRowsAndUsesColumnTypes(t *testing.T) {
	db, err := sql.Open("output-test-driver", "")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	defer db.Close()

	rows, err := db.Query("SELECT text_value, blob_value")
	if err != nil {
		t.Fatalf("Query() error = %v", err)
	}

	var got bytes.Buffer
	if err := WriteJSON(&got, rows); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	if got.String() != `[{"text_value":"hello","blob_value":{"$base64":"AQI="}}]` {
		t.Fatalf("WriteJSON() = %q", got.String())
	}
}

func TestWriteJSONLStreamsRows(t *testing.T) {
	rows := newFakeRows(
		[]string{"id", "event"},
		[]any{int64(1), "created"},
		[]any{int64(2), "completed"},
	)

	var got bytes.Buffer
	if err := WriteJSONL(&got, rows); err != nil {
		t.Fatalf("WriteJSONL() error = %v", err)
	}

	const want = "{\"id\":1,\"event\":\"created\"}\n{\"id\":2,\"event\":\"completed\"}\n"
	if got.String() != want {
		t.Fatalf("WriteJSONL() = %q, want %q", got.String(), want)
	}
	if rows.nextCalls != 3 {
		t.Fatalf("WriteJSONL() Next calls = %d, want 3", rows.nextCalls)
	}
}

func TestWriteCSVUsesRFC4180EscapingAndNullRepresentations(t *testing.T) {
	rows := newFakeRows(
		[]string{"name", "note", "missing", "payload"},
		[]any{"worker-1", "line one\nline two", nil, []byte{1, 2}},
	)

	var got bytes.Buffer
	if err := WriteCSV(&got, rows); err != nil {
		t.Fatalf("WriteCSV() error = %v", err)
	}

	const want = "name,note,missing,payload\r\nworker-1,\"line one\r\nline two\",,<blob:2 bytes>\r\n"
	if got.String() != want {
		t.Fatalf("WriteCSV() = %q, want %q", got.String(), want)
	}
}

func TestWriteTableAlignsHeadersAndReadableValues(t *testing.T) {
	rows := newFakeRows(
		[]string{"id", "title", "note"},
		[]any{int64(1), "task", nil},
		[]any{int64(2), "longer", "line\nnext"},
	)

	var got bytes.Buffer
	if err := WriteTable(&got, rows); err != nil {
		t.Fatalf("WriteTable() error = %v", err)
	}

	const want = "id | title  | note      \n--+------+----------\n1  | task   | NULL      \n2  | longer | line\\nnext\n"
	if got.String() != want {
		t.Fatalf("WriteTable() = %q, want %q", got.String(), want)
	}
}

func TestWriteTableTruncatesOnlyWhenRequested(t *testing.T) {
	rows := newFakeRows([]string{"title"}, []any{"abcdef"})

	var got bytes.Buffer
	if err := WriteTable(&got, rows, TableOptions{MaxColumnWidth: 5}); err != nil {
		t.Fatalf("WriteTable() error = %v", err)
	}

	const want = "title\n-----\nabcd…\n"
	if got.String() != want {
		t.Fatalf("WriteTable() = %q, want %q", got.String(), want)
	}
}

func TestWriteRejectsDuplicateColumnsBeforeWriting(t *testing.T) {
	formats := []Format{FormatTable, FormatJSON, FormatJSONL, FormatCSV}
	for _, format := range formats {
		t.Run(string(format), func(t *testing.T) {
			rows := newFakeRows([]string{"id", "id"}, []any{int64(1), int64(2)})
			var got bytes.Buffer
			if err := Write(&got, rows, format); !errors.Is(err, ErrDuplicateColumnName) {
				t.Fatalf("Write() error = %v, want ErrDuplicateColumnName", err)
			}
			if got.Len() != 0 {
				t.Fatalf("Write() wrote %q before rejecting duplicate columns", got.String())
			}
			if !rows.closed {
				t.Fatal("Write() did not close rows after rejecting columns")
			}
		})
	}
}

func TestWriteReturnsColumnsProviderError(t *testing.T) {
	want := errors.New("columns provider failed")
	rows := newFakeRows([]string{"id"})
	rows.columnsErr = want

	err := WriteJSON(io.Discard, rows)
	if !errors.Is(err, want) {
		t.Fatalf("WriteJSON() error = %v, want columns provider error", err)
	}
}

func TestWriteReturnsScanProviderError(t *testing.T) {
	want := errors.New("scan provider failed")
	rows := newFakeRows([]string{"id"}, []any{int64(1)})
	rows.scanErr = want

	err := WriteJSON(io.Discard, rows)
	if !errors.Is(err, want) {
		t.Fatalf("WriteJSON() error = %v, want scan provider error", err)
	}
}

func TestWriteJSONPropagatesRowErrorWithoutClosingAsSuccess(t *testing.T) {
	rows := newFakeRows([]string{"id"}, []any{int64(1)})
	rows.rowsErr = errors.New("context canceled")

	var got bytes.Buffer
	err := WriteJSON(&got, rows)
	if err == nil || !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("WriteJSON() error = %v, want context canceled", err)
	}
	if got.String() != `[{"id":1}` {
		t.Fatalf("WriteJSON() = %q, want incomplete document", got.String())
	}
}

func TestWriteStreamsAndStopsOnWriterError(t *testing.T) {
	rows := newFakeRows(
		[]string{"id"},
		[]any{int64(1)},
		[]any{int64(2)},
		[]any{int64(3)},
	)
	writer := &failWriter{failAfter: 1}

	err := WriteJSON(writer, rows)
	if err == nil {
		t.Fatal("WriteJSON() error = nil, want writer error")
	}
	if rows.nextCalls != 1 {
		t.Fatalf("WriteJSON() consumed %d rows after writer failure, want 1", rows.nextCalls)
	}
}

func TestWriteReturnsCloseError(t *testing.T) {
	rows := newFakeRows([]string{"id"})
	rows.closeErr = errors.New("close failed")

	var got bytes.Buffer
	err := WriteJSONL(&got, rows)
	if err == nil || !strings.Contains(err.Error(), "close failed") {
		t.Fatalf("WriteJSONL() error = %v, want close failed", err)
	}
}

func TestWriteJSONValueSupportsMutationEnvelopeTypes(t *testing.T) {
	value := struct {
		Backlog map[string]any   `json:"backlog"`
		Events  []map[string]any `json:"events"`
	}{
		Backlog: map[string]any{"id": int64(42)},
		Events:  []map[string]any{},
	}

	var got bytes.Buffer
	if err := WriteJSONValue(&got, value); err != nil {
		t.Fatalf("WriteJSONValue() error = %v", err)
	}
	if got.String() != "{\"backlog\":{\"id\":42},\"events\":[]}\n" {
		t.Fatalf("WriteJSONValue() = %q", got.String())
	}
}

func TestWriteRejectsUnknownFormat(t *testing.T) {
	err := Write(io.Discard, newFakeRows([]string{"id"}), Format("yaml"))
	if !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("Write() error = %v, want ErrUnsupportedFormat", err)
	}
}

func TestWritePanicsForNilRows(t *testing.T) {
	assertOutputPanics(t, func() {
		_ = WriteJSON(io.Discard, nil)
	})
}

func TestWriteJSONObjectPanicsForColumnValueMismatch(t *testing.T) {
	assertOutputPanics(t, func() {
		_ = writeJSONObject(io.Discard, []string{"id"}, nil)
	})
}

type fakeRows struct {
	columns  []string
	data     [][]any
	position int
	current  int

	nextCalls  int
	rowsErr    error
	scanErr    error
	columnsErr error
	closeErr   error
	closed     bool
}

func newFakeRows(columns []string, data ...[]any) *fakeRows {
	return &fakeRows{columns: columns, data: data, current: -1}
}

func (r *fakeRows) Columns() ([]string, error) {
	return append([]string(nil), r.columns...), r.columnsErr
}

func (r *fakeRows) Next() bool {
	r.nextCalls++
	if r.position >= len(r.data) {
		return false
	}
	r.current = r.position
	r.position++
	return true
}

func (r *fakeRows) Scan(dest ...any) error {
	if r.scanErr != nil {
		return r.scanErr
	}
	if r.current < 0 || r.current >= len(r.data) {
		return errors.New("scan called without a current row")
	}
	if len(dest) != len(r.data[r.current]) {
		return fmt.Errorf("scan got %d destinations for %d values", len(dest), len(r.data[r.current]))
	}
	for i, destination := range dest {
		value, ok := destination.(*any)
		if !ok {
			return fmt.Errorf("destination %d has type %T", i, destination)
		}
		*value = r.data[r.current][i]
	}
	return nil
}

func (r *fakeRows) Err() error {
	return r.rowsErr
}

func (r *fakeRows) Close() error {
	r.closed = true
	return r.closeErr
}

func assertOutputPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("function did not panic")
		}
	}()
	fn()
}

type failWriter struct {
	writes    int
	failAfter int
}

func (w *failWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.writes > w.failAfter {
		return 0, errors.New("writer failed")
	}
	return len(p), nil
}

type outputTestDriver struct{}

func (outputTestDriver) Open(string) (driver.Conn, error) {
	return outputTestConn{}, nil
}

type outputTestConn struct{}

func (outputTestConn) Prepare(string) (driver.Stmt, error) {
	return outputTestStmt{}, nil
}

func (outputTestConn) Close() error {
	return nil
}

func (outputTestConn) Begin() (driver.Tx, error) {
	return outputTestTx{}, nil
}

type outputTestTx struct{}

func (outputTestTx) Commit() error {
	return nil
}

func (outputTestTx) Rollback() error {
	return nil
}

type outputTestStmt struct{}

func (outputTestStmt) Close() error {
	return nil
}

func (outputTestStmt) NumInput() int {
	return 0
}

func (outputTestStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, driver.ErrSkip
}

func (outputTestStmt) Query([]driver.Value) (driver.Rows, error) {
	return &outputTestRows{position: -1}, nil
}

type outputTestRows struct {
	position int
}

func (r *outputTestRows) Columns() []string {
	return []string{"text_value", "blob_value"}
}

func (r *outputTestRows) Close() error {
	return nil
}

func (r *outputTestRows) Next(dest []driver.Value) error {
	if r.position >= 0 {
		return io.EOF
	}
	r.position++
	dest[0] = []byte("hello")
	dest[1] = []byte{1, 2}
	return nil
}

func (r *outputTestRows) ColumnTypeDatabaseTypeName(index int) string {
	if index == 0 {
		return "TEXT"
	}
	return "BLOB"
}
