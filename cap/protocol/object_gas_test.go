package protocol

import (
	"strings"
	"testing"
)

func TestObjectGasBoundaries(t *testing.T) {
	for _, tc := range []struct {
		k, v           int
		set, get, read uint64
	}{
		{0, 0, 10, 5, 0}, {1, 1, 13, 6, 1}, {63, 255, 13, 6, 1}, {64, 256, 13, 6, 1}, {65, 257, 16, 7, 2}, {1024, 65536, 538, 21, 256},
	} {
		key := strings.Repeat("k", tc.k)
		set, _ := ObjectRequestGas("set", key, make([]byte, tc.v))
		get, _ := ObjectRequestGas("get", key, nil)
		if set != tc.set || get != tc.get || ReadExtra(tc.v) != tc.read {
			t.Fatalf("%+v: got %d %d %d", tc, set, get, ReadExtra(tc.v))
		}
	}
	if DestroyExtra(128, 131071, 917505) != MaxDestroyExtra || DestroyExtra(3, 21, 2049) != 40 {
		t.Fatal("destroy pricing")
	}
}
