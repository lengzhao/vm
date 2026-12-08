package regression

import (
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"

	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	capcontract "github.com/lengzhao/vm/cap/contract"
	"github.com/lengzhao/vm/plugins/artifact"
	"github.com/lengzhao/vm/plugins/deployment"
	"github.com/lengzhao/vm/plugins/storage"
)

func TestCompileRejectsTamperedCache(t *testing.T) {
	c := testCompiler(t.TempDir(), true)
	source := "package main\n\nfunc F() int64 { return 7 }\n"
	compiled, err := c.Compile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(compiled.ExecutablePath, []byte("tampered"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Compile(context.Background(), source); err == nil {
		t.Fatal("tampered cache accepted")
	}
}

func TestArtifactTamperingRejected(t *testing.T) {
	for _, target := range []string{"binary", "abi", "profile", "metadata", "manifest", "missing manifest", "missing descriptor", "invalid profile", "missing profile", "renamed binary"} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			e := testEngine(t, VMConfig{ContractStorageDir: dir})
			c, err := e.Compile(context.Background(), "package main\n\nfunc F() int64 { return 7 }\n")
			if err != nil {
				t.Fatal(err)
			}
			address, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "regression",
				Sender: "test"}},
			)
			if err != nil {
				t.Fatal(err)
			}
			stored, err := e.Get(context.Background(), address)
			if err != nil {
				t.Fatal(err)
			}
			record := filepath.Join(dir, ".artifacts", c.ManifestSHA256)
			descriptorPath := filepath.Join(record, "code.json")
			switch target {
			case "binary":
				err = os.WriteFile(stored.ExecutablePath, []byte("tampered"), 0755)
			case "renamed binary":
				err = os.Rename(stored.ExecutablePath, filepath.Join(record, "other-executable"))
			case "missing descriptor":
				err = os.Remove(descriptorPath)
			case "invalid profile":
				data, readErr := os.ReadFile(descriptorPath)
				if readErr != nil {
					t.Fatal(readErr)
				}
				var descriptor map[string]any
				if err := json.Unmarshal(data, &descriptor); err != nil {
					t.Fatal(err)
				}
				descriptor["GasProfile"] = "invalid profile shape"
				data, err = json.Marshal(descriptor)
				if err == nil {
					err = os.WriteFile(descriptorPath, data, 0644)
				}
			default:
				data, readErr := os.ReadFile(descriptorPath)
				if readErr != nil {
					t.Fatal(readErr)
				}
				var descriptor Artifact
				if err := json.Unmarshal(data, &descriptor); err != nil {
					t.Fatal(err)
				}
				switch target {
				case "abi":
					descriptor.ABI.PackageName = "changed"
				case "profile":
					descriptor.GasProfile.EntryGas++
				case "metadata":
					descriptor.SourceHash = "tampered"
				case "manifest":
					descriptor.Manifest.Version = 999
				case "missing manifest":
					descriptor.Manifest = nil
				case "missing profile":
					descriptor.GasProfile = nil
				}
				data, err = json.Marshal(descriptor)
				if err == nil {
					err = os.WriteFile(descriptorPath, data, 0644)
				}
			}

			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.Get(context.Background(), address); err == nil {
				t.Fatal("tampered record loaded")
			}
			if _, err := e.Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "F"}); err == nil {
				t.Fatal("tampered record executed")
			}
		})
	}
}

func TestDeployRejectsChangedBinaryAndMetadata(t *testing.T) {
	e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir()})
	for _, target := range []string{"binary", "policy", "gas", "abi"} {
		t.Run(target, func(t *testing.T) {
			c := compileTestContract(t, t.TempDir(), "package main\n\nfunc F() int64 { return 7 }\n")
			switch target {
			case "binary":
				if err := os.WriteFile(c.ExecutablePath, []byte("tampered"), 0755); err != nil {
					t.Fatal(err)
				}
			case "policy":
				c.SourcePolicy = "changed"
			case "gas":
				c.GasProfile.EntryGas++
			case "abi":
				c.ABI.PackageName = "changed"
			}
			if _, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "regression",
				Sender: "test"}},
			); err == nil {
				t.Fatal("changed artifact deployed")
			}
		})
	}
}

