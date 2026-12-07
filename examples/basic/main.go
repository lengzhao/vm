// Command basic runs the abi contract scenario; use -backend to switch runners.
package main

import (
	"context"
	"log"
	"os"

	"github.com/lengzhao/vm/examples/contractdemo"
)

func main() {
	if err := contractdemo.Command(context.Background(), os.Args[1:], os.Stdout, contractdemo.Options{Scenario: "abi", Backend: "process"}); err != nil {
		log.Fatal(err)
	}
}
