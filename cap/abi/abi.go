package abi

import (
	"fmt"
	"strings"

	binary "github.com/lengzhao/binary"
)

// Import represents an import statement in the contract
type Import struct {
	Path string `json:"path,omitempty"` // 导入路径
	Name string `json:"name,omitempty"` // 别名（如果有）
}

// ABI represents the Application Binary Interface of a contract
type ABI struct {
	Version     int        `json:"version"`
	PackageName string     `json:"package_name,omitempty"`
	Imports     []Import   `json:"imports,omitempty"`
	Functions   []Function `json:"functions,omitempty"`
	Events      []Event    `json:"events,omitempty"`
}

// Function represents a function in the contract
type Function struct {
	View         bool        `json:"view"`
	Description  string      `json:"description,omitempty"`
	Name         string      `json:"name,omitempty"`
	Inputs       []Parameter `json:"inputs"`
	Outputs      []Parameter `json:"outputs"`
	ReturnsError bool        `json:"returns_error,omitempty"`
}

// Event represents a contract event
type Event struct {
	Name       string      `json:"name,omitempty"`
	Parameters []Parameter `json:"parameters,omitempty"`
}

// Parameter represents a function parameter or event field
type Parameter struct {
	Name   string         `json:"name,omitempty"`
	Type   string         `json:"type,omitempty"`
	Schema *binary.Schema `json:"schema,omitempty"`
}

func (abi *ABI) String() string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Package: %s\n", abi.PackageName))

	sb.WriteString("\nImports:\n")
	for _, imp := range abi.Imports {
		if imp.Name != "" {
			sb.WriteString(fmt.Sprintf("  %s %s\n", imp.Name, imp.Path))
		} else {
			sb.WriteString(fmt.Sprintf("  %s\n", imp.Path))
		}
	}

	sb.WriteString("\nFunctions:\n")
	for _, fn := range abi.Functions {
		sb.WriteString(fmt.Sprintf("  %s(", fn.Name))

		// Write input parameters
		for i, input := range fn.Inputs {
			if i > 0 {
				sb.WriteString(", ")
			}
			if input.Name != "" {
				sb.WriteString(fmt.Sprintf("%s %s", input.Name, input.Type))
			} else {
				sb.WriteString(input.Type)
			}
		}

		sb.WriteString(")")

		// Write output parameters
		if len(fn.Outputs) > 0 {
			sb.WriteString(" ")
			if len(fn.Outputs) == 1 {
				sb.WriteString(fn.Outputs[0].Type)
			} else {
				sb.WriteString("(")
				for i, output := range fn.Outputs {
					if i > 0 {
						sb.WriteString(", ")
					}
					if output.Name != "" {
						sb.WriteString(fmt.Sprintf("%s %s", output.Name, output.Type))
					} else {
						sb.WriteString(output.Type)
					}
				}
				sb.WriteString(")")
			}
		}

		sb.WriteString("\n")
	}

	sb.WriteString("\nEvents:\n")
	for _, event := range abi.Events {
		sb.WriteString(fmt.Sprintf("  %s(", event.Name))
		for i, param := range event.Parameters {
			if i > 0 {
				sb.WriteString(", ")
			}
			if param.Name != "" {
				sb.WriteString(fmt.Sprintf("%s %s", param.Name, param.Type))
			} else {
				sb.WriteString(param.Type)
			}
		}
		sb.WriteString(")\n")
	}

	return sb.String()
}

const SchemaVersion = 3

func IsScalarType(t string) bool {
	switch t {
	case "bool", "string", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "byte", "rune", "float32", "float64":
		return true
	}
	return false
}

// ValidateCallable applies the one shared type contract used by API and compiler.
func ValidateCallable(a *ABI) error {
	if a == nil || a.Version != SchemaVersion {
		return fmt.Errorf("unsupported ABI version; require %d", SchemaVersion)
	}
	seen := map[string]bool{}
	for _, fn := range a.Functions {
		if seen[fn.Name] || fn.Name == "" {
			return fmt.Errorf("duplicate or empty function name %q", fn.Name)
		}
		seen[fn.Name] = true
		business := len(fn.Outputs)
		if business > 1 {
			return fmt.Errorf("function %s: use a struct for multiple results", fn.Name)
		}
		for _, list := range [][]Parameter{fn.Inputs, fn.Outputs[:business]} {
			for _, p := range list {
				if p.Type == "error" {
					return fmt.Errorf("invalid error position")
				}
				s := p.Schema
				if s == nil {
					s = &binary.Schema{Kind: p.Type}
				}
				if s.Kind == "unit" || binary.NewCodec(nil).CheckSchema(*s) != nil {
					return fmt.Errorf("function %s: unsupported type %s", fn.Name, p.Type)
				}
			}
		}
	}
	return nil
}