func TestManifestRulesAndSourceDigest(t *testing.T) {
	source := "package main\n\nfunc F() int64 { return 7 }\n"
	c := compileTestContract(t, t.TempDir(), source)
	expectedSource := sha256.Sum256([]byte(source))
	if c.Manifest.Build.SourceSHA256 != fmt.Sprintf("%x", expectedSource) {
		t.Fatal("source digest does not describe original source")
	}
	bytes, readErr := os.ReadFile(c.ExecutablePath)
	if readErr != nil {
		t.Fatal(readErr)
	}
	expectedBinary := sha256.Sum256(bytes)
	if c.Manifest.BinarySHA256 != fmt.Sprintf("%x", expectedBinary) {
		t.Fatal("binary digest mismatch")
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(c.ExecutablePath), "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"source_sha256", "binary_sha256", "abi_sha256", "gas_profile_sha256", "toolchain", "runtime_version", "gas_version"} {
		if !strings.Contains(string(data), field) {
			t.Errorf("manifest missing %s", field)
		}
	}
	_, err = NewProcessRunner(0).Run(context.Background(), c, CallRequest{Function: "F"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNativeRulesRejectWellFormedUnsupportedArtifacts(t *testing.T) {
	original := compileTestContract(t, t.TempDir(), "package main\n\nfunc F() int64 { return 7 }\n")
	cases := map[string]func(*capartifact.ArtifactBuild){
		"runtime version": func(b *capartifact.ArtifactBuild) { b.RuntimeVersion = "future-runtime" },
		"gas version":     func(b *capartifact.ArtifactBuild) { b.GasVersion = "future-gas" },
		"runtime digest":  func(b *capartifact.ArtifactBuild) { b.RuntimeSHA256 = artifact.Digest([]byte("foreign runtime")) },
		"os":              func(b *capartifact.ArtifactBuild) { b.Toolchain.GOOS = "unsupported" },
		"arch":            func(b *capartifact.ArtifactBuild) { b.Toolchain.GOARCH = "unsupported" },
		"cgo":             func(b *capartifact.ArtifactBuild) { b.Toolchain.CGOEnabled = true },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			c := *original
			build := c.Manifest.Build
			change(&build)
			if err := artifact.Seal(context.Background(), &c, build); err != nil {
				t.Fatal(err)
			}
			e := testEngine(t, VMConfig{ContractStorageDir: t.TempDir()})
			_, err := e.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: &c, Input: capdeployment.DeploymentInput{ChainID: "regression",
				Sender: "test"}},
			)
			requireCode(t, err, CodeUnsupportedVersion)
			_, err = NewProcessRunner(time.Second).Run(context.Background(), &c, CallRequest{Function: "F"})
			requireCode(t, err, CodeUnsupportedVersion)
		})
	}
}

func TestGetRejectsIncompatibleNativeRules(t *testing.T) {
	dir := t.TempDir()
	e := testEngine(t, VMConfig{ContractStorageDir: dir})
	c := compileTestContract(t, t.TempDir(), "package main\n\nfunc F() int64 { return 7 }\n")
	build := c.Manifest.Build
	build.RuntimeVersion = "future-runtime"
	if err := artifact.Seal(context.Background(), c, build); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	// A generic store persists complete artifacts independently of runtime policy.
	input := capdeployment.DeploymentInput{ChainID: "regression", Sender: "test"}
	address, err := deployment.DeriveAddress(input, c.ManifestSHA256)
	if err != nil {
		t.Fatal(err)
	}
	binding := &capcontract.Contract{Artifact: c, Address: address, Deployment: &capdeployment.DeploymentRecord{Version: capdeployment.DeploymentVersion, Input: input, ArtifactSHA256: c.ManifestSHA256}}
	if err := store.Create(context.Background(), address, binding); err != nil {
		t.Fatal(err)
	}
	_, err = e.Get(context.Background(), address)
	requireCode(t, err, CodeUnsupportedVersion)
}

func TestCompileRejectsIncompleteCache(t *testing.T) {
	for _, target := range []string{"manifest.json", "manifest.sha256", "invalid manifest"} {
		t.Run(target, func(t *testing.T) {
			compiler := testCompiler(t.TempDir(), true)
			source := "package main\n\nfunc F() int64 { return 7 }\n"
			c, err := compiler.Compile(context.Background(), source)
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Dir(c.ExecutablePath)
			if target == "invalid manifest" {
				err = os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("["), 0644)
			} else {
				err = os.Remove(filepath.Join(dir, target))
			}
			if err != nil {
				t.Fatal(err)
			}
			_, err = compiler.Compile(context.Background(), source)
			requireCode(t, err, capartifact.CodeArtifactIntegrity)
		})
	}
}
