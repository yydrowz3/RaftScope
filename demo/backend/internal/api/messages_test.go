package api

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Keep every message produced by Go available in all bundled client catalogs.
func TestBackendMessageCatalogCoverage(t *testing.T) {
	keys := map[string]bool{"backend.event.node-started": true, "backend.event.node-stopped": true}
	for _, directory := range []string{"../cluster", "../observe"} {
		entries, err := os.ReadDir(directory)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(directory, entry.Name()), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(node ast.Node) bool {
				literal, ok := node.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return true
				}
				value, _ := strconv.Unquote(literal.Value)
				if strings.HasPrefix(value, "backend.") && value != "backend.event." {
					keys[value] = true
				}
				return true
			})
		}
	}
	for _, language := range []string{"en", "zh-CN", "ja"} {
		data, err := os.ReadFile(filepath.Join("../../../frontend/src/i18n", language+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var catalog map[string]string
		if err := json.Unmarshal(data, &catalog); err != nil {
			t.Fatal(err)
		}
		for key := range keys {
			if catalog[key] == "" {
				t.Errorf("%s is missing %s", language, key)
			}
		}
	}
}
