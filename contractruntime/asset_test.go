package contractruntime

import (
	"bytes"
	"encoding/json"
	"github.com/lengzhao/vm/cap/protocol"
	"testing"
)

func TestObjectFundsAndLease(t *testing.T) {
	initGas(0)
	initGas(2000)
	var in, out bytes.Buffer
	initObjectIO(&in, &out)
	o := OpenObject("coin")
	if OpenObject("").Deposit("2") == nil || o.Withdraw("", "1") == nil || o.Deposit("0") == nil || o.Renew(0) == nil || out.Len() != 0 {
		t.Fatal("invalid request escaped")
	}
	for _, result := range []string{",\"balance\":\"0\"", "", "", ",\"expiry\":99", ""} {
		in.WriteString(`{"version":5,"ok":true,"exists":true,"extraGas":0` + result + "}\n")
	}
	if b, e := o.Balance(); e != nil || b != "0" {
		t.Fatal(b, e)
	}
	if e := o.Deposit("100"); e != nil {
		t.Fatal(e)
	}
	if e := o.Withdraw("bob", "42"); e != nil {
		t.Fatal(e)
	}
	if h, e := o.ExpireHeight(); e != nil || h != 99 {
		t.Fatal(h, e)
	}
	if e := o.Renew(10); e != nil {
		t.Fatal(e)
	}
	d := json.NewDecoder(&out)
	for _, op := range []string{"balance", "deposit", "withdraw", "expiry", "renew"} {
		var r protocol.ObjectRequest
		if e := d.Decode(&r); e != nil || r.ID != "coin" || r.Op != op || op == "withdraw" && (r.To != "bob" || r.Amount != "42") || op == "renew" && r.Blocks != 10 {
			t.Fatal(r, e)
		}
	}
}
