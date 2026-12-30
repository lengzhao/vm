package assembly_test

import (
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	binary "github.com/lengzhao/binary"
	capapp "github.com/lengzhao/vm/cap/app"

	"github.com/lengzhao/pluginkit"
	"github.com/lengzhao/pluginkit/build"

	"github.com/lengzhao/vm/assembly"

	capbatch "github.com/lengzhao/vm/cap/batch"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	capexecution "github.com/lengzhao/vm/cap/execution"
	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	capstate "github.com/lengzhao/vm/cap/state"
	"github.com/lengzhao/vm/plugins/state"
)

func parallelConfig(t *testing.T, workers int) assembly.Config {
	cfg := assembly.DefaultConfig(assembly.Options{ContractStorageDir: t.TempDir(), EnableSecurityChecks: true, RequireDeterminism: true, EnableGasMetering: true, MaxGasLimit: 1000000})
	cfg.Plugins["state"] = map[string]any{"use": "state/mvcc"}
	cfg.Plugins["batch"] = map[string]any{"use": "batch/ordered", "config": map[string]any{"workers": workers}, "deps": map[string]any{"state": "state", "executor": "kernel"}}
	cfg.Root = ""
	cfg.Roots = []string{"vm", "batch"}
	return cfg
}

const batchContract = `package contract

import (
	"errors"
	"github.com/lengzhao/vm/contractapi"
	"strconv"
)

func Inc() (int64, error) {
	o := contractapi.DefaultObject()
	v, _, err := o.Get("n")
	if err != nil {
		return 0, err
	}
	n, _ := strconv.ParseInt(string(v), 10, 64)
	n++
	if err = o.Set("n", []byte(strconv.FormatInt(n, 10))); err != nil {
		return 0, err
	}
	contractapi.Log("inc", "n", n)
	return n, nil
}
func Read() string { v, _, _ := contractapi.DefaultObject().Get("n"); return string(v) }
func Need() (int64, error) {
	v, ok, _ := contractapi.DefaultObject().Get("n")
	if !ok {
		return 0, errors.New("missing")
	}
	n, _ := strconv.ParseInt(string(v), 10, 64)
	return n, nil
}
func Fail() error {
	contractapi.DefaultObject().Set("n", []byte("bad"))
	contractapi.Log("bad")
	return errors.New("business")
}
func OOG() int64 {
	contractapi.DefaultObject().Set("n", []byte("oog"))
	for i := 0; i < 100; i++ {
	}
	return 1
}
func Child(a string) error     { _, err := contractapi.Call(a, "Inc"); return err }
func ChildFail(a string) error { contractapi.Call(a, "Inc"); return errors.New("parent failed") }
func Clear() error             { return contractapi.DefaultObject().Delete("n") }
`

type normalizedItem struct {
	Result *capexecution.ExecuteResult
	Code   capprotocol.ErrorCode
}

