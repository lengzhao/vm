package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPluginArchitecture(t *testing.T) {
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || strings.HasPrefix(d.Name(), ".codegraph") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel("..", path)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "internal/") {
			t.Errorf("implementation outside plugins: %s", rel)
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, s := range f.Imports {
			imp, _ := strconv.Unquote(s.Path.Value)
			if strings.HasPrefix(rel, "plugins/") && !strings.HasPrefix(rel, "plugins/all/") && strings.Contains(imp, "/vm/plugins/") {
				t.Errorf("plugin imports implementation: %s -> %s", rel, imp)
			}
			if strings.HasPrefix(rel, "cap/") && (strings.Contains(imp, "/vm/plugins/") || strings.Contains(imp, "/vm/assembly") || imp == "github.com/lengzhao/pluginkit") {
				t.Errorf("contract depends on implementation: %s -> %s", rel, imp)
			}
			if strings.HasPrefix(rel, "plugins/execution/") && (strings.HasSuffix(imp, "/plugins/state") || strings.HasSuffix(imp, "/plugins/compiler") || strings.HasSuffix(imp, "/cap/compiler") || strings.HasSuffix(imp, "/cap/app")) {
				t.Errorf("execution depends on build/backend implementation: %s -> %s", rel, imp)
			}
			if strings.HasPrefix(rel, "artifact/") && imp == "github.com/lengzhao/vm/plugins/deployment" {
				t.Errorf("artifact depends on deployment implementation: %s", rel)
			}
			if strings.HasPrefix(rel, "plugins/") && imp == "github.com/lengzhao/vm/core" {
				t.Errorf("plugin depends on legacy core: %s", rel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFinalArchitectureHasNoCompatibilityLayer(t *testing.T) {
	for _, path := range []string{"../core", "../plugins/compat", "../plugins/engine"} {
		if entries, err := filepath.Glob(path + "/*.go"); err == nil && len(entries) > 0 {
			t.Errorf("compatibility layer remains: %s", path)
		}
	}
}
