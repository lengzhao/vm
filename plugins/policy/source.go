package policy

import (
	"fmt"
	"go/parser"
	"go/token"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	cappolicy "github.com/lengzhao/vm/cap/policy"
	"github.com/lengzhao/vm/plugins/security"
)

// Source implements the existing development/deterministic source profiles.
type Source struct {
	Reviewer       cappolicy.SecurityReviewer
	EnableSecurity bool
	Deterministic  bool
}

func (p *Source) ID() string {
	if p.Deterministic {
		return DeterministicPolicyVersion
	}
	return developmentSourcePolicy
}
func (p *Source) Review(source string) error {
	file, err := parser.ParseFile(token.NewFileSet(), "", source, parser.AllErrors|parser.ParseComments)
	if err != nil {
		return err
	}
	if err := security.ReviewRuntimeBoundary(file); err != nil {
		return err
	}
	if p.Deterministic {
		return reviewDeterministic(source, p.Reviewer)
	}
	if p.EnableSecurity {
		return p.Reviewer.Review(source)
	}
	return nil
}

const developmentSourcePolicy = "go-development-v4-host-api"

type Options struct {
	EnableSecurity bool
	Deterministic  bool
}

func NewSource(o Options, reviewer cappolicy.SecurityReviewer) (*Source, error) {
	if reviewer == nil && (o.EnableSecurity || o.Deterministic) {
		return nil, fmt.Errorf("source policy reviewer required")
	}
	return &Source{Reviewer: reviewer, EnableSecurity: o.EnableSecurity, Deterministic: o.Deterministic}, nil
}
func (p *Source) Guarantees() capartifact.PolicyGuarantees {
	return capartifact.PolicyGuarantees{Deterministic: p.Deterministic}
}
