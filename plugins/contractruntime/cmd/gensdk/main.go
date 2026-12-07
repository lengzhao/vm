// Command gensdk updates the public SDK from its canonical runtime template.
package main

import (
	"log"
	"os"

	"github.com/lengzhao/vm/plugins/contractruntime"
)

func main() {
	if err := os.WriteFile("api.go", contractruntime.SDKSource(), 0644); err != nil {
		log.Fatal(err)
	}
}
