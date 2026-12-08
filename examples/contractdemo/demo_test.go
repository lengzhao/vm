package contractdemo

import (
	"context"
	"testing"

	"github.com/lengzhao/vm/cap/objects"
	"github.com/lengzhao/vm/cap/protocol"
)

func TestContractExamples(t *testing.T) {
	for _, backend := range []string{"process", "wasi"} {
		for _, scenario := range []string{"abi", "counter", "ledger", "ownership", "crosscall", "rollback"} {
			t.Run(backend+"/"+scenario, func(t *testing.T) {
				r, err := Run(context.Background(), Options{Scenario: scenario, Backend: backend, Directory: t.TempDir()})
				if err != nil {
					t.Fatal(err)
				}
				want := map[string]map[string]string{
					"abi":       {"add": "5", "details": `{"Out0":"alice","Out1":7,"Out2":true}`},
					"counter":   {"initial": "0", "increment": "3", "stored": "3"},
					"ledger":    {"alice": "75", "bob": "25", "supply": "100"},
					"ownership": {"owner": `"bob"`, "afterDenied": `"hello"`, "value": `"updated"`},
					"crosscall": {"parent": `"parent:committed"`, "parentAfterFailure": `"parent:committed"`, "child": `"committed"`, "afterFailure": `"committed"`},
					"rollback":  {"afterError": `"initial"`, "afterOOG": `"initial"`, "afterDryRun": `"initial"`},
				}[scenario]
				for key, value := range want {
					if r.Values[key] != value {
						t.Errorf("%s=%s, want %s", key, r.Values[key], value)
					}
				}
				switch scenario {
				case "abi":
					if r.Failures["badArguments"] != protocol.CodeInvalidArguments {
						t.Fatal(r.Failures)
					}
				case "counter":
					for _, key := range []string{"negative", "overflow"} {
						if r.Failures[key] != protocol.CodeContractError {
							t.Fatal(r.Failures)
						}
					}
				case "ledger":
					for _, key := range []string{"insufficient", "negative", "overflow", "reinitialize", "unauthorizedMint"} {
						if r.Failures[key] != protocol.CodeContractError {
							t.Fatalf("%s: %v", key, r.Failures)
						}
					}
					if len(r.Events) != 1 || r.Events[0] != "Transfer" {
						t.Fatal(r.Events)
					}
				case "ownership":
					if r.Failures["oldOwner"] != objects.CodeObjectFailure {
						t.Fatal("old owner write accepted")
					}
				case "crosscall":
					if r.Failures["parentFailure"] != protocol.CodeContractError {
						t.Fatal(r.Failures)
					}
					if len(r.Events) != 3 || r.Events[0] != "Before" || r.Events[1] != "Child" || r.Events[2] != "After" {
						t.Fatal(r.Events)
					}
				case "rollback":
					if r.Failures["businessError"] != protocol.CodeContractError || r.Failures["outOfGas"] != protocol.CodeGasLimitExceeded {
						t.Fatal(r.Failures)
					}
					if r.GasConsumed == 0 || r.Estimated == 0 {
						t.Fatal("gas was not measured")
					}
				}
			})
		}
	}
}

func TestRejectUnknownSelection(t *testing.T) {
	for _, o := range []Options{{Scenario: "missing", Backend: "process"}, {Scenario: "abi", Backend: "missing"}} {
		if _, err := Run(context.Background(), o); err == nil {
			t.Fatal("unknown option accepted")
		}
	}
}
