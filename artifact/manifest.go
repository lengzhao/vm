// Package artifact implements content integrity, without deployment or policy decisions.
package artifact

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/lengzhao/vm/cap/abi"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	"github.com/lengzhao/vm/contractruntime"
)

func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func JSONDigest(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return Digest(data), nil
}

var runtimeDigest = sync.OnceValue(func() string {
	digest, err := JSONDigest(contractruntime.SourceFiles())
	if err != nil {
		panic(err)
	}
	return digest
})

func RuntimeDigest() string { return runtimeDigest() }

// FileDigest streams a regular executable, observing cancellation between reads.
func FileDigest(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f, err := openExecutable(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buffer := make([]byte, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.Read(buffer)
		if n > 0 {
			_, _ = h.Write(buffer[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func openExecutable(path string) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return nil, fmt.Errorf("artifact must be a regular executable")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !opened.Mode().IsRegular() || opened.Mode()&0111 == 0 || !os.SameFile(info, opened) {
		f.Close()
		return nil, fmt.Errorf("executable changed while opening")
	}
	return f, nil
}

func metadataDigest(a *capartifact.Artifact) (string, error) {
	return JSONDigest(struct {
		SourceHash      string                       `json:"source_hash"`
		SourcePolicy    string                       `json:"source_policy"`
		Guarantees      capartifact.PolicyGuarantees `json:"guarantees"`
		ProtocolVersion int                          `json:"protocol_version"`
	}{a.SourceHash, a.SourcePolicy, a.Guarantees, a.ProtocolVersion})
}

// Seal is called only by a trusted producer; consumers must never re-seal inputs.
func Seal(ctx context.Context, a *capartifact.Artifact, build capartifact.ArtifactBuild) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if a == nil {
		return integrity("contract required", nil)
	}
	if a.ABI == nil {
		return integrity("ABI required", nil)
	}
	binary, err := FileDigest(ctx, a.ExecutablePath)
	if err != nil {
		return integrity("read executable", err)
	}
	abiDigest, err := JSONDigest(a.ABI)
	if err != nil {
		return err
	}
	profile, err := JSONDigest(a.GasProfile)
	if err != nil {
		return err
	}
	metadata, err := metadataDigest(a)
	if err != nil {
		return err
	}
	a.Manifest = &capartifact.ArtifactManifest{Version: capartifact.ArtifactManifestVersion, Build: build, ProtocolVersion: a.ProtocolVersion, ABIVersion: a.ABI.Version, BinarySHA256: binary, ABISHA256: abiDigest, GasProfileSHA256: profile, MetadataSHA256: metadata}
	a.Manifest.CompilerProfileID, a.Manifest.RuntimeProfileID = ProfileIDs(a)
	a.ManifestSHA256, err = JSONDigest(a.Manifest)
	if err != nil {
		return err
	}
	return Validate(ctx, a)
}

func integrity(message string, cause error) error {
	return &capprotocol.ExecutionError{Code: capartifact.CodeArtifactIntegrity, Message: message, Cause: cause}
}
func unsupported(message string) error {
	return &capprotocol.ExecutionError{Code: capprotocol.CodeUnsupportedVersion, Message: message + "; recompile and deploy"}
}

// Validate checks the representation and content, leaving accepted source
// policies and supported execution semantics to the runtime's validator.
func Validate(ctx context.Context, a *capartifact.Artifact) error {
	if err := validateMetadata(ctx, a); err != nil {
		return err
	}
	binary, err := FileDigest(ctx, a.ExecutablePath)
	if err != nil {
		return integrity("read artifact executable", err)
	}
	if binary != a.Manifest.BinarySHA256 {
		return integrity("artifact binary digest mismatch", nil)
	}
	return ctx.Err()
}

func validateMetadata(ctx context.Context, a *capartifact.Artifact) error {
	if ctx == nil {
		return integrity("artifact context required", nil)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if a == nil {
		return integrity("contract required", nil)
	}
	if a.ProtocolVersion != capprotocol.ProtocolVersion {
		return unsupported("unsupported artifact protocol")
	}
	if err := abi.ValidateCallable(a.ABI); err != nil {
		return &capprotocol.ExecutionError{Code: capprotocol.CodeUnsupportedABI, Message: err.Error(), Cause: err}
	}
	m := a.Manifest
	if m == nil || m.Version != capartifact.ArtifactManifestVersion {
		return unsupported("missing or unsupported artifact manifest")
	}
	if m.ProtocolVersion != a.ProtocolVersion || m.ABIVersion != a.ABI.Version {
		return unsupported("artifact schema version mismatch")
	}
	b := m.Build
	if m.CompilerProfileID != "" || m.RuntimeProfileID != "" || strings.HasPrefix(b.CompilerVersion, "go-compiler-v6-") {
		compilerID, runtimeID := ProfileIDs(a)
		if compilerID != m.CompilerProfileID || runtimeID != m.RuntimeProfileID {
			return integrity("profile ID mismatch", nil)
		}
	}
	if b.Toolchain.BuilderID == "" || b.CompilerVersion == "" || b.Toolchain.Version == "" || b.Toolchain.GOOS == "" || b.Toolchain.GOARCH == "" || b.RuntimeVersion == "" || b.GasVersion == "" {
		return unsupported("incomplete artifact build rules")
	}
	for _, digest := range []string{b.SourceSHA256, b.InjectedSHA256, b.EntrySHA256, b.RuntimeSHA256, b.Toolchain.BinarySHA256, m.BinarySHA256, m.ABISHA256, m.GasProfileSHA256, m.MetadataSHA256, a.ManifestSHA256} {
		decoded, err := hex.DecodeString(digest)
		if err != nil || len(decoded) != sha256.Size || strings.ToLower(digest) != digest {
			return integrity("invalid SHA-256 in manifest", err)
		}
	}
	manifestDigest, err := JSONDigest(m)
	if err != nil {
		return err
	}
	if manifestDigest != a.ManifestSHA256 {
		return integrity("artifact manifest digest mismatch", nil)
	}
	abiDigest, err := JSONDigest(a.ABI)
	if err != nil {
		return err
	}
	profile, err := JSONDigest(a.GasProfile)
	if err != nil {
		return err
	}
	metadata, err := metadataDigest(a)
	if err != nil {
		return err
	}
	if abiDigest != m.ABISHA256 || profile != m.GasProfileSHA256 || metadata != m.MetadataSHA256 {
		return integrity("artifact metadata digest mismatch", nil)
	}
	return ctx.Err()
}

// ValidateNativeRules checks execution semantics for the built-in native runtime.
func ValidateNativeRules(a *capartifact.Artifact) error {
	return ValidateTargetRules(a, runtime.GOOS, runtime.GOARCH)
}

// ValidateTargetRules checks runtime semantics and an explicitly selected backend target.
func ValidateTargetRules(a *capartifact.Artifact, goos, goarch string) error {
	if a == nil || a.Manifest == nil {
		return unsupported("artifact manifest required")
	}
	b := a.Manifest.Build
	if b.RuntimeVersion != capartifact.ArtifactRuntimeVersion || b.GasVersion != capartifact.ArtifactGasVersion || b.RuntimeSHA256 != RuntimeDigest() {
		return unsupported("unsupported runtime or gas rules")
	}
	if b.Toolchain.GOOS != goos || b.Toolchain.GOARCH != goarch || b.Toolchain.CGOEnabled {
		return unsupported("unsupported native artifact target")
	}
	return nil
}
