package assembly_test

import (
	"testing"

	"github.com/lengzhao/vm/assembly"
	"github.com/lengzhao/vm/cap/compiler"
	"github.com/lengzhao/vm/cap/execution"
)

func TestIndependentPresets(t *testing.T) {
	o := assembly.Options{ContractStorageDir: t.TempDir(), RequireDeterminism: true, EnableSecurityChecks: true, EnableGasMetering: true}
	c, e := assembly.CompilerConfig(o), assembly.ExecutionConfig(o)
	for _, name := range []string{"runner", "state", "contracts", "kernel", "executor", "validator"} {
		if _, ok := c.Plugins[name]; ok {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"compiler", "builder", "frontend", "policy", "profiler", "abi", "security", "injector"} {
		if _, ok := e.Plugins[name]; ok {
			t.Fatal(name)
		}
	}
	_, cr, err := assembly.BuildAs[compiler.ContractCompiler](t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	if err = cr.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	delete(c.Plugins["policy"].(map[string]any), "use")
	_, er, err := assembly.BuildAs[execution.Executor](t.Context(), e)
	if err != nil {
		t.Fatal(err)
	}
	if err = er.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestPresetDeterminism(t *testing.T) {
	for _, required := range []bool{false, true} {
		cfg := assembly.DefaultConfig(assembly.Options{RequireDeterminism: required})
		for _, id := range []string{"policy", "frontend", "compiler", "validator"} {
			key := "requireDeterminism"
			if id == "policy" {
				key = "deterministic"
			}
			if cfg.Plugins[id].(map[string]any)["config"].(map[string]any)[key] != required {
				t.Fatal(id, required)
			}
		}
	}
}

func TestCompilerRejectsContradictoryPolicy(t *testing.T) {
	cfg := assembly.CompilerConfig(assembly.Options{})
	cfg.Plugins["compiler"].(map[string]any)["config"].(map[string]any)["requireDeterminism"] = true
	if _, rt, err := assembly.BuildAs[compiler.ContractCompiler](t.Context(), cfg); err == nil {
		defer rt.Stop(t.Context())
		t.Fatal("deterministic compiler accepted development frontend")
	}
}

func TestMultiRootRejectsInvalidSelection(t *testing.T) {
	type services struct {
		VM           any   `json:"vm"`
		Dependencies []any `json:"dependencies"`
	}
	for _, roots := range [][]string{{"vm", "vm"}, {"missing"}, {"dependencies"}, {""}} {
		cfg := assembly.DefaultConfig(assembly.Options{})
		cfg.Root = ""
		cfg.Roots = roots
		if _, life, err := assembly.BuildServices[services](t.Context(), cfg); err == nil {
			life.Stop(t.Context())
			t.Fatal(roots)
		}
	}
}
