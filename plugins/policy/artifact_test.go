package policy

import (
	"context"
	"testing"

	"github.com/lengzhao/vm/artifact/artifacttest"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

func TestArtifactGuarantees(t *testing.T) {
	v, err := NewArtifactValidator(ArtifactOptions{AcceptedPolicies: []string{"custom-v2"}, RequiredGuarantees: capartifact.PolicyGuarantees{Deterministic: true}})
	if err != nil {
		t.Fatal(err)
	}
	a := &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion, SourcePolicy: "custom-v2"}
	if v.ValidateArtifact(context.Background(), a) == nil {
		t.Fatal("missing guarantee accepted")
	}
	a.Guarantees.Deterministic = true
	artifacttest.Seal(t, a)
	if err := v.ValidateArtifact(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	a.SourcePolicy = "other"
	if v.ValidateArtifact(context.Background(), a) == nil {
		t.Fatal("foreign policy accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if v.ValidateArtifact(ctx, a) != context.Canceled {
		t.Fatal("cancellation ignored")
	}
	if v.ValidateArtifact(context.Background(), nil) == nil {
		t.Fatal("nil accepted")
	}
}

func TestArtifactOptions(t *testing.T) {
	t.Run("identity is not a guarantee", func(t *testing.T) {
		v, err := NewArtifactValidator(ArtifactOptions{AcceptedPolicies: []string{"custom-deterministic-looking-name"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := v.ValidateArtifact(context.Background(), artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion, SourcePolicy: "custom-deterministic-looking-name"})); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("explicit requirement", func(t *testing.T) {
		v, err := NewArtifactValidator(ArtifactOptions{RequiredGuarantees: capartifact.PolicyGuarantees{Deterministic: true}, AcceptedPolicies: []string{"custom-deterministic-looking-name"}})
		if err != nil {
			t.Fatal(err)
		}
		if v.ValidateArtifact(context.Background(), artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion, SourcePolicy: "custom-deterministic-looking-name"})) == nil {
			t.Fatal("missing guarantee accepted")
		}
	})
	t.Run("explicit accepted policies", func(t *testing.T) {
		v, err := NewArtifactValidator(ArtifactOptions{AcceptedPolicies: []string{"custom-v3"}})
		if err != nil {
			t.Fatal(err)
		}
		if err := v.ValidateArtifact(context.Background(), artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion, SourcePolicy: "custom-v3", Guarantees: capartifact.PolicyGuarantees{Deterministic: true}})); err != nil {
			t.Fatal(err)
		}
	})
}
