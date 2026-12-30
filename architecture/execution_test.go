package architecture_test

import (
	"os/exec"
	"strings"
	"testing"
)

func TestExecutionDependencies(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "../plugins/execution", "../plugins/policy", "../plugins/gas", "../plugins/runner/wazero", "../plugins/executor", "../assembly").CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	for _, path := range strings.Fields(string(out)) {
		switch path {
		case "go/types", "go/importer", "github.com/lengzhao/vm/gosource", "github.com/lengzhao/vm/cap/compiler", "github.com/lengzhao/vm/cap/app":
			t.Error("execution depends on", path)
		}
	}
}
