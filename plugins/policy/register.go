// Package policy registers versioned source policies.
package policy

import (
	"github.com/lengzhao/pluginkit"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	cappolicy "github.com/lengzhao/vm/cap/policy"
)

type Config struct {
	IntBits        int  `json:"intBits"`
	EnableSecurity bool `json:"enableSecurity"`
	Deterministic  bool `json:"deterministic"`
}
type Deps struct {
	Reviewer cappolicy.SecurityReviewer `json:"reviewer"`
}

func New(c Config, d Deps) (cappolicy.SourcePolicy, error) {
	return NewSource(Options{EnableSecurity: c.EnableSecurity, Deterministic: c.Deterministic, IntBits: c.IntBits}, d.Reviewer)
}
func init() { pluginkit.Register("policy/go", New) }

type ArtifactConfig struct {
	TargetOS           string   `json:"targetOS"`
	TargetArch         string   `json:"targetArch"`
	RequireDeterminism bool     `json:"requireDeterminism"`
	AcceptedPolicies   []string `json:"acceptedPolicies"`
}
type ArtifactDeps struct {
	Policy cappolicy.SourcePolicy `json:"policy"`
}

func NewArtifact(c ArtifactConfig, d ArtifactDeps) (cappolicy.ArtifactValidator, error) {
	return NewArtifactValidator(ArtifactOptions{TargetOS: c.TargetOS, TargetArch: c.TargetArch,
		RequiredGuarantees: capartifact.PolicyGuarantees{Deterministic: c.RequireDeterminism},
		AcceptedPolicies:   c.AcceptedPolicies,
	}, d.Policy)
}
func init() { pluginkit.Register("policy/artifact", NewArtifact) }
