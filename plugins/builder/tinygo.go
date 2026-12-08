package builder

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lengzhao/pluginkit"
	capbuilder "github.com/lengzhao/vm/cap/builder"
	"github.com/lengzhao/vm/plugins/artifact"
)

// TinyGoConfig selects a local TinyGo distribution and its supporting tools.
// Construction does not execute tools; Probe checks the actual build environment.
type TinyGoConfig struct {
	Binary  string `json:"binary"`
	GoRoot  string `json:"goRoot"`
	WasmOpt string `json:"wasmOpt"`
}
type TinyGo struct{ config TinyGoConfig }

func NewTinyGo(c TinyGoConfig) (capbuilder.Builder, error) {
	if c.Binary == "" {
		c.Binary = "tinygo"
	}
	if c.GoRoot == "" {
		c.GoRoot = runtime.GOROOT()
	}
	if c.WasmOpt == "" {
		c.WasmOpt = "wasm-opt"
	}
	return &TinyGo{config: c}, nil
}
func init() { pluginkit.Register("builder/tinygo", NewTinyGo) }

func resolveTool(name string) (string, error) {
	p, e := exec.LookPath(name)
	if e != nil {
		return "", e
	}
	p, e = filepath.Abs(p)
	if e != nil {
		return "", e
	}
	return filepath.EvalSymlinks(p)
}
func toolOutput(ctx context.Context, env []string, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = env
	cmd.WaitDelay = 100 * time.Millisecond
	var out diagnosticBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	e := cmd.Run()
	if ctx.Err() != nil {
		e = ctx.Err()
	}
	if e != nil {
		return "", fmt.Errorf("%s: %w: %s", filepath.Base(bin), e, out.String())
	}
	return strings.TrimSpace(out.String()), nil
}
func (b *TinyGo) Probe(ctx context.Context, target capbuilder.Target) (capbuilder.Toolchain, error) {
	if target.OS != "wasip1" || target.Arch != "wasm" {
		return capbuilder.Toolchain{}, fmt.Errorf("TinyGo builder requires wasip1/wasm target")
	}
	bin, e := resolveTool(b.config.Binary)
	if e != nil {
		return capbuilder.Toolchain{}, e
	}
	goBin, e := resolveTool(filepath.Join(b.config.GoRoot, "bin", "go"))
	if e != nil {
		return capbuilder.Toolchain{}, e
	}
	opt, e := resolveTool(b.config.WasmOpt)
	if e != nil {
		return capbuilder.Toolchain{}, e
	}
	// TinyGo consults PATH for Go and TINYGOROOT for its runtime and target files.
	// Override ambient selections so Probe and Build use the same distribution.
	env := buildEnvironment()
	filtered := env[:0]
	for _, v := range env {
		k, _, _ := strings.Cut(v, "=")
		if k != "PATH" && k != "TINYGOROOT" && k != "WASMOPT" && k != "GOPROXY" && k != "GOSUMDB" {
			filtered = append(filtered, v)
		}
	}
	env = append(filtered, "PATH="+filepath.Dir(goBin)+string(filepath.ListSeparator)+"/usr/bin"+string(filepath.ListSeparator)+"/bin", "GOROOT="+filepath.Dir(filepath.Dir(goBin)), "TINYGOROOT="+filepath.Dir(filepath.Dir(bin)), "WASMOPT="+opt, "GOPROXY=off", "GOSUMDB=off")
	version, e := toolOutput(ctx, env, bin, "version")
	if e != nil {
		return capbuilder.Toolchain{}, e
	}
	if !strings.HasPrefix(version, "tinygo version ") {
		return capbuilder.Toolchain{}, fmt.Errorf("invalid TinyGo version: %s", version)
	}
	gv, e := toolOutput(ctx, env, goBin, "version")
	if e != nil {
		return capbuilder.Toolchain{}, e
	}
	ov, e := toolOutput(ctx, env, opt, "--version")
	if e != nil {
		return capbuilder.Toolchain{}, e
	}
	var identity strings.Builder
	for _, p := range []string{bin, goBin, opt} {
		d, e := artifact.FileDigest(ctx, p)
		if e != nil {
			return capbuilder.Toolchain{}, e
		}
		identity.WriteString(d)
		identity.WriteByte('\n')
	}
	return capbuilder.Toolchain{IntegerBits: 32, GOOS: "wasip1", GOARCH: "wasm", Binary: bin, BinarySHA256: artifact.Digest([]byte(identity.String())), Version: version + "; " + gv + "; " + ov, Recipe: "tinygo-wasi-v1", Flags: []string{"-target=wasi", "-opt=z", "-no-debug"}, Env: env}, nil
}
func (b *TinyGo) Build(ctx context.Context, tc capbuilder.Toolchain, p capbuilder.Plan) (string, error) {
	if tc.Recipe != "tinygo-wasi-v1" || tc.GOOS != "wasip1" || tc.GOARCH != "wasm" || tc.CGOEnabled {
		return "", fmt.Errorf("invalid TinyGo toolchain")
	}
	args := append([]string{"build"}, tc.Flags...)
	args = append(args, "-o", p.Output, ".")
	cmd := exec.CommandContext(ctx, tc.Binary, args...)
	cmd.Dir = p.Directory
	cmd.Env = tc.Env
	cmd.WaitDelay = 100 * time.Millisecond
	var out diagnosticBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	e := cmd.Run()
	if ctx.Err() != nil {
		e = ctx.Err()
	}
	if e == nil {
		e = os.Chmod(p.Output, 0755)
	}
	return out.String(), e
}
