package builder

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	capbuilder "github.com/lengzhao/vm/cap/builder"
	"github.com/lengzhao/vm/plugins/artifact"
)

// SHA256 of go, asm, compile and link concatenated in that order.
// A release identifies the complete approved set, never the local launcher.
const darwinARM = "8bd9845dc10984c0bc70704f6efe968bbb904c516bddf7a748c12bf22c21bbd5"
const linuxARM = "116678556efe148e1575af065f761fd054c47e31eb95fb451e00b1032750a928"

func resolveWASI(ctx context.Context, tc *capbuilder.Toolchain) error {
	cmd := exec.CommandContext(ctx, tc.Binary, "env", "GOROOT")
	cmd.Env = tc.Env
	cmd.WaitDelay = 100 * time.Millisecond
	var output diagnosticBuffer
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("resolve Go root: %w", err)
	}
	root := strings.TrimSpace(output.String())
	if !filepath.IsAbs(root) {
		return fmt.Errorf("invalid Go root")
	}
	tc.Binary = filepath.Join(root, "bin", "go")
	dir := filepath.Join(root, "pkg", "tool", runtime.GOOS+"_"+runtime.GOARCH)
	h := sha256.New()
	for _, path := range []string{tc.Binary, filepath.Join(dir, "asm"), filepath.Join(dir, "compile"), filepath.Join(dir, "link")} {
		if err := ctx.Err(); err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return err
		}
	}
	tc.Recipe = "go-wasi-offline-v2"
	tc.BinarySHA256 = fmt.Sprintf("%x", h.Sum(nil))
	// Other installations retain distinct identities for development builds.
	if tc.Version == "go1.27.3" && runtime.GOARCH == "arm64" && (runtime.GOOS == "darwin" || runtime.GOOS == "linux") {
		want := darwinARM
		if runtime.GOOS == "linux" {
			want = linuxARM
		}
		if tc.BinarySHA256 != want {
			return fmt.Errorf("unrecognized Go WASI toolchain")
		}
		tc.BinarySHA256 = artifact.Digest([]byte("vm/go1.27.3/v1\x00" + darwinARM + linuxARM))
	}
	tc.Env = append(tc.Env, "GOROOT="+root)
	return nil
}
