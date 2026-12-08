package protocol

import (
	"fmt"
	binary "github.com/lengzhao/binary"
	"reflect"
)

// Value is a typed binary payload. Type metadata is checked against the ABI
// before a child call executes; it is never inferred from payload length.
type Value struct {
	Type binary.Schema `json:"type"`
	Data []byte        `json:"data"`
}

func EncodeValues(args []any, charge func(uint64)) ([]Value, error) {
	if len(args) > 256 {
		return nil, binary.ErrLimitExceeded
	}
	c := binary.NewCodec(charge)
	out := make([]Value, 0, len(args))
	total := 0
	for _, arg := range args {
		var v Value
		if encoded, ok := arg.(Value); ok {
			v = encoded
			if e := c.Validate(v.Type, v.Data); e != nil {
				return nil, e
			}
		} else {
			s, e := c.Schema(reflect.TypeOf(arg))
			if e != nil {
				return nil, e
			}
			data, e := c.Marshal(arg)
			if e != nil {
				return nil, e
			}
			v = Value{Type: s, Data: data}
		}
		total += len(v.Data)
		if total > 65536 {
			return nil, binary.ErrLimitExceeded
		}
		out = append(out, v)
	}
	return out, nil
}
func ValidateValue(v Value) error { return binary.NewCodec(nil).Validate(v.Type, v.Data) }
func ValidateValues(v []Value) error {
	if len(v) > 256 {
		return binary.ErrLimitExceeded
	}
	c := binary.NewCodec(nil)
	for _, x := range v {
		if e := c.Validate(x.Type, x.Data); e != nil {
			return e
		}
	}
	return nil
}
func CheckType(got, want binary.Schema) error {
	if !binary.EqualSchema(got, want) {
		return fmt.Errorf("binary type does not match ABI")
	}
	return nil
}
