package storage

import (
	"context"
	"errors"
	"github.com/lengzhao/vm/cap/artifact"
	"github.com/lengzhao/vm/cap/contract"
	"github.com/lengzhao/vm/cap/deployment"
	"github.com/lengzhao/vm/cap/protocol"
	"github.com/lengzhao/vm/plugins/artifact/artifacttest"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func fixture(t *testing.T, address string) *contract.Contract {
	t.Helper()
	a := artifacttest.Seal(t, &artifact.Artifact{ProtocolVersion: protocol.ProtocolVersion})
	return &contract.Contract{Address: address, Artifact: a, Deployment: &deployment.DeploymentRecord{Version: deployment.DeploymentVersion, ArtifactSHA256: a.ManifestSHA256}}
}
func TestCreateImmutableBinding(t *testing.T) {
	ctx := context.Background()
	s, _ := NewStore(t.TempDir())
	c := fixture(t, "address")
	original := c.ExecutablePath
	if err := s.Create(ctx, c.Address, c); err != nil {
		t.Fatal(err)
	}
	if c.ExecutablePath != original {
		t.Fatal("mutated caller")
	}
	got, err := s.Get(ctx, c.Address)
	if err != nil {
		t.Fatal(err)
	}
	if got.ExecutablePath != filepath.Join(s.storageDir, ".artifacts", c.ManifestSHA256, "artifact") {
		t.Fatal(got.ExecutablePath)
	}
	if err = s.Create(ctx, c.Address, c); err != nil {
		t.Fatal(err)
	}
	other := *c
	record := *c.Deployment
	record.Input.Nonce++
	other.Deployment = &record
	if err = s.Create(ctx, c.Address, &other); err == nil {
		t.Fatal("overwrote address")
	}
	if err = s.Create(ctx, "different", c); err == nil {
		t.Fatal("accepted mismatching envelope")
	}
	if err = os.WriteFile(got.ExecutablePath, []byte("corrupt"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Get(ctx, c.Address); err == nil {
		t.Fatal("accepted corrupt code")
	}
	if _, err = s.PutArtifact(ctx, c.Artifact); err == nil {
		t.Fatal("overwrote corrupt CAS")
	}
}
func TestCanceledStore(t *testing.T) {
	s, _ := NewStore(t.TempDir())
	c := fixture(t, "address")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.Create(ctx, c.Address, c); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, c.Address); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := s.PutArtifact(ctx, c.Artifact); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(s.storageDir)
	if len(entries) != 0 {
		t.Fatal(entries)
	}
}
func TestCrossInstanceCreate(t *testing.T) {
	dir := t.TempDir()
	c := fixture(t, "address")
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := NewStore(dir)
			if err == nil {
				err = s.Create(context.Background(), c.Address, c)
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}
func TestInvalidExistingBindingNeverReplaced(t *testing.T) {
	s, _ := NewStore(t.TempDir())
	c := fixture(t, "address")
	path, _ := s.addressPath(c.Address)
	os.MkdirAll(filepath.Dir(path), 0755)
	os.WriteFile(path, []byte("corrupt"), 0644)
	if err := s.Create(context.Background(), c.Address, c); err == nil {
		t.Fatal("accepted corrupt record")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "corrupt" {
		t.Fatal("overwrote corrupt record")
	}
}

func TestCreateDoesNotRepairExistingDeployment(t *testing.T) {
	for _, damage := range []string{"missing-code", "corrupt-binary"} {
		t.Run(damage, func(t *testing.T) {
			s, _ := NewStore(t.TempDir())
			ctx := context.Background()
			c := fixture(t, "address")
			if err := s.Create(ctx, c.Address, c); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(s.storageDir, ".artifacts", c.ManifestSHA256)
			binary := filepath.Join(dir, "artifact")
			var err error
			if damage == "missing-code" {
				err = os.RemoveAll(dir)
			} else {
				err = os.WriteFile(binary, []byte("corrupt"), 0755)
			}
			if err != nil {
				t.Fatal(err)
			}
			err = s.Create(ctx, c.Address, c)
			var execution *protocol.ExecutionError
			if !errors.As(err, &execution) || execution.Code != deployment.CodeDeploymentConflict {
				t.Fatalf("expected deployment conflict, got %v", err)
			}
			if damage == "missing-code" {
				if _, err = os.Lstat(dir); !os.IsNotExist(err) {
					t.Fatalf("missing code repaired: %v", err)
				}
			} else {
				data, err := os.ReadFile(binary)
				if err != nil || string(data) != "corrupt" {
					t.Fatalf("corrupt binary replaced: %q %v", data, err)
				}
			}
		})
	}
}
