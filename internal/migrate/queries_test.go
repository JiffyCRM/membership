package migrate

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

var queryCallPattern = regexp.MustCompile(`query\("([a-z0-9_]+)"\)`)

func TestAllReferencedQueriesExist(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob Go files: %v", err)
	}

	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		for _, match := range queryCallPattern.FindAllStringSubmatch(string(data), -1) {
			if !queries.Has(match[1]) {
				t.Fatalf("%s references missing embedded query %q", file, match[1])
			}
		}
	}
}
