package golang

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"strings"

	"github.com/lengzhao/pluginkit"

	"github.com/lengzhao/vm/abi"
	capcompiler "github.com/lengzhao/vm/cap/compiler"
	capgas "github.com/lengzhao/vm/cap/gas"
	cappolicy "github.com/lengzhao/vm/cap/policy"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
)

type Deps struct {
	Policy   cappolicy.SourcePolicy   `json:"policy"`
	ABI      capcompiler.ABIGenerator `json:"abi"`
	Injector capgas.GasInjector       `json:"injector"`
	Profiler capgas.GasProfileBuilder `json:"profiler"`
}
type Config struct {
	RequireDeterminism bool `json:"requireDeterminism"`
}
type Frontend struct{ deps Deps }

func New(c Config, d Deps) (*Frontend, error) {
	if d.Policy == nil || d.ABI == nil || d.Injector == nil || d.Profiler == nil {
		return nil, fmt.Errorf("frontend dependencies required")
	}
	if d.Policy.ID() == "" {
		return nil, fmt.Errorf("source policy ID required")
	}
	if c.RequireDeterminism && !cappolicy.GuaranteesOf(d.Policy).Deterministic {
		return nil, fmt.Errorf("deterministic compiler requires deterministic source policy")
	}
	return &Frontend{deps: d}, nil
}
func (c *Frontend) Prepare(ctx context.Context, source string) (capcompiler.Prepared, error) {
	var out capcompiler.Prepared
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if err := c.deps.Policy.Review(source); err != nil {
		return out, err
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	abi, err := c.deps.ABI.Generate(source)
	if err != nil {
		var diagnostic *capprotocol.ExecutionError
		if errors.As(err, &diagnostic) && diagnostic.Code == capprotocol.CodeUnsupportedABI && cappolicy.GuaranteesOf(c.deps.Policy).Deterministic {
			err = &capcompiler.SourceError{Code: capcompiler.SourcePolicy, Cause: err}
		}
		return out, fmt.Errorf("failed to generate ABI: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	profile, err := c.deps.Profiler.BuildProfile(source)
	if err != nil {
		return out, fmt.Errorf("failed to build gas profile: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	injected, err := c.deps.Injector.InjectGas(source)
	if err != nil {
		return out, fmt.Errorf("failed to inject gas: %w", err)
	}
	if err := c.ensureNoMain(injected); err != nil {
		return out, err
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	entry, err := c.GenerateEntry(abi)
	if err != nil {
		return out, fmt.Errorf("failed to generate entry: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	bits := 0
	if model, ok := c.deps.Policy.(cappolicy.IntegerModel); ok {
		bits = model.IntegerBits()
	}
	return capcompiler.Prepared{IntegerBits: bits, Source: injected, Entry: entry, PolicyID: c.deps.Policy.ID(), Guarantees: cappolicy.GuaranteesOf(c.deps.Policy), ABI: abi, GasProfile: profile}, nil
}
func init() { pluginkit.Register("frontend/go", New) }
func (c *Frontend) ensureNoMain(sourceCode string) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", sourceCode, parser.ParseComments)
	if err != nil {
		return fmt.Errorf("failed to parse source code: %w", err)
	}

	for _, decl := range file.Decls {
		if funcDecl, ok := decl.(*ast.FuncDecl); ok && funcDecl.Name.Name == "main" {
			return fmt.Errorf("contract source code should not contain main function")
		}
	}
	return nil
}

// GenerateEntry 生成合约入口与 Gas 辅助代码
func (c *Frontend) GenerateEntry(contractABI *abi.ABI) (string, error) {
	if err := abi.ValidateCallable(contractABI); err != nil {
		return "", &capprotocol.ExecutionError{Code: capprotocol.CodeUnsupportedABI, Message: err.Error(), Cause: err}
	}
	var b strings.Builder
	b.WriteString(contractEntryTemplate)

	if contractABI != nil {
		for _, fn := range contractABI.Functions {
			caseCode, err := generateFunctionCase(fn)
			if err != nil {
				return "", err
			}
			b.WriteString(caseCode)
		}
	}

	b.WriteString(`	default:
		__vmFail(__vmProtocol.CodeUnknownFunction, "unknown function: " + req.Function)
	}
}
`)

	formatted, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("invalid generated entry: %w", err)
	}
	return string(formatted), nil
}

func generateFunctionCase(fn abi.Function) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "case %q:\n", fn.Name)
	fmt.Fprintf(&b, "if len(req.Args) != %d { __vmFail(__vmProtocol.CodeInvalidArguments, %q) }\n", len(fn.Inputs), "wrong argument count for "+fn.Name)
	args := make([]string, len(fn.Inputs))
	for i, input := range fn.Inputs {
		parser, _, err := parserForType(input.Type)
		if err != nil {
			return "", err
		}
		args[i] = fmt.Sprintf("__vmArg%d", i)
		fmt.Fprintf(&b, "%s, __vmArgErr%d := %s(req.Args[%d])\n", args[i], i, parser, i)
		fmt.Fprintf(&b, "if __vmArgErr%d != nil { __vmFail(__vmProtocol.CodeInvalidArguments, %q + __vmArgErr%d.Error()) }\n", i, fmt.Sprintf("invalid arg %d (%s): ", i, input.Type), i)
	}
	outputs := make([]string, len(fn.Outputs))
	for i := range outputs {
		outputs[i] = fmt.Sprintf("__vmOut%d", i)
	}
	if len(outputs) > 0 {
		fmt.Fprintf(&b, "%s := ", strings.Join(outputs, ", "))
	}
	fmt.Fprintf(&b, "%s(%s)\n", fn.Name, strings.Join(args, ", "))
	if len(outputs) > 0 && fn.Outputs[len(outputs)-1].Type == "error" {
		last := outputs[len(outputs)-1]
		fmt.Fprintf(&b, "if %s != nil { __vmFail(__vmProtocol.CodeContractError, %s.Error()) }\n", last, last)
		outputs = outputs[:len(outputs)-1]
	}
	if len(outputs) == 0 {
		b.WriteString("__vmResult:=__vmUnit()\n")
	} else {
		fmt.Fprintf(&b, "__vmResult,__vmResultErr:=__vmRuntime.EncodeValue(%s)\n", outputs[0])
		b.WriteString("if __vmResultErr!=nil{__vmFail(__vmProtocol.CodeInvalidResult,__vmResultErr.Error())}\n")
	}
	b.WriteString("__vmWriteResponse(__vmCallResponse{OK:true,Result:&__vmResult})\n")
	return b.String(), nil
}

func parserForType(t string) (string, string, error) {

	return "__vmRuntime.DecodeValue[" + t + "]", t, nil
}

//go:embed entry.go.tmpl
var contractEntryTemplate string
