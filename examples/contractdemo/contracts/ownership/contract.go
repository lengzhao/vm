// Package ownership demonstrates host-authorized objects scoped to a contract.
package ownership

import "github.com/lengzhao/vm/contractapi"

func Create(id, value string) error {
	object, err := contractapi.CreateObject(id)
	if err != nil {
		return err
	}
	return object.Set("value", []byte(value))
}
func Put(id, value string) error { return contractapi.OpenObject(id).Set("value", []byte(value)) }
func Read(id string) (string, error) {
	value, _, err := contractapi.OpenObject(id).Get("value")
	return string(value), err
}
func Owner(id string) (string, error) { return contractapi.OpenObject(id).Owner() }
func Transfer(id, to string) error    { return contractapi.OpenObject(id).Transfer(to) }
