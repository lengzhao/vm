package policy

import (
	"context"

	capartifact "github.com/lengzhao/vm/cap/artifact"
)

type PolicyGuarantor interface {
	Guarantees() capartifact.PolicyGuarantees
}

func GuaranteesOf(policy any) capartifact.PolicyGuarantees {
	if p, ok := policy.(PolicyGuarantor); ok {
		return p.Guarantees()
	}
	return capartifact.PolicyGuarantees{}
}

// ArtifactValidator decides which compiled artifacts a runtime may accept.
type ArtifactValidator interface {
	ValidateArtifact(context.Context, *capartifact.Artifact) error
}

// IntegerModel declares the platform integer width assumed by a source policy.
type IntegerModel interface{ IntegerBits() int }

const (
	DevelopmentID   = "go-development-v6-stateless"
	DeterministicID = "go-deterministic-v6-stateless"
)

func SourceID(deterministic bool, bits int) string {
	if !deterministic {
		return DevelopmentID
	}
	if bits == 32 {
		return DeterministicID + "-int32"
	}
	return DeterministicID
}
