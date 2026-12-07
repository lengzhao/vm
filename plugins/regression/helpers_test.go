package regression

import (
	capdeployment "github.com/lengzhao/vm/cap/deployment"

	"testing"
	"time"

	"github.com/lengzhao/vm/assembly"
	capapp "github.com/lengzhao/vm/cap/app"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capcall "github.com/lengzhao/vm/cap/call"
	capcompiler "github.com/lengzhao/vm/cap/compiler"
	capexecution "github.com/lengzhao/vm/cap/execution"
	capgas "github.com/lengzhao/vm/cap/gas"
	caphost "github.com/lengzhao/vm/cap/host"
	cappolicy "github.com/lengzhao/vm/cap/policy"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	caprunner "github.com/lengzhao/vm/cap/runner"
	abigen "github.com/lengzhao/vm/plugins/abi"
	appimpl "github.com/lengzhao/vm/plugins/app"
	"github.com/lengzhao/vm/plugins/artifact/artifacttest"
	"github.com/lengzhao/vm/plugins/builder"
	"github.com/lengzhao/vm/plugins/callcontext"
	compilerimpl "github.com/lengzhao/vm/plugins/compiler"
	"github.com/lengzhao/vm/plugins/deployment"
	"github.com/lengzhao/vm/plugins/execution"
	"github.com/lengzhao/vm/plugins/executor"
	frontend "github.com/lengzhao/vm/plugins/frontend/golang"
	"github.com/lengzhao/vm/plugins/gas"
	"github.com/lengzhao/vm/plugins/policy"
	"github.com/lengzhao/vm/plugins/query"
	"github.com/lengzhao/vm/plugins/runner/process"
	"github.com/lengzhao/vm/plugins/security"
	"github.com/lengzhao/vm/plugins/state"
	"github.com/lengzhao/vm/plugins/storage"
)

type Artifact = capartifact.Artifact
type ArtifactManifest = capartifact.ArtifactManifest
type ArtifactBuild = capartifact.ArtifactBuild
type ArtifactToolchain = capartifact.ArtifactToolchain
type DeploymentInput = capdeployment.DeploymentInput
type DeploymentRecord = capdeployment.DeploymentRecord
type ExecuteResult = capexecution.ExecuteResult
type EstimateOptions = capexecution.EstimateOptions
type GasEstimate = capexecution.GasEstimate
type ABIGenerator = capcompiler.ABIGenerator
type GasMetering = capgas.GasMetering
type GasLimitExceededError = capgas.GasLimitExceededError
type FunctionGasProfile = capgas.FunctionGasProfile
type GasProfile = capgas.GasProfile
type Address = caphost.Address
type Event = caphost.Event
type Host = caphost.Host
type CallContext = caphost.CallContext
type MemoryHost = caphost.MemoryHost
type ErrorCode = capprotocol.ErrorCode
type ExecutionError = capprotocol.ExecutionError
type CallRequest = caprunner.CallRequest
type CallResult = caprunner.CallResult
type Runner = caprunner.Runner
type SecurityError = cappolicy.SecurityError
type SecurityErrorType = cappolicy.SecurityErrorType

const DeploymentVersion = capdeployment.DeploymentVersion
const CodeDeploymentConflict = capdeployment.CodeDeploymentConflict
const CodeCallFailure = capcall.CodeCallFailure
const CodeCallDepth = capcall.CodeCallDepth
const CodeReentrancy = capcall.CodeReentrancy
const CodeStateFailure = caphost.CodeStateFailure
const CodeStateConflict = caphost.CodeStateConflict
const ProtocolVersion = capprotocol.ProtocolVersion
const CodeArtifactIntegrity = capartifact.CodeArtifactIntegrity
const CodeInvalidRequest = capprotocol.CodeInvalidRequest
const CodeInvalidArguments = capprotocol.CodeInvalidArguments
const CodeUnknownFunction = capprotocol.CodeUnknownFunction
const CodeContractError = capprotocol.CodeContractError
const CodeContractPanic = capprotocol.CodeContractPanic
const CodeGasLimitExceeded = capprotocol.CodeGasLimitExceeded
const CodeUnsupportedVersion = capprotocol.CodeUnsupportedVersion
const CodeInvalidResponse = capprotocol.CodeInvalidResponse
const CodeInvalidResult = capprotocol.CodeInvalidResult
const CodeTimeout = capprotocol.CodeTimeout
const CodeCanceled = capprotocol.CodeCanceled
const CodeOutputLimit = capprotocol.CodeOutputLimit
const CodeProcessFailure = capprotocol.CodeProcessFailure
const CodeUnsupportedABI = capprotocol.CodeUnsupportedABI
const ImportNotAllowed = cappolicy.ImportNotAllowed
const KeywordNotAllowed = cappolicy.KeywordNotAllowed
const GlobalVarNotAllowed = cappolicy.GlobalVarNotAllowed

type ContractCompiler = capcompiler.ContractCompiler
type VMConfig = assembly.Options

