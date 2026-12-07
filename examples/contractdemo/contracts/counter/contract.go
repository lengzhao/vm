// Package counter persists state through DefaultObject, never package globals.
package counter

import (
	"errors"
	"strconv"

	"github.com/lengzhao/vm/contractapi"
)

func Read() (int64, error) {
	value, exists, err := contractapi.DefaultObject().Get("count")
	if err != nil || !exists {
		return 0, err
	}
	return strconv.ParseInt(string(value), 10, 64)
}

func Increment(delta int64) (int64, error) {
	if delta <= 0 {
		return 0, errors.New("positive delta required")
	}
	value, err := Read()
	if err != nil {
		return 0, err
	}
	if value > 9223372036854775807-delta {
		return 0, errors.New("counter overflow")
	}
	value += delta
	if err := contractapi.DefaultObject().Set("count", []byte(strconv.FormatInt(value, 10))); err != nil {
		return 0, err
	}
	contractapi.Log("Incremented", "value", value)
	return value, nil
}
