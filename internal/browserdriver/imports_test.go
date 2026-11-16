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
// import go-rod. Every other production file has to go through
// internal/browserdriver, so a later driver swap stays a one-file change.
//
// Test files and the examples module are exempt: they may launch a browser on
// their own, and they never ship.
func TestNoDirectRodImports(t *testing.T) {
	root := filepath.Join("..", "..")
	adapterDir := filepath.Join(root, "internal", "browserdriver")

	skipDirs := map[string]bool{
		".git":      true,
		".cache":    true,
		".modcache": true,
		"examples":  true,
		"user_data": true,
		"assets":    true,
		"docs":      true,
	}

	var offenders []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] || path == adapterDir {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if parseErr != nil {
			return parseErr
		}
		for _, imp := range file.Imports {
			if strings.Contains(imp.Path.Value, "go-rod") {
				rel, relErr := filepath.Rel(root, path)
				if relErr != nil {
					rel = path
				}
				offenders = append(offenders, rel)
				break
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}

	for _, file := range offenders {
		t.Errorf("%s imports go-rod directly; use internal/browserdriver instead", file)
	}
}
