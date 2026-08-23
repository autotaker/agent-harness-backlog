package sqlite

import (
	"strings"
	"testing"
)

func TestValidateReadOnlyQuery(t *testing.T) {
	allowed := []string{
		"SELECT 1",
		"WITH x AS (SELECT 1 AS n) SELECT n FROM x",
		"SELECT 'UPDATE' AS text",
	}
	for _, statement := range allowed {
		if err := ValidateReadOnlyQuery(statement); err != nil {
			t.Errorf("ValidateReadOnlyQuery(%q) = %v", statement, err)
		}
	}
	for _, statement := range []string{
		"INSERT INTO backlogs VALUES (1)",
		"WITH x AS (SELECT 1) DELETE FROM backlogs",
		"SELECT 1; SELECT 2",
		"PRAGMA query_only",
	} {
		if err := ValidateReadOnlyQuery(statement); err == nil {
			t.Errorf("ValidateReadOnlyQuery(%q) unexpectedly succeeded", statement)
		}
	}
	if err := ValidateReadOnlyQuery(strings.Repeat(" ", 3)); err == nil {
		t.Fatal("blank query unexpectedly succeeded")
	}
}
