// Package security registers the AST security reviewer.
package security

import (
	"github.com/lengzhao/pluginkit"

	cappolicy "github.com/lengzhao/vm/cap/policy"
)

type Config struct{}

func New(Config) (cappolicy.SecurityReviewer, error) { return NewReviewer(), nil }
func init()                                          { pluginkit.Register("security/go", New) }
