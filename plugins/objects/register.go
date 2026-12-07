// Package objects registers owned-object storage and independent authorization.
package objects

import (
	"fmt"

	"github.com/lengzhao/pluginkit"

	capobjects "github.com/lengzhao/vm/cap/objects"
)

func NewOwner(struct{}) (capobjects.ObjectAuthorizer, error) { return OwnerPolicy{}, nil }

type Deps struct {
	Authorizer capobjects.ObjectAuthorizer `json:"authorizer"`
}

func New(_ struct{}, d Deps) (capobjects.ObjectService, error) {
	if d.Authorizer == nil {
		return nil, fmt.Errorf("object authorizer required")
	}
	return NewService(d.Authorizer), nil
}
func init() {
	pluginkit.Register("objects/owner", NewOwner)
	pluginkit.Register("objects/transactional", New)
}
