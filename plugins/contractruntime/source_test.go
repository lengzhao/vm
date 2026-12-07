package contractruntime

import "testing"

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
