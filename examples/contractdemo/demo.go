// Package contractdemo runs real Go contracts through the public VM API.
// It is shared only by example hosts; it is not a VM plugin or SDK layer.
package contractdemo

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	binary "github.com/lengzhao/binary"
	contractabi "github.com/lengzhao/vm/examples/contractdemo/contracts/abi"

	"github.com/lengzhao/vm"
	"github.com/lengzhao/vm/assembly"
	"github.com/lengzhao/vm/cap/artifact"
	"github.com/lengzhao/vm/cap/deployment"
	"github.com/lengzhao/vm/cap/execution"
	"github.com/lengzhao/vm/cap/host"
	"github.com/lengzhao/vm/cap/objects"
	"github.com/lengzhao/vm/cap/protocol"
	_ "github.com/lengzhao/vm/plugins/all"
)

//go:embed contracts/*/contract.go
var sources embed.FS

type Options struct {
	Scenario  string
	Backend   string // process (default) or wasi; build environment remains local.
	Directory string // empty creates and removes a temporary artifact directory.
}

type Report struct {
	Scenario    string                        `json:"scenario"`
	Backend     string                        `json:"backend"`
	Values      map[string]string             `json:"values"`
	Failures    map[string]protocol.ErrorCode `json:"expectedFailures,omitempty"`
	Events      []string                      `json:"events,omitempty"`
	GasConsumed uint64                        `json:"gasConsumed,omitempty"`
	Estimated   uint64                        `json:"estimatedGas,omitempty"`
}

type session struct {
	ctx    context.Context
	rt     *vm.Runtime
	report *Report
}

// Run compiles, deploys and exercises one scenario with fresh in-memory state.
// Sender values are trusted demo identities, not authentication or signatures.
func Run(ctx context.Context, o Options) (report *Report, err error) {
	if o.Backend == "" {
		o.Backend = "process"
	}
	if o.Backend != "process" && o.Backend != "wasi" {
		return nil, fmt.Errorf("unknown backend %q", o.Backend)
	}
	switch o.Scenario {
	case "abi", "counter", "ledger", "ownership", "crosscall", "rollback":
	default:
		return nil, fmt.Errorf("unknown scenario %q", o.Scenario)
	}
	source, err := sources.ReadFile("contracts/" + o.Scenario + "/contract.go")
	if err != nil {
		return nil, err
	}
	if o.Directory == "" {
		o.Directory, err = os.MkdirTemp("", "vm-contract-examples-")
		if err != nil {
			return nil, err
		}
		defer func() { err = errors.Join(err, os.RemoveAll(o.Directory)) }()
	}
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: o.Directory, EnableSecurityChecks: true, RequireDeterminism: true, EnableGasMetering: true, MaxGasLimit: 1000000})
	if o.Backend == "wasi" {
		cfg.Plugins["compiler"].(map[string]any)["use"] = "compiler/wasip1"
		cfg.Plugins["runner"] = map[string]any{"use": "runner/wazero"}
		cfg.Plugins["validator"].(map[string]any)["config"].(map[string]any)["targetOS"] = "wasip1"
		cfg.Plugins["validator"].(map[string]any)["config"].(map[string]any)["targetArch"] = "wasm"
	}
	if o.Scenario == "ownership" {
		cfg.Plugins["authorizer"] = map[string]any{"use": "objects/owner"}
		cfg.Plugins["objects"] = map[string]any{"use": "objects/transactional", "deps": map[string]any{"authorizer": "authorizer"}}
		cfg.Plugins["kernel"].(map[string]any)["deps"].(map[string]any)["objects"] = "objects"
	}
	rt, err := vm.Open(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer func() {
		clean, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err = errors.Join(err, rt.Stop(clean))
	}()
	code, err := rt.App().Compile(ctx, string(source))
	if err != nil {
		return nil, err
	}
	report = &Report{Scenario: o.Scenario, Backend: o.Backend, Values: map[string]string{}, Failures: map[string]protocol.ErrorCode{}}
	s := session{ctx: ctx, rt: rt, report: report}
	address, err := s.deploy(code, 0)
	if err != nil {
		return nil, err
	}
	if err = s.run(o.Scenario, address, code); err != nil {
		return nil, fmt.Errorf("%s: %w", o.Scenario, err)
	}
	return report, nil
}

