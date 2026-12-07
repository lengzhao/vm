package artifact_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	"github.com/lengzhao/vm/plugins/artifact"
	"github.com/lengzhao/vm/plugins/artifact/artifacttest"
)

// These tests catch accepting changed bytes/metadata or weakening file checks
// when validation and the guest's private byte snapshot share one read.
func TestReadValidatedRejectsChangedArtifact(t *testing.T) {
	for _, change := range []string{"binary", "metadata", "symlink", "permissions", "directory"} {
		t.Run(change, func(t *testing.T) {
			a := artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion})
			switch change {
			case "binary":
				if err := os.WriteFile(a.ExecutablePath, []byte("changed"), 0755); err != nil {
					t.Fatal(err)
				}
			case "metadata":
				a.SourcePolicy = "changed"
			case "symlink":
				link := filepath.Join(t.TempDir(), "link")
				if err := os.Symlink(a.ExecutablePath, link); err != nil {
					t.Fatal(err)
				}
				a.ExecutablePath = link
			case "permissions":
				if err := os.Chmod(a.ExecutablePath, 0644); err != nil {
					t.Fatal(err)
				}
			case "directory":
				a.ExecutablePath = t.TempDir()
			}
			data, err := artifact.ReadValidated(context.Background(), a, 1024)
			expectCode(t, err, capartifact.CodeArtifactIntegrity)
			if data != nil {
				t.Fatal("failed validation returned executable bytes")
			}
		})
	}
}

func TestReadValidatedLimitAndPrivateSnapshot(t *testing.T) {
	a := artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion})
	want := []byte("#!/bin/sh\nexit 0\n")
	data, err := artifact.ReadValidated(context.Background(), a, int64(len(want)))
	if err != nil || !bytes.Equal(data, want) {
		t.Fatalf("exact limit: %q %v", data, err)
	}
	if err := os.WriteFile(a.ExecutablePath, []byte("changed"), 0755); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, want) {
		t.Fatal("private bytes changed with file")
	}
	a = artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion})
	data, err = artifact.ReadValidated(context.Background(), a, int64(len(want)-1))
	if !errors.Is(err, artifact.ErrSizeLimit) || data != nil {
		t.Fatalf("size limit: %q %v", data, err)
	}
}

func TestReadValidatedCanceledBeforeIO(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	data, err := artifact.ReadValidated(ctx, nil, 1024)
	if !errors.Is(err, context.Canceled) || data != nil {
		t.Fatalf("cancellation: %q %v", data, err)
	}
}
