package contractruntime

import (
	"os"
	"strings"
	"testing"
)

func TestBundleCannotBeMutatedByCallers(t *testing.T) {
	files := SourceFiles()
	for _, name := range []string{"contractapi/api.go", "plugins/contractruntime/control.go", "cap/protocol/constants.go", "cap/protocol/wire.go"} {
		if files[name] == "" {
			t.Fatalf("missing trusted source %s", name)
		}
		files[name] = "mutated"
	}
	for name, source := range SourceFiles() {
		if source == "mutated" {
			t.Fatalf("shared mutable bundle: %s", name)
		}
	}
}

func TestBinaryDependencyBundledFromPublishedModule(t *testing.T) {
	files := SourceFiles()
	for _, name := range []string{"encoder.go", "decoder.go", "tags.go", "types.go", "strict.go", "go.mod", "LICENSE"} {
		if files["deps/binary/"+name] == "" {
			t.Fatalf("missing published binary source %s", name)
		}
	}
	if !strings.Contains(files["go.mod"], "require github.com/lengzhao/binary "+BinaryModuleVersion) {
		t.Fatal("standalone build does not pin binary version")
	}
	module, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(module), "github.com/lengzhao/binary "+BinaryModuleVersion) {
		t.Fatal("host and standalone dependency versions differ")
	}
	for name := range files {
		if strings.Contains(name, "third_party") {
			t.Fatalf("local snapshot leaked into bundle: %s", name)
		}
	}
}
