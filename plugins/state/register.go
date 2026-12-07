// Package state registers independent state transaction backends.
package state

import (
	"github.com/lengzhao/pluginkit"

	capstate "github.com/lengzhao/vm/cap/state"
)

type Config struct{}

func New(Config) (capstate.StateStore, error) { return NewMemory(), nil }
func NewMVCC(Config) (*MVCC, error)           { return NewMVCCStore(), nil }
func init()                                   { pluginkit.Register("state/memory", New); pluginkit.Register("state/mvcc", NewMVCC) }
