package assembly_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/lengzhao/pluginkit"
	"github.com/lengzhao/pluginkit/build"

	binary "github.com/lengzhao/binary"
	"github.com/lengzhao/vm/abi"
	"github.com/lengzhao/vm/assembly"
	capapp "github.com/lengzhao/vm/cap/app"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capcompiler "github.com/lengzhao/vm/cap/compiler"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	capgas "github.com/lengzhao/vm/cap/gas"
	cappolicy "github.com/lengzhao/vm/cap/policy"
	caprunner "github.com/lengzhao/vm/cap/runner"
	abiplugin "github.com/lengzhao/vm/plugins/abi"
	gasplugin "github.com/lengzhao/vm/plugins/gas"
)

var rejected = errors.New("test capability rejected input")

type rejectingABI struct{}

func (*rejectingABI) Generate(string) (*abi.ABI, error) { return nil, rejected }

type rejectingPolicy struct{}

func (*rejectingPolicy) Review(string) error { return rejected }
func (*rejectingPolicy) ID() string          { return "test-policy-v1" }

type rejectingProfiler struct{}

func (*rejectingProfiler) BuildProfile(string) (*capgas.GasProfile, error) { return nil, rejected }
func (*rejectingProfiler) Estimate(*capgas.GasProfile, string, uint64) (uint64, map[string]uint64, error) {
	return 0, nil, rejected
}

type incrementInjector struct{}

func (*incrementInjector) InjectGas(s string) (string, error) {
	p, _ := gasplugin.NewInjector(gasplugin.Config{})
	return p.InjectGas(strings.ReplaceAll(s, "return 1", "return 2"))
}

type trackingMeters struct {
	mu     sync.Mutex
	meters []capgas.GasMetering
}

func (f *trackingMeters) NewMeter() capgas.GasMetering {
	factory, _ := gasplugin.NewMeters(gasplugin.Config{})
	m := factory.NewMeter()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.meters = append(f.meters, m)
	return m
}

type cycleDeps struct {
	Runner caprunner.Runner `json:"runner"`
}

func init() {
	pluginkit.Register("test/abi-reject", func(testConfig) (capcompiler.ABIGenerator, error) { return &rejectingABI{}, nil })
	pluginkit.Register("test/policy-reject", func(testConfig) (cappolicy.SourcePolicy, error) { return &rejectingPolicy{}, nil })
	pluginkit.Register("test/profile-reject", func(testConfig) (capgas.GasProfiler, error) { return &rejectingProfiler{}, nil })
	pluginkit.Register("test/increment", func(testConfig) (capgas.GasInjector, error) { return &incrementInjector{}, nil })
	pluginkit.Register("test/tracking-meters", func(testConfig) (*trackingMeters, error) { return &trackingMeters{}, nil })
	pluginkit.Register("test/cycle", func(_ testConfig, d cycleDeps) (caprunner.Runner, error) { return d.Runner, nil })
}

func TestCompilerUsesInjectedCapabilities(t *testing.T) {
	for _, tt := range []struct{ id, use string }{{"abi", "test/abi-reject"}, {"policy", "test/policy-reject"}, {"profiler", "test/profile-reject"}} {
		t.Run(tt.id, func(t *testing.T) {
			cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})
			cfg.Plugins[tt.id] = map[string]any{"use": tt.use}
			rt, err := assembly.Build(context.Background(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer rt.Stop(context.Background())
			if _, err := rt.App().Compile(context.Background(), "package main\n\nfunc Answer() int64 { return 1 }\n"); !errors.Is(err, rejected) {
				t.Fatalf("injected %s not used: %v", tt.id, err)
			}
			if tt.id != "profiler" {
				if _, err := rt.App().GenerateABI(context.Background(), "package main\n\nfunc Answer() int64 { return 1 }\n"); !errors.Is(err, rejected) {
					t.Fatalf("GenerateABI bypassed %s: %v", tt.id, err)
				}
			}
		})
	}
}

func TestInjectorChangesArtifactAndCache(t *testing.T) {
	source := "package main\n\nfunc Answer() int64 { return 1 }\n"
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})
	original, err := assembly.Build(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer original.Stop(context.Background())
	first, err := original.App().Compile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Plugins["injector"] = map[string]any{"use": "test/increment"}
	modified, err := assembly.Build(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer modified.Stop(context.Background())
	second, err := modified.App().Compile(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	if first.SourceHash == second.SourceHash || first.ExecutablePath == second.ExecutablePath {
		t.Fatal("different instrumentation reused cached artifact")
	}
	address, err := modified.App().Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: second, Input: capdeployment.DeploymentInput{ChainID: "test-chain", Sender: "alice"}})
	if err != nil {
		t.Fatal(err)
	}
	data, err := modified.App().Execute(context.Background(), capexecution.ExecutionRequest{Address: address, Function: "Answer"})
	if err != nil || string(data.Data) !=
		encoded(t, int64(2)) {
		t.Fatalf("%s %v", data.Data, err)
	}
}

