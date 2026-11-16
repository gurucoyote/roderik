package browserdriver_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoDirectRodImports guards the driver boundary: exactly one package may
// import the driver. Every other production file goes through
// internal/browserdriver, so a later driver swap stays a one-file change.
//
// Two exemptions, both deliberate:
//   - lib/proto and lib/input carry CDP wire constants (schema types, key
//     codes). They move with the driver but need no wrapper, so call sites may
//     import them directly; the driver swap touches their import path.
//   - test files and the examples module may start a browser on their own;
//     they never ship.
func TestNoDirectRodImports(t *testing.T) {
	root := filepath.Join("..", "..")
	adapterDir := filepath.Join(root, "internal", "browserdriver")

	skipDirs := map[string]bool{
		".git":      true,
		".cache":    true,
		".modcache": true,
		"examples":  true,
		"user_data": true,
	}

	var offenders []string
	err := filepath.WalkDir(root, func(filePath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] || filePath == adapterDir {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(filePath, ".go") || strings.HasSuffix(filePath, "_test.go") {
			return nil
		}

		file, parseErr := parser.ParseFile(token.NewFileSet(), filePath, nil, parser.ImportsOnly)
		if parseErr != nil {
			return parseErr
		}
		for _, imp := range file.Imports {
			importPath := imp.Path.Value
			if !strings.Contains(importPath, "go-rod") ||
				strings.Contains(importPath, "/lib/proto") ||
				strings.Contains(importPath, "/lib/input") {
				continue
			}
			rel, relErr := filepath.Rel(root, filePath)
			if relErr != nil {
				rel = filePath
			}
			offenders = append(offenders, rel)
			break
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}

	for _, file := range offenders {
		t.Errorf("%s imports the driver directly; use internal/browserdriver instead", file)
	}
}
