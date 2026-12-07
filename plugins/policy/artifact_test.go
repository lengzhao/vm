package policy

import (
	"context"
	"testing"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	"github.com/lengzhao/vm/plugins/artifact/artifacttest"
)

type customPolicy struct{}

func (customPolicy) ID() string          { return "custom-v2" }
func (customPolicy) Review(string) error { return nil }
func (customPolicy) Guarantees() capartifact.PolicyGuarantees {
	return capartifact.PolicyGuarantees{Deterministic: true}
}
func TestArtifactGuarantees(t *testing.T) {
	v, err := NewArtifactValidator(ArtifactOptions{}, customPolicy{})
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

type plainPolicy struct{}

func (plainPolicy) ID() string          { return "custom-deterministic-looking-name" }
func (plainPolicy) Review(string) error { return nil }
func TestArtifactOptions(t *testing.T) {
	t.Run("identity is not a guarantee", func(t *testing.T) {
		v, err := NewArtifactValidator(ArtifactOptions{}, plainPolicy{})
		if err != nil {
			t.Fatal(err)
		}
		if err := v.ValidateArtifact(context.Background(), artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion, SourcePolicy: plainPolicy{}.ID()})); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("explicit requirement", func(t *testing.T) {
		v, err := NewArtifactValidator(ArtifactOptions{RequiredGuarantees: capartifact.PolicyGuarantees{Deterministic: true}}, plainPolicy{})
		if err != nil {
			t.Fatal(err)
		}
		if v.ValidateArtifact(context.Background(), artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion, SourcePolicy: plainPolicy{}.ID()})) == nil {
			t.Fatal("missing guarantee accepted")
		}
	})
	t.Run("explicit accepted policies", func(t *testing.T) {
		v, err := NewArtifactValidator(ArtifactOptions{AcceptedPolicies: []string{"custom-v3"}}, customPolicy{})
		if err != nil {
			t.Fatal(err)
		}
		if err := v.ValidateArtifact(context.Background(), artifacttest.Seal(t, &capartifact.Artifact{ProtocolVersion: capprotocol.ProtocolVersion, SourcePolicy: "custom-v3", Guarantees: capartifact.PolicyGuarantees{Deterministic: true}})); err != nil {
			t.Fatal(err)
		}
	})
}