func (s *session) deploy(code *artifact.Artifact, nonce uint64) (string, error) {
	return s.rt.App().Deploy(s.ctx, deployment.DeploymentRequest{Artifact: code, Input: deployment.DeploymentInput{ChainID: "examples", Sender: "alice", Nonce: nonce}})
}
func (s *session) request(address, sender, function string, args ...any) execution.ExecutionRequest {
	identity := host.Address(sender)
	return execution.ExecutionRequest{Address: address, Function: function, Args: args, CallContext: &host.CallContext{Sender: &identity}}
}
func (s *session) call(key, address, sender, function string, args ...any) error {
	result, err := s.rt.App().Execute(s.ctx, s.request(address, sender, function, args...))
	if err != nil {
		return err
	}
	if result == nil {
		return errors.New("missing execution result")
	}
	if key != "" {
		text, e := s.display(function, result.Data)
		if e != nil {
			return e
		}
		s.report.Values[key] = text
	}
	return nil
}
func (s *session) reject(key string, request execution.ExecutionRequest, want protocol.ErrorCode) error {
	result, err := s.rt.App().Execute(s.ctx, request)
	var failure *protocol.ExecutionError
	if !errors.As(err, &failure) || failure.Code != want {
		return fmt.Errorf("%s: expected %s, got %v", key, want, err)
	}
	if result != nil && (len(result.Data) > 0 || len(result.Events) > 0) {
		return fmt.Errorf("%s published a failed result", key)
	}
	s.report.Failures[key] = failure.Code
	if want == protocol.CodeGasLimitExceeded && result != nil {
		s.report.GasConsumed = result.GasConsumed
	}
	return nil
}
func (s *session) events(request execution.ExecutionRequest) error {
	result, err := s.rt.App().Execute(s.ctx, request)
	if err != nil {
		return err
	}
	for _, event := range result.Events {
		s.report.Events = append(s.report.Events, event.Name)
	}
	return nil
}

func (s *session) run(scenario, a string, code *artifact.Artifact) error {
	switch scenario {
	case "abi":
		if err := s.call("add", a, "alice", "Add", int64(2), int64(3)); err != nil {
			return err
		}
		if err := s.call("details", a, "alice", "Details", "alice", int64(7)); err != nil {
			return err
		}
		return s.reject("badArguments", s.request(a, "alice", "Add", "not-a-number", int64(3)), protocol.CodeInvalidArguments)
	case "counter":
		if err := s.call("initial", a, "alice", "Read"); err != nil {
			return err
		}
		if err := s.call("increment", a, "alice", "Increment", int64(3)); err != nil {
			return err
		}
		if err := s.reject("negative", s.request(a, "alice", "Increment", int64(-1)), protocol.CodeContractError); err != nil {
			return err
		}
		if err := s.reject("overflow", s.request(a, "alice", "Increment", int64(9223372036854775807)), protocol.CodeContractError); err != nil {
			return err
		}
		return s.call("stored", a, "alice", "Read")
	case "ledger":
		return s.ledger(a)
	case "ownership":
		if err := s.call("", a, "alice", "Create", "document", "hello"); err != nil {
			return err
		}
		if err := s.call("", a, "alice", "Transfer", "document", "bob"); err != nil {
			return err
		}
		if err := s.reject("oldOwner", s.request(a, "alice", "Put", "document", "unauthorized"), objects.CodeObjectFailure); err != nil {
			return err
		}
		if err := s.call("afterDenied", a, "bob", "Read", "document"); err != nil {
			return err
		}
		if err := s.call("", a, "bob", "Put", "document", "updated"); err != nil {
			return err
		}
		if err := s.call("owner", a, "bob", "Owner", "document"); err != nil {
			return err
		}
		return s.call("value", a, "bob", "Read", "document")
	case "crosscall":
		b, err := s.deploy(code, 1)
		if err != nil {
			return err
		}
		if err = s.events(s.request(a, "alice", "Relay", b, "committed", false)); err != nil {
			return err
		}
		if err = s.call("parent", a, "alice", "Read"); err != nil {
			return err
		}
		if err = s.call("child", b, "alice", "Read"); err != nil {
			return err
		}
		if err = s.reject("parentFailure", s.request(a, "alice", "Relay", b, "discarded", true), protocol.CodeContractError); err != nil {
			return err
		}
		if err = s.call("parentAfterFailure", a, "alice", "Read"); err != nil {
			return err
		}
		return s.call("afterFailure", b, "alice", "Read")
	case "rollback":
		return s.rollback(a)
	}
	return errors.New("unhandled scenario")
}

