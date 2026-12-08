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
	IntBits        int
}

func (p *Source) ID() string {
	if p.Deterministic {
		if p.IntBits == 32 {
			return DeterministicPolicyVersion + "-int32"
		}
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

const developmentSourcePolicy = "go-development-v5-binary-codec"

type Options struct {
	EnableSecurity bool
	Deterministic  bool
	IntBits        int
}

func NewSource(o Options, reviewer cappolicy.SecurityReviewer) (*Source, error) {
	if o.IntBits != 0 && o.IntBits != 32 && o.IntBits != 64 {
		return nil, fmt.Errorf("intBits must be 32 or 64")
	}
	if reviewer == nil && (o.EnableSecurity || o.Deterministic) {
		return nil, fmt.Errorf("source policy reviewer required")
	}
	return &Source{Reviewer: reviewer, EnableSecurity: o.EnableSecurity, Deterministic: o.Deterministic, IntBits: o.IntBits}, nil
}
func (p *Source) Guarantees() capartifact.PolicyGuarantees {
	return capartifact.PolicyGuarantees{Deterministic: p.Deterministic}
}

func (p *Source) IntegerBits() int {
	if !p.Deterministic {
		return 0
	}
	if p.IntBits == 32 {
		return 32
	}
	return 64
}
