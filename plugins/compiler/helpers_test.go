package compiler

import (
	"testing"

	capbuilder "github.com/lengzhao/vm/cap/builder"
	capcompiler "github.com/lengzhao/vm/cap/compiler"
	capgas "github.com/lengzhao/vm/cap/gas"
	"github.com/lengzhao/vm/gosource"
	builderplugin "github.com/lengzhao/vm/plugins/builder"
	gofrontend "github.com/lengzhao/vm/plugins/frontend/golang"
)

type testDependencies struct {
	Frontend capcompiler.Frontend
	Builder  capbuilder.Builder
	Policy   gosource.SourcePolicy
	Profiler capgas.GasProfileBuilder
}

func testFrontend(t *testing.T, d testDependencies) capcompiler.Frontend {
	t.Helper()
	f, err := gofrontend.New(gofrontend.Config{}, gofrontend.Deps{Policy: d.Policy, Profiler: d.Profiler})
	if err != nil {
		t.Fatal(err)
	}
	return f
}
func newTestCompiler(t *testing.T, o Options, d testDependencies) (*Compiler, error) {
	t.Helper()
	if d.Frontend == nil {
		d.Frontend = testFrontend(t, d)
	}
	if d.Builder == nil {
		d.Builder = builderplugin.NewBackend(builderplugin.Options{})
	}
	return NewCompiler(o, Deps{Frontend: d.Frontend, Builder: d.Builder})
}
