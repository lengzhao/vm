package compiler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lengzhao/vm/abi"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capbuilder "github.com/lengzhao/vm/cap/builder"
	capcompiler "github.com/lengzhao/vm/cap/compiler"
	capgas "github.com/lengzhao/vm/cap/gas"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	"github.com/lengzhao/vm/plugins/artifact"
)

// Compiler 编译器模块实现
type Compiler struct {
	target             capbuilder.Target
	builder            capbuilder.Builder
	frontend           capcompiler.Frontend
	requireDeterminism bool
	outputDir          string
	buildTimeout       time.Duration
	maxSourceBytes     int
}

type Options struct {
	WASI               bool
	Target             capbuilder.Target
	OutputDir          string
	BuildTimeout       time.Duration
	MaxSourceBytes     int
	RequireDeterminism bool
}
type Dependencies struct {
	Frontend capcompiler.Frontend
	Builder  capbuilder.Builder
}

// NewCompiler constructs a compiler exclusively from explicit dependencies.
func NewCompiler(c Options, d Dependencies) (*Compiler, error) {
	if d.Frontend == nil {
		return nil, fmt.Errorf("frontend dependency required")
	}
	if d.Builder == nil {
		return nil, fmt.Errorf("builder dependency required")
	}

	if c.MaxSourceBytes < 0 {
		return nil, fmt.Errorf("maxSourceBytes must be nonnegative")
	}
	if c.MaxSourceBytes == 0 {
		c.MaxSourceBytes = 1 << 20
	}
	if c.OutputDir == "" {
		c.OutputDir = filepath.Join(os.TempDir(), "lengzhao-vm-build")
	}
	if c.BuildTimeout <= 0 {
		c.BuildTimeout = 30 * time.Second
	}

	target := c.Target
	if c.WASI {
		if (target.OS != "" && target.OS != "wasip1") || (target.Arch != "" && target.Arch != "wasm") {
			return nil, fmt.Errorf("WASI compiler target mismatch")
		}
		target = capbuilder.Target{OS: "wasip1", Arch: "wasm"}
	}
	if target.OS == "" {
		target.OS = runtime.GOOS
	}
	if target.Arch == "" {
		target.Arch = runtime.GOARCH
	}
	return &Compiler{target: target, builder: d.Builder, frontend: d.Frontend, requireDeterminism: c.RequireDeterminism, outputDir: c.OutputDir, buildTimeout: c.BuildTimeout, maxSourceBytes: c.MaxSourceBytes}, nil
}

