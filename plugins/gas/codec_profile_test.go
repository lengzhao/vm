package gas

import "testing"

func TestCodecProfileRequiresDynamicExecution(t *testing.T) {
	for _, src := range []string{
		`package main;func F(v string)string{return v}`,
		`package main;import "github.com/lengzhao/vm/contractapi";func F()int64{v,_:=contractapi.Decode[int64](nil);return v}`,
	} {
		p, e := BuildGasProfile(src)
		if e != nil {
			t.Fatal(e)
		}
		if _, _, e = EstimateFromProfile(p, "F", 1); e == nil {
			t.Fatal("dynamic codec costs silently omitted")
		}
	}
}
func TestCodecScalarProfileIncludesEntryEncoding(t *testing.T) {
	p, e := BuildGasProfile(`package main;func F()int64{return 7}`)
	if e != nil {
		t.Fatal(e)
	}
	_, b, e := EstimateFromProfile(p, "F", 1)
	if e != nil || b["codec"] == 0 {
		t.Fatal(b, e)
	}
}