func normalize(t *testing.T, items []capbatch.BatchItemResult) []normalizedItem {
	t.Helper()
	out := make([]normalizedItem, len(items))
	for i, item := range items {
		out[i].Result = item.Result
		if item.Err != nil {
			var ee *capprotocol.ExecutionError
			if !errors.As(item.Err, &ee) {
				t.Fatal(item.Err)
			}
			out[i].Code = ee.Code
		}
	}
	return out
}
func TestParallelMatchesRealSerialExecution(t *testing.T) {
	var baseline []normalizedItem
	var expectedState []string
	for _, workers := range []int{0, 1, 2, 4} {
		t.Run(strconv.Itoa(workers), func(t *testing.T) {
			ctx := context.Background()
			rt, err := openGraph[capbatch.BatchExecutor](ctx, parallelConfig(t, max(workers, 1)))
			if err != nil {
				t.Fatal(err)
			}
			defer rt.Stop(ctx)
			c, err := rt.VM.Compile(ctx, batchContract)
			if err != nil {
				t.Fatal(err)
			}
			deploy := func(n uint64) string {
				a, e := rt.VM.Deploy(ctx, capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "batch", Sender: "test", Nonce: n}})
				if e != nil {
					t.Fatal(e)
				}
				return a
			}
			a, b := deploy(0), deploy(1)
			requests := []capexecution.ExecutionRequest{{Address: a, Function: "Inc"}, {Address: a, Function: "Need"}, {Address: a, Function: "Fail"}, {Address: a, Function: "Read"}, {Address: a, Function: "Child", Args: []any{b}}, {Address: a, Function: "ChildFail", Args: []any{b}}, {Address: b, Function: "Read"}, {Address: a, Function: "OOG", CallContext: &caphost.CallContext{GasLimit: caphost.Uint64Ptr(40)}}, {Address: a, Function: "Clear"}, {Address: a, Function: "Need"}, {Address: b, Function: "Inc"}, {Address: a, Function: "Read"}}
			requests = append(requests, capexecution.ExecutionRequest{}, capexecution.ExecutionRequest{Address: a}, capexecution.ExecutionRequest{Address: b, Function: "Read"})
			var items []capbatch.BatchItemResult
			if workers == 0 {
				for _, req := range requests {
					r, e := rt.VM.Execute(ctx, req)
					items = append(items, capbatch.BatchItemResult{Result: r, Err: e})
				}
			} else {
				batch := rt.Batch
				if batch == nil {
					t.Fatal("batch capability missing")
				}
				items, err = batch.ExecuteBatch(ctx, requests)
				if err != nil {
					t.Fatal(err)
				}
			}
			got := normalize(t, items)
			var final []string
			for _, addr := range []string{a, b} {
				r, e := rt.VM.Execute(ctx, capexecution.ExecutionRequest{Address: addr, Function: "Read"})
				if e != nil {
					t.Fatal(e)
				}
				final = append(final, string(r.Data))
			}
			if workers == 0 {
				baseline = got
				expectedState = final
				if got[2].Code != capprotocol.CodeContractError || got[7].Code != capprotocol.CodeGasLimitExceeded {
					t.Fatal(got)
				}
			} else if !reflect.DeepEqual(baseline, got) || !reflect.DeepEqual(expectedState, final) {
				t.Fatalf("workers=%d\nserial=%+v\nparallel=%+v\nstate=%v want=%v", workers, baseline, got, final, expectedState)
			}
		})
	}
}
func TestBatchGraphRequiresOnlyNarrowCapabilities(t *testing.T) {
	cfg := parallelConfig(t, 2)
	ctx := context.Background()
	batch, result, err := build.Build[capbatch.BatchExecutor](ctx, cfg.Plugins, "batch")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := build.GetByID[capexecution.TransactionExecutor](result, "kernel"); !ok {
		t.Fatal("missing transaction executor")
	}
	if _, ok := build.GetByID[capstate.SnapshotStore](result, "state"); !ok {
		t.Fatal("missing snapshot store")
	}
	if _, err := batch.ExecuteBatch(ctx, nil); err != nil {
		t.Fatal(err)
	}
	cfg.Plugins["state"] = map[string]any{"use": "state/memory"}
	if _, _, err := build.Build[capbatch.BatchExecutor](ctx, cfg.Plugins, "batch"); err == nil {
		t.Fatal("non-validating backend accepted")
	}
}
func TestParallelPreset(t *testing.T) {
	data, err := os.ReadFile("../presets/parallel.yaml")
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.ReplaceAll(string(data), "./contracts", t.TempDir()))
	rt, err := loadGraph[capbatch.BatchExecutor](context.Background(), strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop(context.Background())
	if rt.Batch == nil {
		t.Fatal("preset lacks batch executor")
	}
}

// These test plugins deliberately omit StateStore.Begin and all Engine methods.
type snapshotOnly struct{ capstate.SnapshotStore }
type transactionOnly struct{}

func (*transactionOnly) ExecuteTransaction(context.Context, capexecution.ExecutionRequest, capstate.ReadWriter) (*capexecution.ExecuteResult, error) {
	return &capexecution.ExecuteResult{Data: []byte{1, 0, 0, 0, 0, 0, 0, 0}, Type: binary.Schema{Kind: "int64"}}, nil
}
func init() {
	pluginkit.Register("test/snapshot-only", func(struct{}) (capstate.SnapshotStore, error) {
		return &snapshotOnly{SnapshotStore: state.NewMVCCStore()}, nil
	})
	pluginkit.Register("test/transaction-only", func(struct{}) (capexecution.TransactionExecutor, error) { return &transactionOnly{}, nil })
}
func TestBatchAcceptsMinimalCustomPlugins(t *testing.T) {
	graph := map[string]any{
		"state":    map[string]any{"use": "test/snapshot-only"},
		"executor": map[string]any{"use": "test/transaction-only"},
		"batch":    map[string]any{"use": "batch/ordered", "deps": map[string]any{"state": "state", "executor": "executor"}},
	}
	b, _, err := build.Build[capbatch.BatchExecutor](context.Background(), graph, "batch")
	if err != nil {
		t.Fatal(err)
	}
	result, err := b.ExecuteBatch(context.Background(), []capexecution.ExecutionRequest{{}})
	if err != nil || len(result) != 1 || string(result[0].Result.Data) !=
		encoded(t, int64(1)) {
		t.Fatal(result, err)
	}
}

type graphServices[B any] struct {
	VM           capapp.App `json:"vm"`
	Batch        B          `json:"batch"`
	Dependencies []any      `json:"dependencies"`
}
type boundGraph[B any] struct {
	graphServices[B]
	*assembly.Lifecycle
}

func openGraph[B any](ctx context.Context, cfg assembly.Config) (boundGraph[B], error) {
	services, life, err := assembly.BuildServices[graphServices[B]](ctx, cfg)
	return boundGraph[B]{services, life}, err
}
func loadGraph[B any](ctx context.Context, r io.Reader) (boundGraph[B], error) {
	services, life, err := assembly.LoadInto[graphServices[B]](ctx, r)
	return boundGraph[B]{services, life}, err
}
