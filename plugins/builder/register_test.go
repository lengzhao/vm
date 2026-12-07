package builder

import (
	sandbox "github.com/lengzhao/vm/plugins/sandbox/docker"
	"testing"
)

func TestLocalRejectsSandbox(t *testing.T) {
	if _, err := New(Config{Sandbox: &sandbox.Config{Image: "golang:latest"}}); err == nil {
		t.Fatal("local builder accepted sandbox")
	}
}
func TestDockerRejectsMutableImage(t *testing.T) {
	if _, err := NewDocker(Config{Sandbox: &sandbox.Config{Image: "golang:latest"}}); err == nil {
		t.Fatal("mutable image accepted")
	}
}
func TestDockerConstructionDoesNotStartRuntime(t *testing.T) {
	if _, err := NewDocker(Config{Sandbox: &sandbox.Config{Binary: "/does/not/exist", Image: "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}}); err != nil {
		t.Fatal(err)
	}
}