func TestInjectedMetersAreIndependent(t *testing.T) {
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir(), EnableGasMetering: true, MaxGasLimit: 10000})
	cfg.Plugins["meters"] = map[string]any{"use": "test/tracking-meters"}
	rt, err := assembly.Build(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(context.Background())
	c, err := rt.App().Compile(context.Background(), "package main\n\nfunc Answer() int64 { return 1 }\n")
	if err != nil {
		t.Fatal(err)
	}
	a, err := rt.App().Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test-chain", Sender: "alice"}})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := rt.App().Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Answer"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	f, ok := build.GetByID[*trackingMeters](rt.Result, "meters")
	if !ok {
		t.Fatal("meter plugin missing")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.meters) != 4 {
		t.Fatalf("expected four independent meters, got %d", len(f.meters))
	}
	seen := map[capgas.GasMetering]bool{}
	for _, m := range f.meters {
		if seen[m] {
			t.Fatal("meter reused")
		}
		seen[m] = true
	}
}

func TestCycleIsRejected(t *testing.T) {
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})
	cfg.Plugins["runner"] = map[string]any{"use": "test/cycle", "deps": map[string]any{"runner": "runner"}}
	if _, err := assembly.Build(context.Background(), cfg); err == nil || !strings.Contains(strings.ToLower(err.Error()), "cycl") {
		t.Fatalf("expected cycle error, got %v", err)
	}
}

type lifecycleABI struct{ events []string }

func (p *lifecycleABI) Generate(s string) (*abi.ABI, error) {
	a, _ := abiplugin.New(abiplugin.Config{})
	return a.Generate(s)
}
func (p *lifecycleABI) Start(context.Context) error {
	p.events = append(p.events, "abi.start")
	return nil
}
func (p *lifecycleABI) Stop(context.Context) error {
	p.events = append(p.events, "abi.stop")
	return nil
}

type lifecycleConfig struct {
	Fail bool `json:"fail"`
}
type lifecycleDeps struct {
	ABI *lifecycleABI `json:"abi"`
}
type lifecycleRunner struct {
	abi  *lifecycleABI
	fail bool
}

func (r *lifecycleRunner) Run(context.Context, *capartifact.Artifact, caprunner.CallRequest) (*caprunner.CallResult, error) {
	return &caprunner.CallResult{Type: binary.Schema{Kind: "unit"}}, nil
}
func (r *lifecycleRunner) Start(context.Context) error {
	r.abi.events = append(r.abi.events, "runner.start")
	if r.fail {
		return rejected
	}
	return nil
}
func (r *lifecycleRunner) Stop(context.Context) error {
	r.abi.events = append(r.abi.events, "runner.stop")
	return nil
}
func init() {
	pluginkit.Register("test/lifecycle-abi", func(testConfig) (*lifecycleABI, error) { return &lifecycleABI{}, nil })
	pluginkit.Register("test/lifecycle-runner", func(c lifecycleConfig, d lifecycleDeps) (caprunner.Runner, error) {
		return &lifecycleRunner{abi: d.ABI, fail: c.Fail}, nil
	})
}
func TestLifecycleDependencyOrderAndIdempotence(t *testing.T) {
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})
	cfg.Plugins["abi"] = map[string]any{"use": "test/lifecycle-abi"}
	cfg.Plugins["runner"] = map[string]any{"use": "test/lifecycle-runner", "deps": map[string]any{"abi": "abi"}}
	rt, err := assembly.Build(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := build.GetByID[*lifecycleABI](rt.Result, "abi")
	if got := strings.Join(p.events, ","); got != "abi.start,runner.start" {
		t.Fatal(got)
	}
	if err := rt.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := rt.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(p.events, ","); got != "abi.start,runner.start,runner.stop,abi.stop" {
		t.Fatal(got)
	}
}

// A failed Start must roll back using a live cleanup context.
func TestFailedStartIsRolledBack(t *testing.T) {
	events := []string{}
	rt := newFailureRuntime(t, &events)
	if rt != nil {
		t.Fatal("failed startup returned runtime")
	}
	if got := strings.Join(events, ","); got != "start,stop" {
		t.Fatal(got)
	}
}

var failureProbeMu sync.Mutex
var failureProbe *[]string

