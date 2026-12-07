// Package abi registers callable ABI extraction.
package abi

import (
	"github.com/lengzhao/pluginkit"

	capcompiler "github.com/lengzhao/vm/cap/compiler"
)

type Config struct{}

func New(Config) (capcompiler.ABIGenerator, error) { return NewGenerator(), nil }
func init()                                        { pluginkit.Register("abi/go", New) }
