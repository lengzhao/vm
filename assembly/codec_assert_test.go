package assembly_test

import (
	"testing"

	binary "github.com/lengzhao/binary"
)

func encoded(t testing.TB, v any) string {
	t.Helper()
	b, e := binary.NewCodec(nil).Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
