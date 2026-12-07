package artifact_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	capartifact "github.com/lengzhao/vm/cap/artifact"
	capprotocol "github.com/lengzhao/vm/cap/protocol"
	"github.com/lengzhao/vm/plugins/artifact"
	"github.com/lengzhao/vm/plugins/artifact/artifacttest"
)

func BenchmarkValidateArtifact(b *testing.B) {
	for _, size := range []int{1 << 20, 4 << 20, 16 << 20} {
		b.Run(fmt.Sprintf("bytes=%d", size), func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "artifact")
			if err := os.WriteFile(path, make([]byte, size), 0755); err != nil {
				b.Fatal(err)
			}
			a := artifacttest.Seal(b, &capartifact.Artifact{ExecutablePath: path, ProtocolVersion: capprotocol.ProtocolVersion})
			b.SetBytes(int64(size))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := artifact.Validate(context.Background(), a); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
