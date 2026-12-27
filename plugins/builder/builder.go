package builder

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	capbuilder "github.com/lengzhao/vm/cap/builder"
	"github.com/lengzhao/vm/plugins/artifact"
	sandbox "github.com/lengzhao/vm/plugins/sandbox/docker"
)

type Backend struct {
	sandbox             *sandbox.Docker
	goBinary, goVersion string
}
type Options struct {
	Sandbox             *sandbox.Docker
	GoBinary, GoVersion string
}

func NewBackend(o Options) *Backend {
	if o.GoBinary == "" {
		o.GoBinary = "go"
	}
	if o.GoVersion == "" {
		o.GoVersion = runtime.Version()
	}
	return &Backend{sandbox: o.Sandbox, goBinary: o.GoBinary, goVersion: o.GoVersion}
}
func buildEnvironment() []string {
	// Ignore ambient toolchain, target, workspace and persisted Go configuration.
	overridden := map[string]bool{
		"GOPROXY": true, "GOSUMDB": true, "GOCACHEPROG": true, "GODEBUG": true, "GOPRIVATE": true, "GONOPROXY": true, "GOROOT": true, "GOTOOLDIR": true, "GOENV": true,
		"GOOS": true, "GOARCH": true, "CGO_ENABLED": true,
		"GOTOOLCHAIN": true, "GOFLAGS": true, "GOEXPERIMENT": true,
		"GOWORK": true, "GO111MODULE": true, "GOFIPS140": true,
		"GOAMD64": true, "GOARM64": true, "GOARM": true,
		"GOMIPS": true, "GOMIPS64": true, "GOPPC64": true,
		"GORISCV64": true, "GOWASM": true,
	}
	var env []string
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if !overridden[key] {
			env = append(env, value)
		}
	}
	return append(env, "GOPROXY=off", "GOSUMDB=off", "GOENV=off", "GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH, "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOFLAGS=", "GOEXPERIMENT=", "GOWORK=off", "GO111MODULE=on")
}