var Uint64Ptr = caphost.Uint64Ptr
var AddressPtr = caphost.AddressPtr
var NewSecurityReviewer = security.NewReviewer
var NewABIGenerator = abigen.NewGenerator
var NewGasMetering = gas.NewMeter
var NewProcessRunner = process.New

func ReviewDeterministic(source string) error {
	p, err := policy.NewSource(policy.Options{Deterministic: true}, security.NewReviewer())
	if err != nil {
		return err
	}
	return p.Review(source)
}

var BuildGasProfile = gas.BuildGasProfile
var EstimateFromProfile = gas.EstimateFromProfile
var WithGasLimit = callcontext.WithGasLimit
var WithCallContext = callcontext.WithCallContext
var CallContextFrom = callcontext.CallContextFrom

const DeterministicPolicyVersion = policy.DeterministicPolicyVersion

func testCompiler(dir string, secure bool) capcompiler.ContractCompiler {
	return compilerWithOptions(dir, secure, 30*time.Second)
}
func compilerWithTimeout(dir string, timeout time.Duration) capcompiler.ContractCompiler {
	return compilerWithOptions(dir, true, timeout)
}
func compilerWithOptions(dir string, secure bool, timeout time.Duration) capcompiler.ContractCompiler {
	p, err := policy.NewSource(policy.Options{EnableSecurity: secure}, security.NewReviewer())
	if err != nil {
		panic(err)
	}
	f, err := frontend.New(frontend.Config{}, frontend.Deps{Policy: p, ABI: abigen.NewGenerator(), Injector: &gas.Injector{}, Profiler: &gas.Profiler{}})
	if err != nil {
		panic(err)
	}
	c, err := compilerimpl.NewCompiler(compilerimpl.Options{OutputDir: dir, BuildTimeout: timeout}, compilerimpl.Dependencies{Frontend: f, Builder: builder.NewBackend(builder.Options{})})
	if err != nil {
		panic(err)
	}
	return c
}
func sealedTestArtifact(t testing.TB, c *Artifact) *Artifact {
	return artifacttest.Seal(t, c)
}
func testEngine(t testing.TB, c assembly.Options) capapp.App {
	return testEngineWithRunner(t, c, process.New(c.ExecutionTimeout))
}
func testEngineWithRunner(t testing.TB, c assembly.Options, r caprunner.Runner) capapp.App {
	t.Helper()
	if c.ContractStorageDir == "" {
		c.ContractStorageDir = t.TempDir()
	}
	if c.ExecutionTimeout <= 0 {
		c.ExecutionTimeout = 30 * time.Second
	}
	p, err := policy.NewSource(policy.Options{EnableSecurity: c.EnableSecurityChecks, Deterministic: c.RequireDeterminism}, security.NewReviewer())
	if err != nil {
		t.Fatal(err)
	}
	abi := abigen.NewGenerator()
	profiler := &gas.Profiler{}
	f, err := frontend.New(frontend.Config{RequireDeterminism: c.RequireDeterminism}, frontend.Deps{Policy: p, ABI: abi, Injector: &gas.Injector{}, Profiler: profiler})
	if err != nil {
		t.Fatal(err)
	}
	compiler, err := compilerimpl.NewCompiler(compilerimpl.Options{OutputDir: c.ContractStorageDir, RequireDeterminism: c.RequireDeterminism}, compilerimpl.Dependencies{Frontend: f, Builder: builder.NewBackend(builder.Options{})})
	if err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewStore(c.ContractStorageDir)
	if err != nil {
		t.Fatal(err)
	}
	validator, err := policy.NewArtifactValidator(policy.ArtifactOptions{}, p)
	if err != nil {
		t.Fatal(err)
	}
	deployer, err := deployment.NewDeployer(store, validator)
	if err != nil {
		t.Fatal(err)
	}
	kernel, err := execution.NewKernel(execution.Options{MaxCallDepth: c.MaxCallDepth, MaxGasLimit: c.MaxGasLimit, EnableGasMetering: c.EnableGasMetering, ExecutionTimeout: c.ExecutionTimeout}, execution.Deps{Binding: deployment.Validator{}, Contracts: store, Runner: r, Meters: &gas.Factory{}, Validator: validator})
	if err != nil {
		t.Fatal(err)
	}
	executor, err := executor.New(executor.Config{ExecutionTimeout: c.ExecutionTimeout.String()}, executor.Deps{State: state.NewMemory(), Kernel: kernel})
	if err != nil {
		t.Fatal(err)
	}
	query, err := query.New(struct{}{}, query.Deps{Policy: p, ABI: abi, Contracts: kernel, Validator: validator, Estimator: profiler, Simulator: executor})
	if err != nil {
		t.Fatal(err)
	}
	app, err := appimpl.NewApp(struct{}{}, appimpl.AppDeps{Compiler: compiler, Deployer: deployer, Contracts: kernel, Executor: executor, Kernel: kernel, ABI: query, Estimation: query, Simulation: executor})
	if err != nil {
		t.Fatal(err)
	}
	return app
}