func (s *session) ledger(a string) error {
	if err := s.call("", a, "alice", "Init", int64(100)); err != nil {
		return err
	}
	if err := s.events(s.request(a, "alice", "Transfer", "bob", int64(25))); err != nil {
		return err
	}
	for _, check := range []struct {
		key, sender, function string
		args                  []any
	}{
		{"insufficient", "alice", "Transfer", []any{"bob", int64(100)}},
		{"negative", "alice", "Transfer", []any{"bob", int64(-1)}},
		{"overflow", "alice", "Mint", []any{"bob", int64(9223372036854775807)}},
		{"unauthorizedMint", "bob", "Mint", []any{"bob", int64(1)}},
		{"reinitialize", "bob", "Init", []any{int64(100)}},
	} {
		if err := s.reject(check.key, s.request(a, check.sender, check.function, check.args...), protocol.CodeContractError); err != nil {
			return err
		}
	}
	if err := s.call("alice", a, "alice", "BalanceOf", "alice"); err != nil {
		return err
	}
	if err := s.call("bob", a, "alice", "BalanceOf", "bob"); err != nil {
		return err
	}
	return s.call("supply", a, "alice", "TotalSupply")
}

func (s *session) rollback(a string) error {
	if err := s.call("", a, "alice", "Write", "initial"); err != nil {
		return err
	}
	if err := s.reject("businessError", s.request(a, "alice", "Fail"), protocol.CodeContractError); err != nil {
		return err
	}
	if err := s.call("afterError", a, "alice", "Read"); err != nil {
		return err
	}
	estimate, err := s.rt.App().EstimateGas(s.ctx, a, "Write", &execution.EstimateOptions{DryRun: true, Args: []any{"dry-run"}})
	if err != nil {
		return err
	}
	s.report.Estimated = estimate.Estimated
	if err = s.call("afterDryRun", a, "alice", "Read"); err != nil {
		return err
	}
	request := s.request(a, "alice", "Burn")
	// Let the write and event happen before exhausting the loop's Gas budget.
	request.CallContext.GasLimit = host.Uint64Ptr(500)
	if err = s.reject("outOfGas", request, protocol.CodeGasLimitExceeded); err != nil {
		return err
	}
	result, err := s.rt.App().Execute(s.ctx, s.request(a, "alice", "Read"))
	if err != nil {
		return err
	}
	text, e := s.display("Read", result.Data)
	if e != nil {
		return e
	}
	s.report.Values["afterOOG"] = text
	return nil
}

// Display is a host presentation concern; contract results remain binary.
func (s *session) display(function string, data []byte) (string, error) {
	var out any
	switch {
	case s.report.Scenario == "abi" && function == "Details":
		out = new(contractabi.DetailsResult)
	case s.report.Scenario == "abi" || s.report.Scenario == "counter" || s.report.Scenario == "ledger":
		out = new(int64)
	default:
		out = new(string)
	}
	if e := binary.NewCodec(nil).Unmarshal(data, out); e != nil {
		return "", e
	}
	b, e := json.Marshal(out)
	return string(b), e
}
