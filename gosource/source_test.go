package gosource

import "testing"

func TestSourceReuseAndTarget(t *testing.T) {
	s := NewSource(`package main
const n int = 1<<40
//vm:view
func Value() int64{return int64(n)}`)
	if err, local := s.CheckTypes(64); err != nil || local != nil {
		t.Fatal(err, local)
	}
	first := s.info
	if _, err := s.CallableABI(); err != nil || first == nil || s.info != first {
		t.Fatal("analysis not reused", err)
	}
	if err, local := s.CheckTypes(32); err == nil || local != nil {
		t.Fatal("target size ignored", err, local)
	}
}