func (c *Backend) Probe(ctx context.Context, target capbuilder.Target) (capbuilder.Toolchain, error) {
	targetOS, targetArch := target.OS, target.Arch
	if targetOS == "" || targetArch == "" {
		return capbuilder.Toolchain{}, fmt.Errorf("explicit build target required")
	}
	if c.sandbox != nil {
		env := []string{"PATH=/usr/local/go/bin:/usr/bin:/bin", "HOME=/tmp", "GOCACHE=/tmp/gocache", "GOPATH=/tmp/gopath", "GOTMPDIR=/tmp", "GOENV=off", "GOTOOLCHAIN=local", "GOOS=" + targetOS, "GOARCH=" + targetArch, "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=", "GOEXPERIMENT=", "GO111MODULE=on", "GOPROXY=off", "GOSUMDB=off"}
		out, err := c.sandbox.Run(ctx, "/bin/sh", env, nil, "-c", "/usr/local/go/bin/go version && sha256sum /usr/local/go/bin/go")
		if err != nil {
			return capbuilder.Toolchain{}, fmt.Errorf("probe sandbox toolchain: %w: %s", err, out)
		}
		lines := strings.Split(strings.TrimSpace(out), "\n")
		want := "go version " + c.goVersion + " linux/" + runtime.GOARCH
		if len(lines) != 2 || strings.TrimSpace(lines[0]) != want {
			return capbuilder.Toolchain{}, fmt.Errorf("sandbox Go toolchain mismatch: want %q, got %q", want, out)
		}
		fields := strings.Fields(lines[1])
		if len(fields) != 2 {
			return capbuilder.Toolchain{}, fmt.Errorf("invalid sandbox toolchain digest")
		}
		digest, err := hex.DecodeString(fields[0])
		if err != nil || len(digest) != 32 {
			return capbuilder.Toolchain{}, fmt.Errorf("invalid sandbox toolchain digest")
		}
		return capbuilder.Toolchain{IntegerBits: goIntegerBits(targetArch), CGOEnabled: false, Recipe: "go-build-v1", Flags: buildFlags(), Binary: "/usr/local/go/bin/go", BinarySHA256: fields[0], Version: c.goVersion, Env: env, GOOS: targetOS, GOARCH: targetArch, Image: c.sandbox.Image()}, nil
	}

	binary, err := exec.LookPath(c.goBinary)
	if err != nil {
		return capbuilder.Toolchain{}, fmt.Errorf("resolve Go toolchain: %w", err)
	}
	binary, err = filepath.Abs(binary)
	if err != nil {
		return capbuilder.Toolchain{}, err
	}
	binary, err = filepath.EvalSymlinks(binary)
	if err != nil {
		return capbuilder.Toolchain{}, err
	}
	digest, err := artifact.FileDigest(ctx, binary)
	if err != nil {
		return capbuilder.Toolchain{}, err
	}
	tc := capbuilder.Toolchain{IntegerBits: goIntegerBits(targetArch), CGOEnabled: false, Recipe: "go-build-v1", Flags: buildFlags(), GOOS: targetOS, GOARCH: targetArch, Binary: binary, BinarySHA256: digest, Env: buildEnvironment()}
	if targetOS != runtime.GOOS || targetArch != runtime.GOARCH {
		for i, v := range tc.Env {
			if strings.HasPrefix(v, "GOOS=") {
				tc.Env[i] = "GOOS=" + targetOS
			}
			if strings.HasPrefix(v, "GOARCH=") {
				tc.Env[i] = "GOARCH=" + targetArch
			}
		}
	}
	cmd := exec.CommandContext(ctx, binary, "version")
	cmd.Env = tc.Env
	cmd.WaitDelay = 100 * time.Millisecond
	var output diagnosticBuffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return capbuilder.Toolchain{}, fmt.Errorf("probe Go toolchain: %w", ctx.Err())
		}
		return capbuilder.Toolchain{}, fmt.Errorf("probe Go toolchain: %w: %s", err, strings.TrimSpace(output.String()))
	}
	want := "go version " + c.goVersion + " " + runtime.GOOS + "/" + runtime.GOARCH
	actual := strings.TrimSpace(output.String())
	tc.Version = c.goVersion
	if actual != want {
		return capbuilder.Toolchain{}, fmt.Errorf("Go toolchain mismatch: want %q, got %q", want, actual)
	}
	if err := ctx.Err(); err != nil {
		return capbuilder.Toolchain{}, err
	}
	if targetOS == "wasip1" && targetArch == "wasm" {
		if err := resolveWASI(ctx, &tc); err != nil {
			return capbuilder.Toolchain{}, err
		}
	}
	return tc, nil
}

func (c *Backend) Build(ctx context.Context, tc capbuilder.Toolchain, p capbuilder.Plan) (string, error) {
	var output diagnosticBuffer
	if c.sandbox != nil {
		if err := os.Chmod(p.Directory, 0755); err != nil {
			return "", err
		}
		if err := os.Chmod(filepath.Dir(p.Output), 0777); err != nil {
			return "", err
		}
		out, err := c.sandbox.Run(ctx, "/usr/local/go/bin/go", tc.Env, []sandbox.Mount{{Source: p.Directory, Target: "/src", ReadOnly: true}, {Source: filepath.Dir(p.Output), Target: "/out"}}, append(append([]string{"-C", "/src", "build"}, tc.Flags...), "-o", "/out/"+filepath.Base(p.Output), ".")...)
		return out, err
	}
	cmd := exec.CommandContext(ctx, tc.Binary, append(append([]string{"build"}, tc.Flags...), "-o", p.Output, ".")...)
	cmd.WaitDelay = 100 * time.Millisecond
	cmd.Dir = p.Directory
	cmd.Env = tc.Env
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	return output.String(), err
}

func buildFlags() []string {
	return []string{"-mod=readonly", "-pgo=off", "-trimpath", "-buildvcs=false", "-ldflags=-buildid="}
}

func goIntegerBits(arch string) int {
	switch arch {
	case "386", "arm", "mips", "mipsle":
		return 32
	default:
		return 64
	}
}
