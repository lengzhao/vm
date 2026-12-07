package compiler

import (
	"testing"
)

func TestCompilerRequiresExplicitDependencies(t *testing.T) {
	for name, deps := range map[string]Dependencies{
		"both":     {},
		"frontend": {Builder: &rejectingBuilder{}},
		"builder":  {Frontend: rejectingFrontend{}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NewCompiler(Options{}, deps); err == nil {
				t.Fatal("missing dependency accepted")
			}
		})
	}
}
