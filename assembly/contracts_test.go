package assembly_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/lengzhao/pluginkit"

	"github.com/lengzhao/vm/assembly"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	capcompiler "github.com/lengzhao/vm/cap/compiler"
	capcontract "github.com/lengzhao/vm/cap/contract"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	cappolicy "github.com/lengzhao/vm/cap/policy"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	policyplugin "github.com/lengzhao/vm/plugins/policy"
)

type compileOnly struct{}

func (compileOnly) Compile(context.Context, string) (*capartifact.Artifact, error) {
	return nil, rejected
}

type reviewOnly struct{}

func (reviewOnly) Review(string) error { return rejected }

type customDeterministic struct{ cappolicy.SourcePolicy }

func (customDeterministic) ID() string { return "test-strict-v2" }
func (customDeterministic) Guarantees() capartifact.PolicyGuarantees {
	return capartifact.PolicyGuarantees{Deterministic: true}
}

type reviewerDeps struct {
	Reviewer cappolicy.SecurityReviewer `json:"reviewer"`
}

func init() {
	pluginkit.Register("test/compile-only", func(testConfig) (capcompiler.ContractCompiler, error) { return compileOnly{}, nil })
	pluginkit.Register("test/review-only", func(testConfig) (cappolicy.SecurityReviewer, error) { return reviewOnly{}, nil })
	pluginkit.Register("test/custom-deterministic", func(_ testConfig, d reviewerDeps) (cappolicy.SourcePolicy, error) {
		p, err := policyplugin.New(policyplugin.Config{Deterministic: true}, policyplugin.Deps{Reviewer: d.Reviewer})
		return customDeterministic{SourcePolicy: p}, err
	})
	pluginkit.Register("test/memory-store", func(testConfig) (capcontract.ContractStore, error) {
		return &memoryStore{records: map[string]capcontract.Contract{}}, nil
	})
}
func TestCompileOnlyPluginIsSufficient(t *testing.T) {
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})
	cfg.Plugins["compiler"] = map[string]any{"use": "test/compile-only"}
	rt, err := assembly.Build(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(context.Background())
	if _, err := rt.App().Compile(context.Background(), "source"); !errors.Is(err, rejected) {
		t.Fatal(err)
	}
}
func TestReviewerNeedsNoAllowlistMethods(t *testing.T) {
	cfg := assembly.DefaultConfig(assembly.Options{EnableSecurityChecks: true, ContractStorageDir: t.TempDir()})
	cfg.Plugins["security"] = map[string]any{"use": "test/review-only"}
	rt, err := assembly.Build(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(context.Background())
	if _, err := rt.App().GenerateABI(context.Background(), "package main; func F() {}"); !errors.Is(err, rejected) {
		t.Fatal(err)
	}
}
func TestCustomDeterminismAndIndependentStore(t *testing.T) {
	cfg := assembly.DefaultConfig(assembly.Options{RequireDeterminism: true, ContractStorageDir: t.TempDir()})
	cfg.Plugins["policy"] = map[string]any{"use": "test/custom-deterministic", "deps": map[string]any{"reviewer": "security"}}
	// Storage exposes independent read/write/create capabilities, without deployment policy.
	cfg.Plugins["contracts"] = map[string]any{"use": "test/memory-store"}
	rt, err := assembly.Build(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(context.Background())
	c, err := rt.App().Compile(context.Background(), "package main\n\nfunc Answer() int64 { return 7 }\n")
	if err != nil {
		t.Fatal(err)
	}
	path := c.ExecutablePath
	a, err := rt.App().Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test-chain", Sender: "alice"}})
	if err != nil {
		t.Fatal(err)
	}
	if c.ExecutablePath != path {
		t.Fatal("business pipeline mutated compiler output")
	}
	got, err := rt.App().Get(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if got.SourcePolicy != "test-strict-v2" || !got.Guarantees.Deterministic {
		t.Fatalf("lost policy contract: %+v", got)
	}
	out, err := rt.App().Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Answer"})
	if err != nil || string(out.Data) !=
		encoded(t, int64(7)) {
		t.Fatalf("%+v %v", out, err)
	}
}

type memoryStore struct {
	mu      sync.Mutex
	records map[string]capcontract.Contract
}

func (s *memoryStore) Put(ctx context.Context, a string, c *capcontract.Contract) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records[a] = *c
	return nil
}
func (s *memoryStore) Get(ctx context.Context, a string) (*capcontract.Contract, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.records[a]
	if !ok {
		return nil, fmt.Errorf("contract not found: %s", a)
	}
	return &c, nil
}

func (s *memoryStore) Create(ctx context.Context, address string, c *capcontract.Contract) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.records[address]; ok {
		sameDeployment := (existing.Deployment == nil && c.Deployment == nil) || (existing.Deployment != nil && c.Deployment != nil && *existing.Deployment == *c.Deployment)
		if existing.ManifestSHA256 != c.ManifestSHA256 || !sameDeployment {
			return &capprotocol.ExecutionError{Code: capdeployment.CodeDeploymentConflict, Message: "already exists"}
		}
		return nil
	}
	s.records[address] = *c
	return nil
}
