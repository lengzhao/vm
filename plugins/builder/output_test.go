package builder

import (
	"context"
	capbuilder "github.com/lengzhao/vm/cap/builder"
	sandbox "github.com/lengzhao/vm/plugins/sandbox/docker"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDockerBuildHonorsOutputFilename(t *testing.T) {
	dir := t.TempDir()
	cli := filepath.Join(dir, "docker")
	log := filepath.Join(dir, "args")
	script := "#!/bin/sh\nif [ \"$1\" = create ]; then printf '%s\\n' \"$@\" > '" + log + "'; echo fake-container; fi\n"
	if err := os.WriteFile(cli, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	d, err := sandbox.New(sandbox.Config{Binary: cli, Image: "sha256:" + strings.Repeat("a", 64)})
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "named-contract")
	b := NewBackend(Options{Sandbox: d})
	if _, err = b.Build(context.Background(), capbuilder.Toolchain{}, capbuilder.Plan{Directory: dir, Output: out}); err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(args), "-o\n/out/named-contract\n") {
		t.Fatalf("output filename ignored: %s", args)
	}
	if !strings.Contains(string(args), "type=bind,src="+dir+",dst=/out\n") {
		t.Fatalf("output parent not mounted: %s", args)
	}
}
