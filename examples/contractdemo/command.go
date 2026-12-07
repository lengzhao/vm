package contractdemo

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
)

// Command is the common example host. It accepts backend and scenario switches
// so changing an execution backend does not require copying contract code.
func Command(ctx context.Context, args []string, output io.Writer, defaults Options) error {
	flags := flag.NewFlagSet("contracts", flag.ContinueOnError)
	flags.SetOutput(output)
	scenario := flags.String("scenario", defaults.Scenario, "abi|counter|ledger|ownership|crosscall|rollback|all")
	backend := flags.String("backend", defaults.Backend, "process|wasi")
	directory := flags.String("directory", "", "artifact directory (default: temporary, removed after run)")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	scenarios := []string{*scenario}
	if *scenario == "all" {
		scenarios = []string{"abi", "counter", "ledger", "ownership", "crosscall", "rollback"}
	}
	for _, name := range scenarios {
		report, err := Run(ctx, Options{Scenario: name, Backend: *backend, Directory: *directory})
		if err != nil {
			return err
		}
		if err := json.NewEncoder(output).Encode(report); err != nil {
			return err
		}
	}
	return nil
}
