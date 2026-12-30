package artifact

import (
	"testing"

	"github.com/lengzhao/vm/contractruntime"
)

func BenchmarkRuntimeDigest(b *testing.B) {
	want := RuntimeDigest()
	b.Run("recompute", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if got, err := JSONDigest(contractruntime.SourceFiles()); err != nil || got != want {
				b.Fatal(got, err)
			}
		}
	})
	b.Run("cached", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if RuntimeDigest() != want {
				b.Fatal("digest changed")
			}
		}
	})
}
