package execution_test

import (
	binary "github.com/lengzhao/binary"
	"testing"
)

func encoded(t testing.TB, v any) string {
	t.Helper()
	b, e := binary.NewCodec(nil).Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
