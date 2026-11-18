package migrate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func looksLikeSQL(value string) bool {
	upper := strings.ToUpper(strings.TrimSpace(value))
	if strings.HasPrefix(upper, "SET CONSTRAINTS ") || strings.HasPrefix(upper, "TRUNCATE ") {
		return true
	}
	for _, prefix := range []string{"SELECT ", "INSERT ", "UPDATE ", "DELETE ", "WITH ", "CREATE "} {
		if !strings.HasPrefix(upper, prefix) {
			continue
		}
		return strings.Contains(upper, "$") ||
			strings.Contains(upper, " FROM ") ||
			strings.Contains(upper, " INTO ") ||
			strings.Contains(upper, " TABLE ") ||
			strings.Contains(upper, " WHERE ") ||
			strings.Contains(upper, "\n")
	}
	return false
}

func TestNoInlineSQL(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob Go files: %v", err)
	}

	fset := token.NewFileSet()
	for _, filename := range files {
		if strings.HasSuffix(filename, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filename, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", filename, err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(literal.Value)
			if err != nil {
				return true
			}
			if looksLikeSQL(value) {
				t.Errorf("%s contains inline SQL; move it to internal/migrate/sql", filename)
			}
			return true
		})
	}
}
