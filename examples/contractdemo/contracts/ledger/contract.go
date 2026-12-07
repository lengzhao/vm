// Package ledger is a teaching ledger, not a production token standard.
// The host authenticates Sender; deploy and Init must be coordinated by the host.
package ledger

import (
	"errors"
	"strconv"

	"github.com/lengzhao/vm/contractapi"
)

func readInt(key string) (int64, error) {
	v, exists, err := contractapi.DefaultObject().Get(key)
	if err != nil || !exists {
		return 0, err
	}
	return strconv.ParseInt(string(v), 10, 64)
}
func writeInt(key string, value int64) error {
	return contractapi.DefaultObject().Set(key, []byte(strconv.FormatInt(value, 10)))
}
func BalanceOf(owner string) (int64, error) { return readInt("balance:" + owner) }
func TotalSupply() (int64, error)           { return readInt("supply") }

func Init(supply int64) error {
	_, exists, err := contractapi.DefaultObject().Get("issuer")
	if err != nil {
		return err
	}
	if exists {
		return errors.New("already initialized")
	}
	sender := contractapi.Sender()
	if sender == "" || supply <= 0 {
		return errors.New("sender and positive supply required")
	}
	if err := contractapi.DefaultObject().Set("issuer", []byte(sender)); err != nil {
		return err
	}
	if err := writeInt("supply", supply); err != nil {
		return err
	}
	return writeInt("balance:"+sender, supply)
}

func Mint(to string, amount int64) error {
	issuer, exists, err := contractapi.DefaultObject().Get("issuer")
	if err != nil {
		return err
	}
	if !exists || contractapi.Sender() != string(issuer) {
		return errors.New("issuer required")
	}
	if to == "" || amount <= 0 {
		return errors.New("recipient and positive amount required")
	}
	supply, err := TotalSupply()
	if err != nil {
		return err
	}
	balance, err := BalanceOf(to)
	if err != nil {
		return err
	}
	if supply > 9223372036854775807-amount || balance > 9223372036854775807-amount {
		return errors.New("balance overflow")
	}
	if err := writeInt("supply", supply+amount); err != nil {
		return err
	}
	return writeInt("balance:"+to, balance+amount)
}

func Transfer(to string, amount int64) error {
	from := contractapi.Sender()
	if from == "" || to == "" || from == to || amount <= 0 {
		return errors.New("distinct accounts and positive amount required")
	}
	balance, err := BalanceOf(from)
	if err != nil {
		return err
	}
	if balance < amount {
		return errors.New("insufficient balance")
	}
	received, err := BalanceOf(to)
	if err != nil {
		return err
	}
	if received > 9223372036854775807-amount {
		return errors.New("balance overflow")
	}
	if err := writeInt("balance:"+from, balance-amount); err != nil {
		return err
	}
	if err := writeInt("balance:"+to, received+amount); err != nil {
		return err
	}
	contractapi.Log("Transfer", "from", from, "to", to, "amount", amount)
	return nil
}
