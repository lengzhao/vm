// Package compiler registers the standalone Go compiler pipeline.
package compiler

import (
	"fmt"
	"time"

	"github.com/lengzhao/pluginkit"

	capbuilder "github.com/lengzhao/vm/cap/builder"
	capcompiler "github.com/lengzhao/vm/cap/compiler"
)

type Config struct {
	IntBits            int    `json:"intBits"`
	TargetOS           string `json:"targetOS"`
	TargetArch         string `json:"targetArch"`
	OutputDir          string `json:"outputDir"`
	BuildTimeout       string `json:"buildTimeout"`
	MaxSourceBytes     int    `json:"maxSourceBytes"`
	RequireDeterminism bool   `json:"requireDeterminism"`
}
type Deps struct {
	Frontend capcompiler.Frontend `json:"frontend"`
	Builder  capbuilder.Builder   `json:"builder"`
}

func New(c Config, d Deps) (capcompiler.ContractCompiler, error)     { return newCompiler(c, d, false) }
func NewWASI(c Config, d Deps) (capcompiler.ContractCompiler, error) { return newCompiler(c, d, true) }
func newCompiler(c Config, d Deps, wasi bool) (capcompiler.ContractCompiler, error) {
	var timeout time.Duration
	var err error
	if c.BuildTimeout != "" {
		timeout, err = time.ParseDuration(c.BuildTimeout)
		if err != nil {
			return nil, err
		}
		if timeout <= 0 {
			return nil, fmt.Errorf("buildTimeout must be positive")
		}
	}
	return NewCompiler(Options{Target: capbuilder.Target{OS: c.TargetOS, Arch: c.TargetArch, IntegerBits: c.IntBits}, WASI: wasi, OutputDir: c.OutputDir, BuildTimeout: timeout, MaxSourceBytes: c.MaxSourceBytes, RequireDeterminism: c.RequireDeterminism}, d)
}
func init() { pluginkit.Register("compiler/go", New); pluginkit.Register("compiler/wasip1", NewWASI) }
