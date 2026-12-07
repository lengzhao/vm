// Package storage registers artifact persistence without deployment semantics.
package storage

import (
	"github.com/lengzhao/pluginkit"

	capcontract "github.com/lengzhao/vm/cap/contract"
)

type Config struct {
	Directory string `json:"directory"`
}

func New(c Config) (capcontract.ContractStore, error) { return NewStore(c.Directory) }
func init()                                           { pluginkit.Register("storage/filesystem", New) }
