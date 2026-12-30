package main

import (
	"bytes"
	"os"
	"testing"
)

func TestPresetsMatchSource(t *testing.T) {
	for _, name := range names {
		want, err := render(name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(name + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s is stale; run go generate ./presets", name)
		}
	}
}