// Compile 编译源代码
func (c *Compiler) Compile(ctx context.Context, sourceCode string) (*capartifact.Artifact, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.buildTimeout)
	defer cancel()
	if len(sourceCode) > c.maxSourceBytes {
		return nil, fmt.Errorf("source exceeds %d byte limit", c.maxSourceBytes)
	}
	if strings.TrimSpace(sourceCode) == "" {
		return nil, fmt.Errorf("source code cannot be empty")
	}

	prepared, err := c.frontend.Prepare(ctx, sourceCode)
	if err != nil {
		return nil, err
	}
	if prepared.PolicyID == "" {
		return nil, fmt.Errorf("source policy ID required")
	}
	if c.requireDeterminism && !prepared.Guarantees.Deterministic {
		return nil, fmt.Errorf("deterministic compiler requires deterministic source policy")
	}
	contractABI, gasProfile, gasInjectedCode, entryCode := prepared.ABI, prepared.GasProfile, prepared.Source, prepared.Entry
	outputDir, err := filepath.Abs(c.outputDir)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	buildCtx, cancelBuild := context.WithTimeout(ctx, c.buildTimeout)
	defer cancelBuild()
	tc, err := c.builder.Probe(buildCtx, c.target)
	if err != nil {
		return nil, err
	}
	if tc.GOOS != c.target.OS || tc.GOARCH != c.target.Arch {
		return nil, fmt.Errorf("builder target mismatch: requested %s/%s, got %s/%s", c.target.OS, c.target.Arch, tc.GOOS, tc.GOARCH)
	}
	if tc.CGOEnabled {
		return nil, fmt.Errorf("CGO-enabled builder is unsupported by the contract runtime")
	}
	if tc.Recipe == "" {
		return nil, fmt.Errorf("builder recipe identity required")
	}
	build := capartifact.ArtifactBuild{
		CompilerVersion: compilerBuildID,
		Toolchain:       capartifact.ArtifactToolchain{CGOEnabled: tc.CGOEnabled, BuilderID: tc.Recipe, Version: tc.Version, BinarySHA256: tc.BinarySHA256, GOOS: tc.GOOS, GOARCH: tc.GOARCH, ContainerImage: tc.Image, Flags: append([]string(nil), tc.Flags...)},
		RuntimeVersion:  capartifact.ArtifactRuntimeVersion, GasVersion: capartifact.ArtifactGasVersion,
		RuntimeSHA256: artifact.RuntimeDigest(), SourceSHA256: artifact.Digest([]byte(sourceCode)),
		InjectedSHA256: artifact.Digest([]byte(gasInjectedCode)), EntrySHA256: artifact.Digest([]byte(entryCode)),
	}
	identity, err := json.Marshal(struct {
		Build      capartifact.ArtifactBuild
		ABI        *abi.ABI
		Profile    *capgas.GasProfile
		Policy     string
		Guarantees capartifact.PolicyGuarantees
	}{build, contractABI, gasProfile, prepared.PolicyID, prepared.Guarantees})
	if err != nil {
		return nil, err
	}
	hash := generateBuildHash(string(identity))
	record := &capartifact.Artifact{SourcePolicy: prepared.PolicyID, Guarantees: prepared.Guarantees, ProtocolVersion: capprotocol.ProtocolVersion, ABI: contractABI, GasProfile: gasProfile, CompileTime: time.Now(), SourceHash: hash}
	cacheDir := filepath.Join(outputDir, "contract_"+hash)
	if cached, ok, err := loadCachedArtifact(buildCtx, cacheDir, record, build); ok || err != nil {
		return cached, err
	}
	return c.buildExecutable(buildCtx, tc, record, build, gasInjectedCode, entryCode)
}

