// Package policy registers versioned source policies.
package policy

import (
	"github.com/lengzhao/pluginkit"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	cappolicy "github.com/lengzhao/vm/cap/policy"
)

type ArtifactConfig struct {
	IntBits            int      `json:"intBits"`
	TargetOS           string   `json:"targetOS"`
	TargetArch         string   `json:"targetArch"`
	RequireDeterminism bool     `json:"requireDeterminism"`
	AcceptedPolicies   []string `json:"acceptedPolicies"`
}

func NewArtifact(c ArtifactConfig) (cappolicy.ArtifactValidator, error) {
	return NewArtifactValidator(ArtifactOptions{IntegerBits: c.IntBits, TargetOS: c.TargetOS, TargetArch: c.TargetArch,
		RequiredGuarantees: capartifact.PolicyGuarantees{Deterministic: c.RequireDeterminism},
		AcceptedPolicies:   c.AcceptedPolicies,
	})
}
func init() { pluginkit.Register("policy/artifact", NewArtifact) }
