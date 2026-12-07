// Command contracts runs the contract examples using the current public API.
package main

import (
	"context"
	"log"
	"os"

	"github.com/lengzhao/vm/examples/contractdemo"
)

func main() {
	if err := contractdemo.Command(context.Background(), os.Args[1:], os.Stdout, contractdemo.Options{Scenario: "all", Backend: "process"}); err != nil {
		log.Fatal(err)
	}
}
