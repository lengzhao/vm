package deployment

import (
	"context"
	"errors"
	"strings"
	"testing"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
	caphost "github.com/lengzhao/vm/cap/host"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

func TestAddressV1FixedVector(t *testing.T) {
	input := capdeployment.DeploymentInput{ChainID: "chain-A", Sender: "alice", Nonce: 42}
	for i := range input.Salt {
		input.Salt[i] = byte(i)
	}
	got, err := DeriveAddress(input, strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	// Independently computed with Python hashlib/struct (big-endian lengths/nonce).
	const want = "contract_fcef3323949e2c2397b5761bc412e1282e402308fcb0f75b2cb89d38e832aee8"
	if got != want {
		t.Fatalf("address protocol changed: %s", got)
	}
}
func TestAddressBindsEveryInputAndSeparatesFields(t *testing.T) {
	original := capdeployment.DeploymentInput{ChainID: "chain", Sender: "alice"}
	digest := strings.Repeat("ab", 32)
	expected, err := DeriveAddress(original, digest)
	if err != nil {
		t.Fatal(err)
	}
	changes := []func(*capdeployment.DeploymentInput){
		func(v *capdeployment.DeploymentInput) { v.ChainID = "other" }, func(v *capdeployment.DeploymentInput) { v.Sender = "bob" },
		func(v *capdeployment.DeploymentInput) { v.Nonce = 1 }, func(v *capdeployment.DeploymentInput) { v.Salt[0] = 1 },
	}
	for _, change := range changes {
		input := original
		change(&input)
		got, err := DeriveAddress(input, digest)
		if err != nil {
			t.Fatal(err)
		}
		if got == expected {
			t.Fatal("deployment input not bound")
		}
	}
	changed, err := DeriveAddress(original, strings.Repeat("cd", 32))
	if err != nil {
		t.Fatal(err)
	}
	if changed == expected {
		t.Fatal("artifact not bound")
	}
	a, _ := DeriveAddress(capdeployment.DeploymentInput{ChainID: "ab", Sender: "c"}, digest)
	b, _ := DeriveAddress(capdeployment.DeploymentInput{ChainID: "a", Sender: "bc"}, digest)
	if a == b {
		t.Fatal("ambiguous field encoding")
	}
}
func TestInvalidInputsNeverCreateRecords(t *testing.T) {
	creator := &writer{}
	deployer, err := NewDeployer(creator, validator{})
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []capdeployment.DeploymentInput{{}, {ChainID: "chain"}, {Sender: "alice"}, {ChainID: strings.Repeat("x", 257), Sender: "alice"}, {ChainID: "chain", Sender: caphost.Address(string([]byte{255}))}} {
		_, err := deployer.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: &capartifact.Artifact{ManifestSHA256: strings.Repeat("a", 64)}, Input: input})
		var ee *capprotocol.ExecutionError
		if !errors.As(err, &ee) || ee.Code != capprotocol.CodeInvalidRequest {
			t.Fatalf("invalid input accepted: %v", err)
		}
	}
	if creator.artifact != nil {
		t.Fatal("invalid request wrote a record")
	}
	for _, digest := range []string{"", strings.Repeat("a", 16), strings.Repeat("AB", 32), strings.Repeat("z", 64)} {
		if _, err := DeriveAddress(capdeployment.DeploymentInput{ChainID: "chain", Sender: "alice"}, digest); err == nil {
			t.Fatal("invalid manifest digest accepted")
		}
	}
}