func (c *Compiler) buildExecutable(parent context.Context, tc capbuilder.Toolchain, record *capartifact.Artifact, build capartifact.ArtifactBuild, contractCode, entryCode string) (*capartifact.Artifact, error) {
	hash := record.SourceHash
	outputDir, err := filepath.Abs(c.outputDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return nil, err
	}

	cacheDir := filepath.Join(outputDir, "contract_"+hash)
	if cached, ok, err := loadCachedArtifact(parent, cacheDir, record, build); ok || err != nil {
		return cached, err
	}

	buildDir, err := os.MkdirTemp(outputDir, ".build_"+hash+"-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(buildDir)
	if err := os.MkdirAll(filepath.Join(buildDir, "contractapi"), 0755); err != nil {
		return nil, err
	}

	normalized, err := ensurePackageMain(contractCode)
	if err != nil {
		return nil, err
	}

	contractPath := filepath.Join(buildDir, "contract.go")
	entryPath := filepath.Join(buildDir, "entry.go")
	apiPath := filepath.Join(buildDir, "contractapi", "contractapi.go")
	apiGasPath := filepath.Join(buildDir, "contractapi", "gas.go")
	apiCallPath := filepath.Join(buildDir, "contractapi", "call.go")
	apiObjectPath := filepath.Join(buildDir, "contractapi", "object.go")
	apiProtocolPath := filepath.Join(buildDir, "contractapi", "protocol.go")
	apiModPath := filepath.Join(buildDir, "contractapi", "go.mod")
	modPath := filepath.Join(buildDir, "go.mod")

	if err := os.WriteFile(contractPath, []byte(normalized), 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(entryPath, []byte(entryCode), 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(apiPath, []byte(embeddedContractAPISource), 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(apiGasPath, []byte(embeddedContractAPIGasSource), 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(apiCallPath, []byte(embeddedContractAPICallSource), 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(apiObjectPath, []byte(embeddedContractAPIObjectSource), 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(apiProtocolPath, []byte(embeddedContractAPIProtocolSource), 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(apiModPath, []byte("module github.com/lengzhao/vm/contractapi\n\ngo 1.22\n"), 0644); err != nil {
		return nil, err
	}

	modContent := fmt.Sprintf(`module contract_%s

go 1.22

require github.com/lengzhao/vm/contractapi v0.0.0

replace github.com/lengzhao/vm/contractapi => ./contractapi
`, hash)
	if err := os.WriteFile(modPath, []byte(modContent), 0644); err != nil {
		return nil, err
	}

	timeout := c.buildTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	publishDir := filepath.Join(buildDir, "publish")
	if err := os.Mkdir(publishDir, 0755); err != nil {
		return nil, err
	}
	executable := filepath.Join(publishDir, "artifact")
	output, buildErr := c.builder.Build(ctx, tc, capbuilder.Plan{Directory: buildDir, Output: executable})
	var stderr diagnosticBuffer
	_, _ = stderr.Write([]byte(output))
	if err := buildErr; err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("contract build: %w", ctx.Err())
		}
		slog.Error("contract build failed", "hash", hash, "stderr", stderr.String())
		return nil, fmt.Errorf("go build failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.Chmod(publishDir, 0755); err != nil {
		return nil, err
	}
	record.ExecutablePath = executable
	if err := artifact.Seal(ctx, record, build); err != nil {
		return nil, err
	}
	manifest, err := json.MarshalIndent(record.Manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(publishDir, "manifest.json"), manifest, 0644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(publishDir, "manifest.sha256"), []byte(record.ManifestSHA256), 0644); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.Rename(publishDir, cacheDir); err != nil {
		// Another compiler may have published the same complete cache entry.
		if cached, ok, loadErr := loadCachedArtifact(ctx, cacheDir, record, build); ok || loadErr != nil {
			return cached, loadErr
		}
		return nil, fmt.Errorf("publish artifact: %w", err)
	}
	record.ExecutablePath = filepath.Join(cacheDir, "artifact")
	return record, nil
}

func loadCachedArtifact(ctx context.Context, dir string, expected *capartifact.Artifact, build capartifact.ArtifactBuild) (*capartifact.Artifact, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !info.IsDir() {
		return nil, false, &capprotocol.ExecutionError{Code: capartifact.CodeArtifactIntegrity, Message: "invalid artifact cache directory; remove cache and recompile"}
	}
	data, err := readCacheRecord(ctx, filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, false, &capprotocol.ExecutionError{Code: capartifact.CodeArtifactIntegrity, Message: "read cached manifest", Cause: err}
	}
	var manifest capartifact.ArtifactManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, false, &capprotocol.ExecutionError{Code: capartifact.CodeArtifactIntegrity, Message: "decode cached manifest", Cause: err}
	}
	record := *expected
	record.ExecutablePath = filepath.Join(dir, "artifact")
	record.Manifest = &manifest
	checksum, err := readCacheRecord(ctx, filepath.Join(dir, "manifest.sha256"))
	if err != nil {
		return nil, false, &capprotocol.ExecutionError{Code: capartifact.CodeArtifactIntegrity, Message: "read cached manifest checksum", Cause: err}
	}
	record.ManifestSHA256 = string(checksum)
	if err := artifact.Validate(ctx, &record); err != nil {
		return nil, false, err
	}
	got, _ := artifact.JSONDigest(manifest.Build)
	want, _ := artifact.JSONDigest(build)
	if got != want {
		return nil, false, &capprotocol.ExecutionError{Code: capartifact.CodeArtifactIntegrity, Message: "cached build manifest mismatch"}
	}
	return &record, true, nil
}

func readCacheRecord(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("cache record must be a regular file")
	}
	data, err := os.ReadFile(path)
	if err == nil {
		err = ctx.Err()
	}
	return data, err
}

func generateBuildHash(sourceCode string) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s", compilerBuildID, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(embeddedContractAPISource))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(embeddedContractAPIGasSource))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(embeddedContractAPIProtocolSource))
	_, _ = h.Write([]byte(embeddedContractAPIObjectSource))
	_, _ = h.Write([]byte(embeddedContractAPICallSource))
	_, _ = h.Write([]byte(sourceCode))
	return hex.EncodeToString(h.Sum(nil))
}

func ensurePackageMain(sourceCode string) (string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", sourceCode, parser.ParseComments)
	if err != nil {
		return "", err
	}
	file.Name = ast.NewIdent("main")
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, file); err != nil {
		return "", err
	}
	return buf.String(), nil
}