// This constructor only links a test recorder; production plugins acquire resources in Start.
type failureRunner struct{ events *[]string }

func (r *failureRunner) Run(context.Context, *capartifact.Artifact, caprunner.CallRequest) (*caprunner.CallResult, error) {
	return nil, nil
}
func (r *failureRunner) Start(context.Context) error {
	*r.events = append(*r.events, "start")
	return rejected
}
func (r *failureRunner) Stop(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	*r.events = append(*r.events, "stop")
	return nil
}
func init() {
	pluginkit.Register("test/fail-start", func(testConfig) (caprunner.Runner, error) { return &failureRunner{events: failureProbe}, nil })
}
func newFailureRuntime(t *testing.T, events *[]string) *assembly.Runtime {
	t.Helper()
	failureProbeMu.Lock()
	defer failureProbeMu.Unlock()
	failureProbe = events
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})
	cfg.Plugins["runner"] = map[string]any{"use": "test/fail-start"}
	rt, err := assembly.Build(context.Background(), cfg)
	if !errors.Is(err, rejected) {
		t.Fatalf("%v", err)
	}
	return rt
}

type cancelEngine struct {
	capapp.App
	cancel context.CancelFunc
}

func (e *cancelEngine) Start(context.Context) error { e.cancel(); return nil }

var startCancel context.CancelFunc

func init() {
	pluginkit.Register("test/cancel-engine", func(_ testConfig, d struct {
		App capapp.App `json:"app"`
	}) (capapp.App, error) {
		return &cancelEngine{App: d.App, cancel: startCancel}, nil
	})
}
func TestCancellationDuringFinalStartRollsBack(t *testing.T) {
	failureProbeMu.Lock()
	defer failureProbeMu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startCancel = cancel
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})
	cfg.Plugins["cancel"] = map[string]any{"use": "test/cancel-engine", "deps": map[string]any{"app": "vm"}}
	cfg.Root = "cancel"
	rt, err := assembly.Build(ctx, cfg)
	if !errors.Is(err, context.Canceled) {
		if rt != nil {
			rt.Stop(context.Background())
		}
		t.Fatalf("cancellation ignored: %v", err)
	}
}

type lifecycleEngine struct {
	capapp.App
	probe *lifecycleABI
}

func (e *lifecycleEngine) Start(context.Context) error {
	e.probe.events = append(e.probe.events, "engine.start")
	return nil
}
func (e *lifecycleEngine) Stop(context.Context) error {
	e.probe.events = append(e.probe.events, "engine.stop")
	return nil
}
func init() {
	pluginkit.Register("test/lifecycle-engine", func(_ testConfig, d struct {
		App capapp.App    `json:"app"`
		ABI *lifecycleABI `json:"abi"`
	}) (capapp.App, error) {
		return &lifecycleEngine{App: d.App, probe: d.ABI}, nil
	})
}
func TestCustomEngineStopIsCalled(t *testing.T) {
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir()})
	cfg.Plugins["abi"] = map[string]any{"use": "test/lifecycle-abi"}
	cfg.Plugins["custom"] = map[string]any{"use": "test/lifecycle-engine", "deps": map[string]any{"app": "vm", "abi": "abi"}}
	cfg.Root = "custom"
	rt, err := assembly.Build(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	probe, _ := build.GetByID[*lifecycleABI](rt.Result, "abi")
	if err := rt.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(probe.events, ","); got != "abi.start,engine.start,engine.stop,abi.stop" {
		t.Fatal(got)
	}
}

type readyMeters struct {
	trackingMeters
	started bool
}

func (f *readyMeters) Start(context.Context) error { f.started = true; return nil }
func (f *readyMeters) NewMeter() capgas.GasMetering {
	if !f.started {
		return nil
	}
	return f.trackingMeters.NewMeter()
}
func init() {
	pluginkit.Register("test/ready-meters", func(testConfig) (capgas.GasMeterFactory, error) { return &readyMeters{}, nil })
}
func TestMeterFactoryStartsBeforeUse(t *testing.T) {
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir(), EnableGasMetering: true, MaxGasLimit: 10000})
	cfg.Plugins["meters"] = map[string]any{"use": "test/ready-meters"}
	rt, err := assembly.Build(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(context.Background())
	c, err := rt.App().Compile(context.Background(), "package main\n\nfunc Answer() int64 { return 1 }\n")
	if err != nil {
		t.Fatal(err)
	}
	a, err := rt.App().Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "test-chain", Sender: "alice"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.App().Execute(context.Background(), capexecution.ExecutionRequest{Address: a, Function: "Answer"}); err != nil {
		t.Fatal(err)
	}
}
