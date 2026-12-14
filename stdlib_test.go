package microsoftteams_test

import (
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestCoreUsesStdlibOnly(t *testing.T) {
	const core = "github.com/bowerbird-si/laravel-go-microsoft-teams"
	fset := token.NewFileSet()
	for _, dir := range []string{".", "microsoftteamstest"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range file.Imports {
				p, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				if dir == "microsoftteamstest" && p == core {
					continue
				}
				pkg, err := build.Default.Import(p, dir, build.FindOnly)
				if err != nil || !pkg.Goroot {
					t.Errorf("%s imports non-stdlib package %q", path, p)
				}
			}
		}
	}
}
