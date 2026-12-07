package deployment

import (
	"context"
	"github.com/lengzhao/pluginkit"
	"github.com/lengzhao/vm/cap/contract"
)

type Validator struct{}

func (Validator) ValidateContract(ctx context.Context, c *contract.Contract) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ValidateRecord(c)
}
func NewValidator(struct{}) (contract.ContractValidator, error) { return Validator{}, nil }
func init()                                                     { pluginkit.Register("deployment/validator", NewValidator) }
