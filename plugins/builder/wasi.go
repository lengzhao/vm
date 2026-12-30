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

	"github.com/lengzhao/vm/artifact"
	capbuilder "github.com/lengzhao/vm/cap/builder"
)

// SHA256 of go, asm, compile and link concatenated in that order.
// A release identifies the complete approved set, never the local launcher.
const darwinARM = "8bd9845dc10984c0bc70704f6efe968bbb904c516bddf7a748c12bf22c21bbd5"
const linuxARM = "116678556efe148e1575af065f761fd054c47e31eb95fb451e00b1032750a928"

func resolveWASI(ctx context.Context, tc *capbuilder.Toolchain) error {
	root, err := goRoot(ctx, tc)
	if err != nil {
		return err
	}
	tc.Binary = filepath.Join(root, "bin", "go")
	digest, err := toolDigest(ctx, root)
	if err != nil {
		return err
	}
	tc.BinarySHA256, err = wasiIdentity(tc.Version, runtime.GOOS, runtime.GOARCH, digest)
	if err != nil {
		return err
	}
	tc.Recipe = "go-wasi-offline-v2"
	tc.Env = append(tc.Env, "GOROOT="+root)
	return nil
}

func goRoot(ctx context.Context, tc *capbuilder.Toolchain) (string, error) {
	cmd := exec.CommandContext(ctx, tc.Binary, "env", "GOROOT")
	cmd.Env = tc.Env
	cmd.WaitDelay = 100 * time.Millisecond
	var output diagnosticBuffer
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("resolve Go root: %w", err)
	}
	root := strings.TrimSpace(output.String())
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("invalid Go root")
	}
	return root, nil
}

func toolDigest(ctx context.Context, root string) (string, error) {
	dir := filepath.Join(root, "pkg", "tool", runtime.GOOS+"_"+runtime.GOARCH)
	h := sha256.New()
	for _, path := range []string{filepath.Join(root, "bin", "go"), filepath.Join(dir, "asm"), filepath.Join(dir, "compile"), filepath.Join(dir, "link")} {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(h, f)
		f.Close()
		if err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func wasiIdentity(version, osName, arch, digest string) (string, error) {
	// Other installations retain distinct identities for development builds.
	if version == "go1.27.3" && arch == "arm64" && (osName == "darwin" || osName == "linux") {
		want := darwinARM
		if osName == "linux" {
			want = linuxARM
		}
		if digest != want {
			return "", fmt.Errorf("unrecognized Go WASI toolchain")
		}
		digest = artifact.Digest([]byte("vm/go1.27.3/v1\x00" + darwinARM + linuxARM))
	}
	return digest, nil
}
