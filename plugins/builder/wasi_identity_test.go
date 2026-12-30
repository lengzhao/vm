package builder

import "testing"

func TestWASIIdentity(t *testing.T) {
	mac, err := wasiIdentity("go1.27.3", "darwin", "arm64", darwinARM)
	if err != nil {
		t.Fatal(err)
	}
	linux, err := wasiIdentity("go1.27.3", "linux", "arm64", linuxARM)
	if err != nil || linux != mac || linux == linuxARM {
		t.Fatal(linux, mac, err)
	}
	if _, err := wasiIdentity("go1.27.3", "linux", "arm64", darwinARM); err == nil {
		t.Fatal("wrong host accepted")
	}
	if dev, err := wasiIdentity("devel", "linux", "arm64", "local"); err != nil || dev != "local" {
		t.Fatal(dev, err)
	}
}
