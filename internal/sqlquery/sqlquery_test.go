package sqlquery

import (
	"testing"
	"testing/fstest"
)

func TestLoad(t *testing.T) {
	fsys := fstest.MapFS{
		"a.sql": &fstest.MapFile{Data: []byte(`
-- name: first
SELECT 1;

-- name: second
SELECT 2
WHERE id = $1;
`)},
	}

	set, err := Load(fsys, "*.sql")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got := set.MustGet("first"); got != "SELECT 1;" {
		t.Fatalf("first = %q", got)
	}
	if got := set.MustGet("second"); got != "SELECT 2\nWHERE id = $1;" {
		t.Fatalf("second = %q", got)
	}
}

func TestLoadRejectsInvalidFiles(t *testing.T) {
	tests := []struct {
		name string
		file string
	}{
		{name: "sql before marker", file: "SELECT 1;"},
		{name: "empty query", file: "-- name: empty\n"},
		{name: "duplicate query", file: "-- name: same\nSELECT 1;\n-- name: same\nSELECT 2;"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fsys := fstest.MapFS{"bad.sql": &fstest.MapFile{Data: []byte(tt.file)}}
			if _, err := Load(fsys, "*.sql"); err == nil {
				t.Fatal("Load() accepted an invalid SQL file")
			}
		})
	}
}

func TestLoadRequiresMatches(t *testing.T) {
	if _, err := Load(fstest.MapFS{}, "*.sql"); err == nil {
		t.Fatal("Load() accepted an empty filesystem")
	}
}
