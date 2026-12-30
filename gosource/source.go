package gosource

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
)

// Source belongs to one sequential review and ABI extraction. Consumers must
// treat the shared syntax tree as read-only. Instrumentation parses its own copy.
type Source struct {
	reviewed    bool
	boundaryErr error
	text        string
	fs          *token.FileSet
	file        *ast.File
	err         error
	info        *types.Info
	bits        int
}

func NewSource(text string) *Source { return &Source{text: text} }

func (s *Source) Text() string { return s.text }

func (s *Source) Syntax() (*ast.File, error) {
	if s.fs == nil {
		s.fs = token.NewFileSet()
		s.file, s.err = parser.ParseFile(s.fs, "", s.text, parser.AllErrors|parser.ParseComments)
	}
	return s.file, s.err
}
