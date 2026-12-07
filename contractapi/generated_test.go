package contractapi_test

import (
	"bytes"
	"os"
	"testing"

	"github.com/lengzhao/vm/plugins/contractruntime"
)

func TestSDKMatchesStandaloneBuild(t *testing.T) {
	data, err := os.ReadFile("api.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, contractruntime.SDKSource()) {
		t.Fatal("SDK drift: run go generate ./contractapi")
	}
}
