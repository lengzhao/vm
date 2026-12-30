package policy

import (
	"context"
	"fmt"
	"runtime"

	"github.com/lengzhao/vm/artifact"
	capartifact "github.com/lengzhao/vm/cap/artifact"
)

// ArtifactOptions separates accepted policy identities from required guarantees.
type ArtifactOptions struct {
	IntegerBits        int
	TargetOS           string
	TargetArch         string
	RequiredGuarantees capartifact.PolicyGuarantees
	AcceptedPolicies   []string
}
type ArtifactValidator struct {
	integerBits          int
	targetOS, targetArch string
	required             capartifact.PolicyGuarantees
	accepted             map[string]bool
}

func NewArtifactValidator(o ArtifactOptions) (*ArtifactValidator, error) {
	if o.IntegerBits != 0 && o.IntegerBits != 32 && o.IntegerBits != 64 {
		return nil, fmt.Errorf("invalid integer width")
	}
	if len(o.AcceptedPolicies) == 0 {
		return nil, fmt.Errorf("accepted policies required")
	}
	if o.TargetOS == "" {
		o.TargetOS = runtime.GOOS
	}
	if o.TargetArch == "" {
		o.TargetArch = runtime.GOARCH
	}
	if !((o.TargetOS == "wasip1" && o.TargetArch == "wasm") || ((o.TargetOS == runtime.GOOS || o.TargetOS == "linux") && o.TargetArch == runtime.GOARCH)) {
		return nil, fmt.Errorf("unsupported artifact target")
	}
	ids := o.AcceptedPolicies
	accepted := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == "" {
			return nil, fmt.Errorf("accepted policy ID cannot be empty")
		}
		accepted[id] = true
	}
	return &ArtifactValidator{integerBits: o.IntegerBits, targetOS: o.TargetOS, targetArch: o.TargetArch, required: o.RequiredGuarantees, accepted: accepted}, nil
}
func (v *ArtifactValidator) ValidateArtifact(ctx context.Context, a *capartifact.Artifact) error {
	if ctx == nil {
		return fmt.Errorf("artifact context required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if a == nil {
		return fmt.Errorf("contract cannot be nil")
	}
	if !v.accepted[a.SourcePolicy] {
		return fmt.Errorf("source policy mismatch: got %q", a.SourcePolicy)
	}
	if v.required.Deterministic && !a.Guarantees.Deterministic {
		return fmt.Errorf("artifact does not declare required deterministic guarantee")
	}
	if err := artifact.Validate(ctx, a); err != nil {
		return err
	}
	if v.integerBits != 0 && a.Manifest.Build.Toolchain.IntegerBits != v.integerBits {
		return fmt.Errorf("artifact integer model mismatch")
	}
	return artifact.ValidateTargetRules(a, v.targetOS, v.targetArch)
}
