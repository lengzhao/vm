package assembly_test

import (
	"testing"

	"github.com/lengzhao/vm/assembly"
	"github.com/lengzhao/vm/cap/compiler"
	"github.com/lengzhao/vm/cap/execution"
	"github.com/lengzhao/vm/cap/policy"
)

func TestIndependentPresets(t *testing.T) {
	o := assembly.Options{ContractStorageDir: t.TempDir(), RequireDeterminism: true, EnableSecurityChecks: true, EnableGasMetering: true}
	c, e := assembly.CompilerConfig(o), assembly.ExecutionConfig(o)
	for _, name := range []string{"runner", "state", "contracts", "kernel", "executor", "validator"} {
		if _, ok := c.Plugins[name]; ok {
			t.Fatal(name)
		}
	}
	for _, name := range []string{"compiler", "builder", "frontend", "injector", "profiler", "abi"} {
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

func TestTypedPolicyPreset(t *testing.T) {
	type deps struct {
		Security policy.SecurityReviewer `json:"security"`
		Policy   policy.SourcePolicy     `json:"policy"`
	}
	graph := assembly.PolicyPlugins(assembly.Options{EnableSecurityChecks: true, RequireDeterminism: true})
	services, rt, err := assembly.BuildInto[deps](t.Context(), graph)
	if err != nil {
		t.Fatal(err)
	}
	if services.Security == nil || services.Policy.ID() == "" || rt.App() != nil {
		t.Error("unexpected policy graph")
	}
	if err = rt.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
}
