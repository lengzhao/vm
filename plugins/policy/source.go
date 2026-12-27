package policy

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"strconv"

	"github.com/lengzhao/vm/abi"
	capartifact "github.com/lengzhao/vm/cap/artifact"
	cc "github.com/lengzhao/vm/cap/compiler"
	cappolicy "github.com/lengzhao/vm/cap/policy"
	"github.com/lengzhao/vm/cap/protocol"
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
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, "", source, parser.AllErrors|parser.ParseComments)
	if err != nil {
		return &cc.SourceError{Code: cc.SourceSyntax, Cause: err}
	}
	if err := security.ReviewRuntimeBoundary(file); err != nil {
		if violation, ok := err.(*cappolicy.SecurityError); ok && violation.ErrorType == cappolicy.GlobalVarNotAllowed {
			err = &protocol.ExecutionError{Code: protocol.CodeUnsupportedABI, Message: err.Error(), Cause: err}
		}
		return &cc.SourceError{Code: cc.SourcePolicy, Cause: err}
	}
	if p.Deterministic {
		if strconv.IntSize != 64 {
			return fmt.Errorf("deterministic review requires 64-bit host")
		}
		if err := p.Reviewer.Review(source); err != nil {
			var violation *cappolicy.SecurityError
			if !errors.As(err, &violation) {
				return err
			}
			return &cc.SourceError{Code: cc.SourcePolicy, Cause: err}
		}
		if err := reviewDeterministic(file); err != nil {
			return &cc.SourceError{Code: cc.SourcePolicy, Cause: err}
		}
		typeErr, localErr := abi.CheckSourceTypes(fs, file, p.IntegerBits())
		if localErr != nil {
			return localErr
		}
		if typeErr != nil {
			return &cc.SourceError{Code: cc.SourceType, Cause: typeErr}
		}
		return nil
	}
	if p.EnableSecurity {
		return p.Reviewer.Review(source)
	}
	return nil
}

const developmentSourcePolicy = "go-development-v6-stateless"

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
