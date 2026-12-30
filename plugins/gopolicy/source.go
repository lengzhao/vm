package gopolicy

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/lengzhao/pluginkit"
	"github.com/lengzhao/vm/gosource"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	cc "github.com/lengzhao/vm/cap/compiler"
	cappolicy "github.com/lengzhao/vm/cap/policy"
	"github.com/lengzhao/vm/cap/protocol"
)

type Source struct{ options Options }

func (p *Source) ID() string { return cappolicy.SourceID(p.options.Deterministic, p.options.IntBits) }
func (p *Source) Review(source *gosource.Source) error {
	file, err := source.Syntax()
	if err != nil {
		return &cc.SourceError{Code: cc.SourceSyntax, Cause: err}
	}
	if err := source.ReviewRuntimeBoundary(); err != nil {
		if err == gosource.ErrGlobalVariable {
			err = &cappolicy.SecurityError{Message: err.Error(), ErrorType: cappolicy.GlobalVarNotAllowed, Keyword: "var"}
			err = &protocol.ExecutionError{Code: protocol.CodeUnsupportedABI, Message: err.Error(), Cause: err}
		}
		return &cc.SourceError{Code: cc.SourcePolicy, Cause: err}
	}
	if p.options.Deterministic {
		if strconv.IntSize != 64 {
			return fmt.Errorf("deterministic review requires 64-bit host")
		}
		if err := reviewSyntax(file); err != nil {
			var violation *cappolicy.SecurityError
			if !errors.As(err, &violation) {
				return err
			}
			return &cc.SourceError{Code: cc.SourcePolicy, Cause: err}
		}
		if err := reviewDeterministic(file); err != nil {
			return &cc.SourceError{Code: cc.SourcePolicy, Cause: err}
		}
		typeErr, localErr := source.CheckTypes(p.IntegerBits())
		if localErr != nil {
			return localErr
		}
		if typeErr != nil {
			return &cc.SourceError{Code: cc.SourceType, Cause: typeErr}
		}
		return nil
	}
	if p.options.EnableSecurity {
		return reviewSyntax(file)
	}
	return nil
}

type Options struct {
	EnableSecurity bool `json:"enableSecurity"`
	Deterministic  bool `json:"deterministic"`
	IntBits        int  `json:"intBits"`
}

func NewSource(o Options) (*Source, error) {
	if o.IntBits != 0 && o.IntBits != 32 && o.IntBits != 64 {
		return nil, fmt.Errorf("intBits must be 32 or 64")
	}
	return &Source{options: o}, nil
}
func init() { pluginkit.Register("policy/go", NewSource) }
func (p *Source) Guarantees() capartifact.PolicyGuarantees {
	return capartifact.PolicyGuarantees{Deterministic: p.options.Deterministic}
}

func (p *Source) IntegerBits() int {
	if !p.options.Deterministic {
		return 0
	}
	if p.options.IntBits == 32 {
		return 32
	}
	return 64
}
