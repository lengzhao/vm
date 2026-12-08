package policy

import (
	"context"

	capartifact "github.com/lengzhao/vm/cap/artifact"
)

// SourcePolicy is one versioned source-acceptance policy. Its ID identifies
// semantics, rather than encoding an implementation or a security guarantee.
type SourcePolicy interface {
	Review(string) error
	ID() string
}

type PolicyGuarantor interface {
	Guarantees() capartifact.PolicyGuarantees
}

func GuaranteesOf(policy SourcePolicy) capartifact.PolicyGuarantees {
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
