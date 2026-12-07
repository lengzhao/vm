// Package deployment registers contract deployment independently of storage.
package deployment

import (
	"github.com/lengzhao/pluginkit"

	capcontract "github.com/lengzhao/vm/cap/contract"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	cappolicy "github.com/lengzhao/vm/cap/policy"
)

type Config struct{}
type Deps struct {
	Store     capcontract.ContractCreator `json:"store"`
	Validator cappolicy.ArtifactValidator `json:"validator"`
}

func New(_ Config, d Deps) (capdeployment.ContractDeployer, error) {
	return NewDeployer(d.Store, d.Validator)
}
func init() { pluginkit.Register("deployment/default", New) }
