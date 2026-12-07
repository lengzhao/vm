package storage

import (
	"context"
	"io"
	"testing"

	"github.com/lengzhao/vm/cap/artifact"
	"github.com/lengzhao/vm/cap/protocol"
	"github.com/lengzhao/vm/plugins/artifact/artifacttest"
)

func TestImmutableArtifactIndependentOfDeployment(t *testing.T) {
	ctx := context.Background()
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := artifacttest.Seal(t, &artifact.Artifact{ProtocolVersion: protocol.ProtocolVersion})
	id, err := s.PutArtifact(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.Describe(ctx, id)
	if err != nil || d.ID != id {
		t.Fatal(d, err)
	}
	f, err := s.Open(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(f)
	f.Close()
	if err != nil || len(b) == 0 {
		t.Fatal(err)
	}
	again, err := s.PutArtifact(ctx, c)
	if err != nil || again != id {
		t.Fatal(again, err)
	}
	d.Manifest.Build.Toolchain.Version = "caller mutation"
	check, err := s.Describe(ctx, id)
	if err != nil || check.Manifest.Build.Toolchain.Version == "caller mutation" {
		t.Fatal(check, err)
	}
}

func TestArtifactNamespaceIsSeparate(t *testing.T) {
	ctx := context.Background()
	for _, address := range []string{".artifacts", "deployments", ".ARTIFACTS"} {
		s, _ := NewStore(t.TempDir())
		c := fixture(t, address)
		if err := s.Create(ctx, address, c); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Describe(ctx, c.ManifestSHA256); err != nil {
			t.Fatal(err)
		}
	}
}
func TestCanonicalArtifactIDs(t *testing.T) {
	s, _ := NewStore(t.TempDir())
	for _, id := range []string{"../bad", "ABCD", "", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaA"} {
		if _, err := s.Describe(context.Background(), id); err == nil {
			t.Fatal(id)
		}
	}
}
