package deployment

import (
	capcontract "github.com/lengzhao/vm/cap/contract"

	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	capdeployment "github.com/lengzhao/vm/cap/deployment"
)

type writer struct {
	address  string
	artifact *capcontract.Contract
}

func (w *writer) Create(ctx context.Context, a string, c *capcontract.Contract) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w.address = a
	w.artifact = c
	return nil
}

type validator struct{ err error }

func (v validator) ValidateArtifact(ctx context.Context, c *capartifact.Artifact) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return v.err
}
func TestDeploymentOnlyNeedsCreator(t *testing.T) {
	p := filepath.Join(t.TempDir(), "artifact")
	if err := os.WriteFile(p, []byte("x"), 0755); err != nil {
		t.Fatal(err)
	}
	w := &writer{}
	d, err := NewDeployer(w, validator{})
	if err != nil {
		t.Fatal(err)
	}
	c := &capartifact.Artifact{ExecutablePath: p, SourceHash: "hash", ManifestSHA256: strings.Repeat("a", 64)}
	address, err := d.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: c, Input: capdeployment.DeploymentInput{ChainID: "chain", Sender: "alice"}})
	if err != nil {
		t.Fatal(err)
	}
	if address == "" || w.address != address || w.artifact == nil {
		t.Fatal("artifact not persisted")
	}
	if c.ExecutablePath != p {
		t.Fatal("deployment mutated compiler output")
	}
}
func TestRejectBeforeWriting(t *testing.T) {
	denied := errors.New("denied")
	w := &writer{}
	d, err := NewDeployer(w, validator{err: denied})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Deploy(context.Background(), capdeployment.DeploymentRequest{Artifact: &capartifact.Artifact{}, Input: capdeployment.DeploymentInput{ChainID: "chain", Sender: "alice"}}); !errors.Is(err, denied) {
		t.Fatal(err)
	}
	if w.artifact != nil {
		t.Fatal("rejected artifact was persisted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := d.Deploy(ctx, capdeployment.DeploymentRequest{Artifact: &capartifact.Artifact{}}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
