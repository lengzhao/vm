// Package rollback shows transaction rollback for business errors and Gas limits.
package rollback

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
	contractapi.Log("Written", "value", value)
	return nil
}
func Fail() error {
	if err := Write("rejected"); err != nil {
		return err
	}
	return errors.New("business rule rejected")
}
func Burn() error {
	if err := Write("out-of-gas"); err != nil {
		return err
	}
	// The frontend injects Gas charges at loop sites; no manual charge is needed.
	for i := 0; i < 10000; i++ {
	}
	return nil
}
