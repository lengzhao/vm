// Package abi demonstrates exported functions and JSON ABI return values.
package abi

func Add(a, b int) int { return a + b }

func Details(name string, age int) (string, int, bool) {
	return name, age, age >= 0
}
