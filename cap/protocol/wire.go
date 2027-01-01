package protocol

import (
	binary "github.com/lengzhao/binary"
	"unicode/utf8"
)

type Event struct {
	Name   string         `json:"name"`
	Fields map[string]any `json:"fields"`
}

type ObjectRequest struct {
	Amount  string  `json:"amount,omitempty"`
	To      string  `json:"to,omitempty"`
	Blocks  uint64  `json:"blocks,omitempty"`
	ID      string  `json:"id,omitempty"`
	Owner   string  `json:"owner,omitempty"`
	Version int     `json:"version"`
	Type    string  `json:"type"`
	Op      string  `json:"op"`
	Key     string  `json:"key"`
	Value   []byte  `json:"value,omitempty"`
	Gas     *uint64 `json:"gas"`
}
type ObjectResponse struct {
	Balance  string  `json:"balance,omitempty"`
	Expiry   uint64  `json:"expiry,omitempty"`
	ExtraGas *uint64 `json:"extraGas"`
	Owner    string  `json:"owner,omitempty"`
	Version  int     `json:"version"`
	OK       *bool   `json:"ok"`
	Exists   *bool   `json:"exists"`
	Value    []byte  `json:"value"`
	Error    string  `json:"error,omitempty"`
}

type CrossCallRequest struct {
	Version            int            `json:"version"`
	Type               string         `json:"type"`
	Address            string         `json:"address"`
	Function           string         `json:"function"`
	Args               []Value        `json:"args"`
	ExpectedReturnType *binary.Schema `json:"expectedReturnType,omitempty"`
	Gas                *uint64        `json:"gas"`
	Events             []Event        `json:"events,omitempty"`
}
type CrossCallResponse struct {
	Version int     `json:"version"`
	OK      *bool   `json:"ok"`
	Result  Value   `json:"result"`
	Gas     *uint64 `json:"gas"`
}

// Amounts are canonical unsigned decimal strings. The ledger sets the
// numeric range. Transfers must be positive; a balance may be zero.
func decimal(s string) bool {
	if len(s) == 0 || len(s) > 256 || len(s) > 1 && s[0] == '0' {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ValidExtension checks the same request shape in the guest and the host.
func (r ObjectRequest) ValidExtension() bool {
	switch r.Op {
	case "balance", "deposit", "withdraw", "expiry", "renew":
		if r.ID == "" || len(r.ID) > 128 || !utf8.ValidString(r.ID) || r.Owner != "" || r.Key != "" || len(r.Value) != 0 {
			return false
		}
	default:
		return r.Amount == "" && r.To == "" && r.Blocks == 0
	}
	if (r.Op == "renew") != (r.Blocks > 0) {
		return false
	}
	if (r.Op == "withdraw") != (r.To != "") || len(r.To) > 256 || !utf8.ValidString(r.To) {
		return false
	}
	if r.Op == "deposit" || r.Op == "withdraw" {
		return decimal(r.Amount) && r.Amount != "0"
	}
	return r.Amount == ""
}
func ValidObjectResult(op, balance string, expiry uint64) bool {
	if op == "balance" {
		return decimal(balance) && expiry == 0
	}
	if op == "expiry" {
		return balance == "" && expiry > 0
	}
	return balance == "" && expiry == 0
}
