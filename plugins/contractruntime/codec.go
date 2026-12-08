package contractruntime

import (
	binary "github.com/lengzhao/binary"
	"github.com/lengzhao/vm/cap/protocol"
	"reflect"
)

func codecError(err error) error {
	if err != nil {
		objectIO.Lock()
		if objectIO.callFailure == nil {
			objectIO.callFailure = err
		}
		objectIO.Unlock()
	}
	return err
}
func Encode[T any](v T) ([]byte, error) {
	b, e := binary.NewCodec(consumeGas).Marshal(v)
	return b, codecError(e)
}
func Decode[T any](b []byte) (T, error) {
	var v T
	e := binary.NewCodec(consumeGas).Unmarshal(b, &v)
	return v, codecError(e)
}
func EncodeValue[T any](v T) (protocol.Value, error) {
	c := binary.NewCodec(consumeGas)
	s, e := c.Schema(reflect.TypeOf((*T)(nil)).Elem())
	if e != nil {
		return protocol.Value{}, codecError(e)
	}
	b, e := c.Marshal(v)
	return protocol.Value{Type: s, Data: b}, codecError(e)
}
func DecodeValue[T any](v protocol.Value) (T, error) {
	var out T
	c := binary.NewCodec(consumeGas)
	s, e := c.Schema(reflect.TypeOf((*T)(nil)).Elem())
	if e == nil {
		e = c.CheckSchema(v.Type)
	}
	if e == nil {
		e = protocol.CheckType(v.Type, s)
	}
	if e == nil {
		e = c.Unmarshal(v.Data, &out)
	}
	return out, codecError(e)
}
func GetAs[T any](o Object, k string) (T, bool, error) {
	var z T
	b, ok, e := o.Get(k)
	if e != nil || !ok {
		return z, ok, e
	}
	v, e := Decode[T](b)
	return v, true, e
}
func SetAs[T any](o Object, k string, v T) error {
	b, e := Encode(v)
	if e != nil {
		return e
	}
	return o.Set(k, b)
}
func CallAs[T any](a, f string, args ...any) (T, error) {
	var z T
	s, e := binary.NewCodec(consumeGas).Schema(reflect.TypeOf((*T)(nil)).Elem())
	if e != nil {
		return z, codecError(e)
	}
	v, e := call(a, f, &s, args...)
	if e != nil {
		return z, e
	}
	return DecodeValue[T](v)
}
