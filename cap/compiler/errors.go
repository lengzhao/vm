package compiler

import (
	"context"
	"errors"
)

// Only explicit source diagnostics can be considered for consensus rejection.
type Code string

const (
	SourceSyntax Code = "SOURCE_SYNTAX"
	SourceType   Code = "SOURCE_TYPE"
	SourcePolicy Code = "SOURCE_POLICY"
	LocalFailure Code = "LOCAL_FAILURE"
)

type SourceError struct {
	Code  Code
	Cause error
}

func (e *SourceError) Error() string { return e.Cause.Error() }
func (e *SourceError) Unwrap() error { return e.Cause }
func Classify(err error) Code {
	if err == nil {
		return ""
	}
	var e *SourceError
	if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) && errors.As(err, &e) {
		switch e.Code {
		case SourceSyntax, SourceType, SourcePolicy:
			return e.Code
		}
	}
	return LocalFailure
}
