package protocol

import (
	"errors"
	"testing"

	binary "github.com/lengzhao/binary"
)

func TestValidateValuesAggregateLimit(t *testing.T) {
	single, err := EncodeValues([]any{make([]byte, 34000)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateValues(append(single, single...)); !errors.Is(err, binary.ErrLimitExceeded) {
		t.Fatal(err)
	}
}
