// Package crosscall is deployed twice to demonstrate separate namespaces and
// one shared transaction across parent and child frames.
package crosscall

import (
	"errors"
	"github.com/lengzhao/vm/contractapi"
)

func Read() (string, error) {
	value, _, err := contractapi.DefaultObject().Get("value")
	return string(value), err
}
func Write(value string) error {
	if err := contractapi.DefaultObject().Set("value", []byte(value)); err != nil {
		return err
	}
	contractapi.Log("Child", "value", value)
	return nil
}
func Relay(child, value string, fail bool) error {
	if err := contractapi.DefaultObject().Set("value", []byte("parent:"+value)); err != nil {
		return err
	}
	contractapi.Log("Before")
	if _, err := contractapi.Call(child, "Write", value); err != nil {
		return err
	}
	contractapi.Log("After")
	if fail {
		return errors.New("parent rejected after child success")
	}
	return nil
}
