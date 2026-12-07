package policy

import (
	"context"
	"fmt"
	"runtime"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	cappolicy "github.com/lengzhao/vm/cap/policy"
	"github.com/lengzhao/vm/plugins/artifact"
)

// ArtifactOptions separates accepted policy identities from required guarantees.
type ArtifactOptions struct {
	TargetOS           string
	TargetArch         string
	RequiredGuarantees capartifact.PolicyGuarantees
	AcceptedPolicies   []string
}
type ArtifactValidator struct {
	targetOS, targetArch string
	required             capartifact.PolicyGuarantees
	accepted             map[string]bool
}

func NewArtifactValidator(o ArtifactOptions, source cappolicy.SourcePolicy) (*ArtifactValidator, error) {
	if source == nil || source.ID() == "" {
		return nil, fmt.Errorf("artifact source policy required")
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
	required := o.RequiredGuarantees
	required.Deterministic = required.Deterministic || cappolicy.GuaranteesOf(source).Deterministic
	ids := o.AcceptedPolicies
	if len(ids) == 0 {
		ids = []string{source.ID()}
	}
	accepted := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id == "" {
			return nil, fmt.Errorf("accepted policy ID cannot be empty")
		}
		accepted[id] = true
	}
	return &ArtifactValidator{targetOS: o.TargetOS, targetArch: o.TargetArch, required: required, accepted: accepted}, nil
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
	return artifact.ValidateTargetRules(a, v.targetOS, v.targetArch)
}
