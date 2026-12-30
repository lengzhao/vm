package artifact

import (
	"context"
	"io"

	"github.com/lengzhao/vm/cap/abi"
	"github.com/lengzhao/vm/cap/gas"
)

// Descriptor identifies immutable code. It has no deployment address or filesystem location.
type Descriptor struct {
	ID              string
	Manifest        ArtifactManifest
	ABI             *abi.ABI
	GasProfile      *gas.GasProfile
	SourcePolicy    string
	Guarantees      PolicyGuarantees
	ProtocolVersion int
	SourceHash      string
}

// Reader resolves code by content identity, independently of any deployed address.
// Returned metadata is caller-owned. Open returns a caller-owned stream.
type Reader interface {
	Describe(context.Context, string) (Descriptor, error)
	Open(context.Context, string) (io.ReadCloser, error)
}

// Publisher imports a verified local materialization; it never mutates the input.
// Artifact contains code metadata and its local materialization; deployment is a separate record.
type Publisher interface {
	PutArtifact(context.Context, *Artifact) (string, error)
}
