package execution

import (
	"bytes"
	"context"
	"io"
	"testing"

	caphost "github.com/lengzhao/vm/cap/host"
	"github.com/lengzhao/vm/plugins/objects/defaultobject"
	"github.com/lengzhao/vm/plugins/state"
)

func TestSynchronousHostReplyAndLargeNumbers(t *testing.T) {
	tx, _ := state.NewMemory().Begin(context.Background())
	defer tx.Rollback()
	ctx := caphost.WithObjectStore(context.Background(), defaultobject.Bind(tx, "contract"))
	var input bytes.Buffer
	session := NewSession(ctx, nil, &input, func() {})
	_, err := io.WriteString(session.Stdout(), `{"version":3,"type":"object","op":"set","key":"x","value":"eQ==","gas":20}`+"\n")
	if err != nil || input.Len() == 0 {
		t.Fatalf("host reply missing: %v", err)
	}
	io.WriteString(session.Stdout(), `{"version":3,"ok":true,"gas":20,"result":18446744073709551615}`)
	result, err := session.Result(nil)
	if err != nil || string(result.Data) != "18446744073709551615" {
		t.Fatalf("result=%v err=%v", result, err)
	}
}
func TestSessionRejectsMultipleResponses(t *testing.T) {
	s := NewSession(context.Background(), nil, io.Discard, func() {})
	io.WriteString(s.Stdout(), `{"version":3,"ok":true,"gas":10}{}`)
	if _, err := s.Result(nil); err == nil {
		t.Fatal("multiple responses accepted")
	}
}
