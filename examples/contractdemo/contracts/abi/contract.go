// Package abi demonstrates exported functions and typed binary ABI return values.
package abi

func Add(a, b int64) int64 { return a + b }

func Details(name string, age int64) DetailsResult {
	return DetailsResult{name, age, age >= 0}
}

type DetailsResult struct {
	Out0 string
	Out1 int64
	Out2 bool
}
